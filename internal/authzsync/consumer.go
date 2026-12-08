package authzsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams/types"
	"github.com/aws/smithy-go"
	"github.com/oklog/ulid/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/repository"
)

var errShardClosed = errors.New("shard closed")

type StreamsAPI interface {
	DescribeStream(ctx context.Context, params *dynamodbstreams.DescribeStreamInput, optFns ...func(*dynamodbstreams.Options)) (*dynamodbstreams.DescribeStreamOutput, error)
	GetShardIterator(ctx context.Context, params *dynamodbstreams.GetShardIteratorInput, optFns ...func(*dynamodbstreams.Options)) (*dynamodbstreams.GetShardIteratorOutput, error)
	GetRecords(ctx context.Context, params *dynamodbstreams.GetRecordsInput, optFns ...func(*dynamodbstreams.Options)) (*dynamodbstreams.GetRecordsOutput, error)
}

type Consumer struct {
	streams           StreamsAPI
	checkpoints       CheckpointStore
	store             repository.Store
	authz             authz.Authorizer
	streamARN         string
	log               *slog.Logger
	pollEvery         time.Duration
	discoverEvery     time.Duration
	owner             string
	backfillOnStartup bool

	mu        sync.Mutex
	active    map[string]bool
	completed map[string]bool
}

func NewConsumer(streams StreamsAPI, checkpoints CheckpointStore, store repository.Store, authorizer authz.Authorizer, streamARN string, backfillOnStartup bool, logger *slog.Logger) *Consumer {
	return &Consumer{
		streams:           streams,
		checkpoints:       checkpoints,
		store:             store,
		authz:             authorizer,
		streamARN:         streamARN,
		log:               logger,
		pollEvery:         500 * time.Millisecond,
		discoverEvery:     30 * time.Second,
		owner:             ulid.Make().String(),
		backfillOnStartup: backfillOnStartup,
		active:            make(map[string]bool),
		completed:         make(map[string]bool),
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	if c.backfillOnStartup {
		if err := c.backfill(ctx); err != nil {
			return err
		}
	}
	if err := c.discoverAndStart(ctx); err != nil {
		return err
	}
	ticker := time.NewTicker(c.discoverEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := c.discoverAndStart(ctx); err != nil {
				c.log.Error("discover stream shards", "error", err)
			}
		}
	}
}

func (c *Consumer) discoverAndStart(ctx context.Context) error {
	var shardIDs []string
	var exclusiveStart *string
	for {
		output, err := c.streams.DescribeStream(ctx, &dynamodbstreams.DescribeStreamInput{
			StreamArn:             aws.String(c.streamARN),
			ExclusiveStartShardId: exclusiveStart,
		})
		if err != nil {
			return err
		}
		if output.StreamDescription == nil {
			break
		}
		if output.StreamDescription.StreamViewType != "" && output.StreamDescription.StreamViewType != types.StreamViewTypeNewAndOldImages {
			return fmt.Errorf("stream view type must be NEW_AND_OLD_IMAGES, got %s", output.StreamDescription.StreamViewType)
		}
		for _, shard := range output.StreamDescription.Shards {
			if shard.ShardId != nil {
				shardIDs = append(shardIDs, *shard.ShardId)
			}
		}
		exclusiveStart = output.StreamDescription.LastEvaluatedShardId
		if exclusiveStart == nil || *exclusiveStart == "" {
			break
		}
	}

	for _, shardID := range shardIDs {
		c.mu.Lock()
		if c.active[shardID] || c.completed[shardID] {
			c.mu.Unlock()
			continue
		}
		c.active[shardID] = true
		c.mu.Unlock()

		go func() {
			defer func() {
				c.mu.Lock()
				delete(c.active, shardID)
				c.mu.Unlock()
			}()
			if err := c.consumeShard(ctx, shardID); err != nil && !errors.Is(err, context.Canceled) {
				if errors.Is(err, errShardClosed) {
					c.mu.Lock()
					c.completed[shardID] = true
					c.mu.Unlock()
					return
				}
				c.log.Error("consume shard", "error", err, "shard_id", shardID)
			}
		}()
	}
	return nil
}

func (c *Consumer) backfill(ctx context.Context) error {
	for _, entityType := range []string{"FOLDER", "ASSET"} {
		var cursor map[string]dynamodbtypes.AttributeValue
		for {
			page, err := c.store.ListStructuralItems(ctx, entityType, cursor, 100)
			if err != nil {
				return err
			}
			for _, folder := range page.Folders {
				if err := c.reconcileCurrent(ctx, "folder", folder.OrgID, folder.FolderID, true); err != nil {
					return err
				}
			}
			for _, asset := range page.Assets {
				if err := c.reconcileCurrent(ctx, "asset", asset.OrgID, asset.AssetID, true); err != nil {
					return err
				}
			}
			cursor = page.NextCursor
			if len(cursor) == 0 {
				break
			}
		}
	}
	c.log.Info("authorization backfill complete")
	return nil
}

func (c *Consumer) checkpointKey(shardID string) string {
	return c.streamARN + "#" + shardID
}

func (c *Consumer) consumeShard(ctx context.Context, shardID string) error {
	checkpointKey := c.checkpointKey(shardID)
	leaseTTL := 30 * time.Second
	acquired, err := c.checkpoints.TryAcquire(ctx, checkpointKey, c.owner, time.Now().UTC().Add(leaseTTL))
	if err != nil {
		return err
	}
	if !acquired {
		return nil
	}
	defer func() {
		_ = c.checkpoints.Release(context.WithoutCancel(ctx), checkpointKey, c.owner)
	}()

	sequence, found, err := c.checkpoints.Load(ctx, checkpointKey)
	if err != nil {
		return err
	}
	shardIterator, err := c.getIterator(ctx, shardID, sequence, found)
	if err != nil {
		return err
	}

	for shardIterator != nil && *shardIterator != "" {
		acquired, err = c.checkpoints.TryAcquire(ctx, checkpointKey, c.owner, time.Now().UTC().Add(leaseTTL))
		if err != nil {
			return err
		}
		if !acquired {
			return ErrCheckpointOwnership
		}

		output, err := c.streams.GetRecords(ctx, &dynamodbstreams.GetRecordsInput{
			ShardIterator: shardIterator,
			Limit:         aws.Int32(100),
		})
		if err != nil {
			if isErrorCode(err, "ExpiredIteratorException") {
				shardIterator, err = c.getIterator(ctx, shardID, sequence, found)
				if err != nil {
					return err
				}
				continue
			}
			return err
		}

		for _, record := range output.Records {
			if err := c.processRecord(ctx, record); err != nil {
				if isPermanentRecordError(err) {
					c.log.Error("quarantining permanent stream record", "error", err, "shard_id", shardID)
				} else {
					return err
				}
			}
			if record.Dynamodb != nil && record.Dynamodb.SequenceNumber != nil {
				sequence = *record.Dynamodb.SequenceNumber
				found = true
			}
		}
		if len(output.Records) > 0 {
			if err := c.checkpoints.Save(ctx, checkpointKey, c.owner, sequence); err != nil {
				return err
			}
		}

		shardIterator = output.NextShardIterator
		if shardIterator == nil {
			return errShardClosed
		}
		if len(output.Records) == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.pollEvery):
			}
		}
	}
	return errShardClosed
}

func (c *Consumer) getIterator(ctx context.Context, shardID, sequence string, found bool) (*string, error) {
	input := &dynamodbstreams.GetShardIteratorInput{
		StreamArn: aws.String(c.streamARN),
		ShardId:   aws.String(shardID),
	}
	if found {
		input.ShardIteratorType = types.ShardIteratorTypeAfterSequenceNumber
		input.SequenceNumber = aws.String(sequence)
	} else {
		input.ShardIteratorType = types.ShardIteratorTypeTrimHorizon
	}
	output, err := c.streams.GetShardIterator(ctx, input)
	if err != nil && found && isErrorCode(err, "TrimmedDataAccessException") {
		c.log.Warn("checkpoint outside retention; falling back to trim horizon", "shard_id", shardID)
		input.ShardIteratorType = types.ShardIteratorTypeTrimHorizon
		input.SequenceNumber = nil
		output, err = c.streams.GetShardIterator(ctx, input)
	}
	if err != nil {
		return nil, err
	}
	return output.ShardIterator, nil
}

func (c *Consumer) processRecord(ctx context.Context, record types.Record) error {
	if record.Dynamodb == nil {
		return nil
	}
	image := record.Dynamodb.NewImage
	if record.EventName == types.OperationTypeRemove {
		image = record.Dynamodb.OldImage
	}
	if len(image) == 0 {
		if record.EventName == types.OperationTypeRemove {
			return permanentRecordError{fmt.Errorf("remove record has no old image")}
		}
		return nil
	}

	converted, err := convertImage(image)
	if err != nil {
		return permanentRecordError{err}
	}
	var header struct {
		EntityType string `dynamodbav:"entity_type"`
	}
	if err := attributevalue.UnmarshalMap(converted, &header); err != nil {
		return permanentRecordError{err}
	}

	switch header.EntityType {
	case "ASSET":
		var asset domain.Asset
		if err := attributevalue.UnmarshalMap(converted, &asset); err != nil {
			return permanentRecordError{err}
		}
		if record.EventName == types.OperationTypeRemove {
			return c.removeAsset(ctx, asset)
		}
		return c.reconcileCurrent(ctx, "asset", asset.OrgID, asset.AssetID, false)
	case "FOLDER":
		var folder domain.Folder
		if err := attributevalue.UnmarshalMap(converted, &folder); err != nil {
			return permanentRecordError{err}
		}
		if record.EventName == types.OperationTypeRemove {
			return c.removeFolder(ctx, folder)
		}
		return c.reconcileCurrent(ctx, "folder", folder.OrgID, folder.FolderID, false)
	default:
		return nil
	}
}

func (c *Consumer) removeAsset(ctx context.Context, asset domain.Asset) error {
	if _, err := c.store.GetAsset(ctx, asset.OrgID, asset.AssetID); err == nil {
		// The item was recreated. Reconcile the current item rather than
		// deleting the relationships of the new item.
		return c.reconcileCurrent(ctx, "asset", asset.OrgID, asset.AssetID, false)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	_, err := c.authz.DeleteResourceRelationships(ctx, asset.OrgID, "asset", asset.AssetID)
	return err
}

func (c *Consumer) removeFolder(ctx context.Context, folder domain.Folder) error {
	if _, err := c.store.GetFolder(ctx, folder.OrgID, folder.FolderID); err == nil {
		return c.reconcileCurrent(ctx, "folder", folder.OrgID, folder.FolderID, false)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if _, err := c.authz.DeleteResourceRelationships(ctx, folder.OrgID, "folder", folder.FolderID); err != nil {
		return err
	}
	_, err := c.authz.DeleteSubjectRelationships(ctx, folder.OrgID, "folder", folder.FolderID)
	return err
}

func (c *Consumer) reconcileCurrent(ctx context.Context, resourceType, orgID, resourceID string, force bool) error {
	for attempt := 0; attempt < 3; attempt++ {
		var parentID string
		var version int64

		switch resourceType {
		case "asset":
			asset, err := c.store.GetAsset(ctx, orgID, resourceID)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return c.deleteResource(ctx, resourceType, orgID, resourceID)
				}
				return err
			}
			if !force && asset.AuthzVersion == asset.SyncedAuthzVersion {
				return nil
			}
			version = asset.AuthzVersion
			parentID = asset.FolderID
		case "folder":
			folder, err := c.store.GetFolder(ctx, orgID, resourceID)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return c.deleteResource(ctx, resourceType, orgID, resourceID)
				}
				return err
			}
			if !force && folder.AuthzVersion == folder.SyncedAuthzVersion {
				return nil
			}
			version = folder.AuthzVersion
			parentID = folder.ParentID
		default:
			return permanentRecordError{fmt.Errorf("unsupported resource type %q", resourceType)}
		}

		if parentID != "" {
			if _, err := c.store.GetFolder(ctx, orgID, parentID); err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					// Fail closed: do not create a parent edge to a folder that
					// no longer exists.
					parentID = ""
				} else {
					return err
				}
			}
		}

		token, err := c.authz.ReplaceParent(ctx, orgID, resourceType, resourceID, parentID)
		if err != nil {
			return err
		}
		err = c.store.CompleteAuthorizationSync(ctx, orgID, resourceType, resourceID, version, token)
		if err == nil {
			return nil
		}
		if !errors.Is(err, repository.ErrConflict) {
			return err
		}
	}
	return nil
}

func (c *Consumer) deleteResource(ctx context.Context, resourceType, orgID, resourceID string) error {
	if _, err := c.authz.DeleteResourceRelationships(ctx, orgID, resourceType, resourceID); err != nil {
		return err
	}
	if resourceType == "folder" {
		_, err := c.authz.DeleteSubjectRelationships(ctx, orgID, "folder", resourceID)
		return err
	}
	return nil
}

type permanentRecordError struct{ error }

func isPermanentRecordError(err error) bool {
	var permanent permanentRecordError
	if errors.As(err, &permanent) {
		return true
	}
	if errors.Is(err, authz.ErrInvalidRelation) || errors.Is(err, authz.ErrInvalidID) {
		return true
	}
	if status.Code(err) == codes.InvalidArgument {
		return true
	}
	var apiError smithy.APIError
	return errors.As(err, &apiError) && apiError.ErrorCode() == "ValidationException"
}

func isErrorCode(err error, code string) bool {
	var apiError smithy.APIError
	return errors.As(err, &apiError) && apiError.ErrorCode() == code
}

func convertImage(image map[string]types.AttributeValue) (map[string]dynamodbtypes.AttributeValue, error) {
	result := make(map[string]dynamodbtypes.AttributeValue, len(image))
	for key, value := range image {
		converted, err := convertValue(value)
		if err != nil {
			return nil, fmt.Errorf("attribute %s: %w", key, err)
		}
		result[key] = converted
	}
	return result, nil
}

func convertValue(value types.AttributeValue) (dynamodbtypes.AttributeValue, error) {
	switch typed := value.(type) {
	case *types.AttributeValueMemberS:
		return &dynamodbtypes.AttributeValueMemberS{Value: typed.Value}, nil
	case *types.AttributeValueMemberN:
		return &dynamodbtypes.AttributeValueMemberN{Value: typed.Value}, nil
	case *types.AttributeValueMemberBOOL:
		return &dynamodbtypes.AttributeValueMemberBOOL{Value: typed.Value}, nil
	case *types.AttributeValueMemberNULL:
		return &dynamodbtypes.AttributeValueMemberNULL{Value: typed.Value}, nil
	case *types.AttributeValueMemberB:
		return &dynamodbtypes.AttributeValueMemberB{Value: typed.Value}, nil
	case *types.AttributeValueMemberSS:
		return &dynamodbtypes.AttributeValueMemberSS{Value: typed.Value}, nil
	case *types.AttributeValueMemberNS:
		return &dynamodbtypes.AttributeValueMemberNS{Value: typed.Value}, nil
	case *types.AttributeValueMemberBS:
		return &dynamodbtypes.AttributeValueMemberBS{Value: typed.Value}, nil
	case *types.AttributeValueMemberL:
		values := make([]dynamodbtypes.AttributeValue, 0, len(typed.Value))
		for _, item := range typed.Value {
			converted, err := convertValue(item)
			if err != nil {
				return nil, err
			}
			values = append(values, converted)
		}
		return &dynamodbtypes.AttributeValueMemberL{Value: values}, nil
	case *types.AttributeValueMemberM:
		values, err := convertImage(typed.Value)
		if err != nil {
			return nil, err
		}
		return &dynamodbtypes.AttributeValueMemberM{Value: values}, nil
	default:
		return nil, fmt.Errorf("unsupported stream attribute type %T", value)
	}
}
