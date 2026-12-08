package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/SoftwareOnService/Chitra/internal/domain"
)

type DynamoDBAPI interface {
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
	Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	Scan(ctx context.Context, params *dynamodb.ScanInput, optFns ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error)
}

type DynamoStore struct {
	client DynamoDBAPI
	table  string
}

const leaseTimestampLayout = "2006-01-02T15:04:05.000000000Z07:00"

func formatLeaseTime(value time.Time) string {
	return value.UTC().Format(leaseTimestampLayout)
}

func NewDynamoStore(client DynamoDBAPI, table string) *DynamoStore {
	return &DynamoStore{client: client, table: table}
}

func (s *DynamoStore) CreateFolder(ctx context.Context, folder domain.Folder) error {
	item, err := attributevalue.MarshalMap(folder)
	if err != nil {
		return fmt.Errorf("marshal folder: %w", err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(s.table),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
	})
	return mapWriteError(err)
}

func (s *DynamoStore) GetFolder(ctx context.Context, orgID, folderID string) (domain.Folder, error) {
	var folder domain.Folder
	key, err := attributevalue.MarshalMap(domain.FolderKey(orgID, folderID))
	if err != nil {
		return folder, err
	}
	result, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(s.table),
		Key:            key,
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return folder, fmt.Errorf("get folder: %w", err)
	}
	if len(result.Item) == 0 {
		return folder, ErrNotFound
	}
	if err := attributevalue.UnmarshalMap(result.Item, &folder); err != nil {
		return folder, fmt.Errorf("unmarshal folder: %w", err)
	}
	return folder, nil
}

func (s *DynamoStore) ListFolderContents(ctx context.Context, orgID, folderID, cursor string, limit int32) (domain.FolderContents, error) {
	contents := domain.FolderContents{
		Folders: make([]domain.Folder, 0),
		Assets:  make([]domain.Asset, 0),
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}

	values := map[string]types.AttributeValue{
		":parent": &types.AttributeValueMemberS{Value: fmt.Sprintf("ORG#%s#PARENT#%s", orgID, folderID)},
	}
	keyCondition := "GSI1PK = :parent"
	if cursor != "" {
		lastSortKey, err := decodeCursor(cursor)
		if err != nil {
			return contents, err
		}
		keyCondition += " AND GSI1SK > :cursor"
		values[":cursor"] = &types.AttributeValueMemberS{Value: lastSortKey}
	}

	result, err := s.client.Query(ctx, &dynamodb.QueryInput{
		TableName:                 aws.String(s.table),
		IndexName:                 aws.String("GSI1"),
		KeyConditionExpression:    aws.String(keyCondition),
		ExpressionAttributeValues: values,
		Limit:                     aws.Int32(limit),
		ScanIndexForward:          aws.Bool(true),
	})
	if err != nil {
		return contents, fmt.Errorf("query folder contents: %w", err)
	}

	var lastSortKey string
	for _, item := range result.Items {
		var header struct {
			EntityType string `dynamodbav:"entity_type"`
			GSI1SK     string `dynamodbav:"GSI1SK"`
		}
		if err := attributevalue.UnmarshalMap(item, &header); err != nil {
			return contents, fmt.Errorf("unmarshal folder item header: %w", err)
		}
		lastSortKey = header.GSI1SK
		switch header.EntityType {
		case "FOLDER":
			var folder domain.Folder
			if err := attributevalue.UnmarshalMap(item, &folder); err != nil {
				return contents, fmt.Errorf("unmarshal folder: %w", err)
			}
			contents.Folders = append(contents.Folders, folder)
		case "ASSET":
			var asset domain.Asset
			if err := attributevalue.UnmarshalMap(item, &asset); err != nil {
				return contents, fmt.Errorf("unmarshal asset: %w", err)
			}
			contents.Assets = append(contents.Assets, asset)
		}
	}
	if len(result.Items) == int(limit) && lastSortKey != "" {
		contents.NextCursor = encodeCursor(lastSortKey)
	}
	return contents, nil
}

func (s *DynamoStore) ListStructuralItems(ctx context.Context, entityType string, cursor map[string]types.AttributeValue, limit int32) (StructuralPage, error) {
	page := StructuralPage{Folders: make([]domain.Folder, 0), Assets: make([]domain.Asset, 0)}
	if entityType != "ASSET" && entityType != "FOLDER" {
		return page, fmt.Errorf("unsupported structural entity type %q", entityType)
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	result, err := s.client.Scan(ctx, &dynamodb.ScanInput{
		TableName:                 aws.String(s.table),
		FilterExpression:          aws.String("entity_type = :type"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":type": &types.AttributeValueMemberS{Value: entityType}},
		Limit:                     aws.Int32(limit),
		ExclusiveStartKey:         cursor,
	})
	if err != nil {
		return page, fmt.Errorf("scan structural items: %w", err)
	}
	for _, item := range result.Items {
		switch entityType {
		case "FOLDER":
			var folder domain.Folder
			if err := attributevalue.UnmarshalMap(item, &folder); err != nil {
				return page, err
			}
			page.Folders = append(page.Folders, folder)
		case "ASSET":
			var asset domain.Asset
			if err := attributevalue.UnmarshalMap(item, &asset); err != nil {
				return page, err
			}
			page.Assets = append(page.Assets, asset)
		}
	}
	page.NextCursor = result.LastEvaluatedKey
	return page, nil
}

func (s *DynamoStore) CreateAsset(ctx context.Context, asset domain.Asset) error {
	item, err := attributevalue.MarshalMap(asset)
	if err != nil {
		return fmt.Errorf("marshal asset: %w", err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(s.table),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
	})
	return mapWriteError(err)
}

func (s *DynamoStore) GetAsset(ctx context.Context, orgID, assetID string) (domain.Asset, error) {
	var asset domain.Asset
	key, err := attributevalue.MarshalMap(domain.AssetKey(orgID, assetID))
	if err != nil {
		return asset, err
	}
	result, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(s.table),
		Key:            key,
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return asset, fmt.Errorf("get asset: %w", err)
	}
	if len(result.Item) == 0 {
		return asset, ErrNotFound
	}
	if err := attributevalue.UnmarshalMap(result.Item, &asset); err != nil {
		return asset, fmt.Errorf("unmarshal asset: %w", err)
	}
	return asset, nil
}

func (s *DynamoStore) MoveAsset(ctx context.Context, orgID, assetID, sourceFolderID, targetFolderID string, now time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table),
		Key:       mustMarshal(domain.AssetKey(orgID, assetID)),
		UpdateExpression: aws.String(
			"SET folder_id = :target, GSI1PK = :target_partition, updated_at = :now, " +
				"authz_version = if_not_exists(authz_version, :zero) + :one",
		),
		ConditionExpression: aws.String("attribute_exists(PK) AND folder_id = :source"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":source":           &types.AttributeValueMemberS{Value: sourceFolderID},
			":target":           &types.AttributeValueMemberS{Value: targetFolderID},
			":target_partition": &types.AttributeValueMemberS{Value: fmt.Sprintf("ORG#%s#PARENT#%s", orgID, targetFolderID)},
			":now":              &types.AttributeValueMemberS{Value: now.UTC().Format(time.RFC3339Nano)},
			":zero":             &types.AttributeValueMemberN{Value: "0"},
			":one":              &types.AttributeValueMemberN{Value: "1"},
		},
	})
	return mapWriteError(err)
}

func (s *DynamoStore) MarkUploadCompleted(ctx context.Context, orgID, assetID string, now time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           aws.String(s.table),
		Key:                 mustMarshal(domain.AssetKey(orgID, assetID)),
		UpdateExpression:    aws.String("SET upload_completed_at = :now, updated_at = :now"),
		ConditionExpression: aws.String("attribute_exists(PK)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":now": &types.AttributeValueMemberS{Value: now.UTC().Format(time.RFC3339Nano)},
		},
	})
	return mapWriteError(err)
}

func (s *DynamoStore) ClaimAsset(ctx context.Context, orgID, assetID, workerID string, now, leaseExpiresAt time.Time) (domain.Asset, error) {
	var asset domain.Asset
	result, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table),
		Key:       mustMarshal(domain.AssetKey(orgID, assetID)),
		UpdateExpression: aws.String(
			"SET #status = :processing, processing_token = :worker, lease_expires_at = :lease, " +
				"attempt_count = if_not_exists(attempt_count, :zero) + :one, updated_at = :now, " +
				"GSI2PK = :job_partition, GSI2SK = :job_sort, GSI3PK = :lease_partition, GSI3SK = :lease_sort REMOVE #ttl",
		),
		ConditionExpression: aws.String(
			"attribute_exists(PK) AND (#status = :pending OR (#status = :processing AND " +
				"(attribute_not_exists(lease_expires_at) OR lease_expires_at < :now)))",
		),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#ttl":    "ttl",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pending":         &types.AttributeValueMemberS{Value: string(domain.AssetPending)},
			":processing":      &types.AttributeValueMemberS{Value: string(domain.AssetProcessing)},
			":worker":          &types.AttributeValueMemberS{Value: workerID},
			":lease":           &types.AttributeValueMemberS{Value: formatLeaseTime(leaseExpiresAt)},
			":zero":            &types.AttributeValueMemberN{Value: "0"},
			":one":             &types.AttributeValueMemberN{Value: "1"},
			":now":             &types.AttributeValueMemberS{Value: formatLeaseTime(now)},
			":job_partition":   &types.AttributeValueMemberS{Value: fmt.Sprintf("ORG#%s#STATUS#%s", orgID, domain.AssetProcessing)},
			":job_sort":        &types.AttributeValueMemberS{Value: fmt.Sprintf("%s#%s", now.UTC().Format(time.RFC3339Nano), assetID)},
			":lease_partition": &types.AttributeValueMemberS{Value: "PROCESSING"},
			":lease_sort":      &types.AttributeValueMemberS{Value: fmt.Sprintf("%s#%s", formatLeaseTime(leaseExpiresAt), assetID)},
		},
		ReturnValues: types.ReturnValueAllNew,
	})
	if err != nil {
		return asset, mapWriteError(err)
	}
	if err := attributevalue.UnmarshalMap(result.Attributes, &asset); err != nil {
		return asset, fmt.Errorf("unmarshal claimed asset: %w", err)
	}
	return asset, nil
}

func (s *DynamoStore) RenewLease(ctx context.Context, orgID, assetID, workerID string, leaseExpiresAt time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           aws.String(s.table),
		Key:                 mustMarshal(domain.AssetKey(orgID, assetID)),
		UpdateExpression:    aws.String("SET lease_expires_at = :lease, GSI3SK = :lease_sort"),
		ConditionExpression: aws.String("#status = :processing AND processing_token = :worker"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":processing": &types.AttributeValueMemberS{Value: string(domain.AssetProcessing)},
			":worker":     &types.AttributeValueMemberS{Value: workerID},
			":lease":      &types.AttributeValueMemberS{Value: formatLeaseTime(leaseExpiresAt)},
			":lease_sort": &types.AttributeValueMemberS{Value: fmt.Sprintf("%s#%s", formatLeaseTime(leaseExpiresAt), assetID)},
		},
	})
	if err != nil {
		return mapWriteError(err)
	}
	return nil
}

func (s *DynamoStore) ListExpiredProcessing(ctx context.Context, now time.Time, limit int32) ([]domain.Asset, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	result, err := s.client.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(s.table),
		IndexName:              aws.String("GSI3"),
		KeyConditionExpression: aws.String("GSI3PK = :processing AND GSI3SK < :now"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":processing": &types.AttributeValueMemberS{Value: "PROCESSING"},
			":now":        &types.AttributeValueMemberS{Value: formatLeaseTime(now)},
		},
		Limit: aws.Int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("query expired processing leases: %w", err)
	}
	assets := make([]domain.Asset, 0, len(result.Items))
	for _, item := range result.Items {
		var asset domain.Asset
		if err := attributevalue.UnmarshalMap(item, &asset); err != nil {
			return nil, fmt.Errorf("unmarshal expired asset: %w", err)
		}
		assets = append(assets, asset)
	}
	return assets, nil
}

func (s *DynamoStore) MarkAssetReady(ctx context.Context, asset domain.Asset, workerID string, now time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table),
		Key:       mustMarshal(domain.AssetKey(asset.OrgID, asset.AssetID)),
		UpdateExpression: aws.String(
			"SET #status = :ready, preview_key = :preview, thumbnail_key = :thumbnail, poster_key = :poster, " +
				"width = :width, height = :height, duration_ms = :duration, updated_at = :now " +
				"REMOVE GSI2PK, GSI2SK, GSI3PK, GSI3SK, #ttl, processing_token, lease_expires_at, last_error",
		),
		ConditionExpression: aws.String("#status = :processing AND processing_token = :worker"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#ttl":    "ttl",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":ready":      &types.AttributeValueMemberS{Value: string(domain.AssetReady)},
			":processing": &types.AttributeValueMemberS{Value: string(domain.AssetProcessing)},
			":worker":     &types.AttributeValueMemberS{Value: workerID},
			":preview":    &types.AttributeValueMemberS{Value: asset.PreviewKey},
			":thumbnail":  &types.AttributeValueMemberS{Value: asset.ThumbnailKey},
			":poster":     &types.AttributeValueMemberS{Value: asset.PosterKey},
			":width":      &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", asset.Width)},
			":height":     &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", asset.Height)},
			":duration":   &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", asset.DurationMS)},
			":now":        &types.AttributeValueMemberS{Value: now.UTC().Format(time.RFC3339Nano)},
		},
	})
	if err != nil {
		if isConditionalFailure(err) {
			return ErrLeaseLost
		}
		return mapWriteError(err)
	}
	return nil
}

func (s *DynamoStore) MarkAssetPending(ctx context.Context, orgID, assetID, workerID, message string, now time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table),
		Key:       mustMarshal(domain.AssetKey(orgID, assetID)),
		UpdateExpression: aws.String(
			"SET #status = :pending, GSI2PK = :job_partition, GSI2SK = :job_sort, " +
				"last_error = :message, updated_at = :now REMOVE processing_token, lease_expires_at, GSI3PK, GSI3SK",
		),
		ConditionExpression: aws.String("#status = :processing AND processing_token = :worker"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pending":       &types.AttributeValueMemberS{Value: string(domain.AssetPending)},
			":processing":    &types.AttributeValueMemberS{Value: string(domain.AssetProcessing)},
			":worker":        &types.AttributeValueMemberS{Value: workerID},
			":job_partition": &types.AttributeValueMemberS{Value: fmt.Sprintf("ORG#%s#STATUS#%s", orgID, domain.AssetPending)},
			":job_sort":      &types.AttributeValueMemberS{Value: fmt.Sprintf("%s#%s", now.UTC().Format(time.RFC3339Nano), assetID)},
			":message":       &types.AttributeValueMemberS{Value: truncate(message, 1024)},
			":now":           &types.AttributeValueMemberS{Value: now.UTC().Format(time.RFC3339Nano)},
		},
	})
	if err != nil {
		if isConditionalFailure(err) {
			return ErrLeaseLost
		}
		return mapWriteError(err)
	}
	return nil
}

func (s *DynamoStore) MarkAssetFailed(ctx context.Context, orgID, assetID, workerID, message string, now time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table),
		Key:       mustMarshal(domain.AssetKey(orgID, assetID)),
		UpdateExpression: aws.String(
			"SET #status = :failed, GSI2PK = :job_partition, GSI2SK = :job_sort, " +
				"last_error = :message, updated_at = :now REMOVE processing_token, lease_expires_at, GSI3PK, GSI3SK",
		),
		ConditionExpression: aws.String(
			"#status = :processing AND processing_token = :worker",
		),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":failed":        &types.AttributeValueMemberS{Value: string(domain.AssetFailed)},
			":processing":    &types.AttributeValueMemberS{Value: string(domain.AssetProcessing)},
			":worker":        &types.AttributeValueMemberS{Value: workerID},
			":job_partition": &types.AttributeValueMemberS{Value: fmt.Sprintf("ORG#%s#STATUS#%s", orgID, domain.AssetFailed)},
			":job_sort":      &types.AttributeValueMemberS{Value: fmt.Sprintf("%s#%s", now.UTC().Format(time.RFC3339Nano), assetID)},
			":message":       &types.AttributeValueMemberS{Value: truncate(message, 1024)},
			":now":           &types.AttributeValueMemberS{Value: now.UTC().Format(time.RFC3339Nano)},
		},
	})
	if err != nil {
		if isConditionalFailure(err) {
			return ErrLeaseLost
		}
		return mapWriteError(err)
	}
	return nil
}

func (s *DynamoStore) SetAssetZedToken(ctx context.Context, orgID, assetID, token string) error {
	return s.setZedToken(ctx, domain.AssetKey(orgID, assetID), token)
}

func (s *DynamoStore) SetFolderZedToken(ctx context.Context, orgID, folderID, token string) error {
	return s.setZedToken(ctx, domain.FolderKey(orgID, folderID), token)
}

func (s *DynamoStore) setZedToken(ctx context.Context, key map[string]string, token string) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           aws.String(s.table),
		Key:                 mustMarshal(key),
		UpdateExpression:    aws.String("SET zed_token = :token"),
		ConditionExpression: aws.String("attribute_exists(PK)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":token": &types.AttributeValueMemberS{Value: token},
		},
	})
	return mapWriteError(err)
}

func (s *DynamoStore) CompleteAuthorizationSync(ctx context.Context, orgID, resourceType, resourceID string, version int64, token string) error {
	var key map[string]string
	switch resourceType {
	case "asset":
		key = domain.AssetKey(orgID, resourceID)
	case "folder":
		key = domain.FolderKey(orgID, resourceID)
	default:
		return fmt.Errorf("unsupported resource type %q", resourceType)
	}
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table),
		Key:       mustMarshal(key),
		UpdateExpression: aws.String(
			"SET zed_token = :token, synced_authz_version = :version",
		),
		ConditionExpression: aws.String(
			"attribute_exists(PK) AND authz_version = :version",
		),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":token":   &types.AttributeValueMemberS{Value: token},
			":version": &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", version)},
		},
	})
	return mapWriteError(err)
}

func mustMarshal(value any) map[string]types.AttributeValue {
	result, err := attributevalue.MarshalMap(value)
	if err != nil {
		panic(err)
	}
	return result
}

func mapWriteError(err error) error {
	if err == nil {
		return nil
	}
	if isConditionalFailure(err) {
		return ErrConflict
	}
	return err
}

func isConditionalFailure(err error) bool {
	var conditional *types.ConditionalCheckFailedException
	return errors.As(err, &conditional)
}

func truncate(value string, maxLength int) string {
	if len(value) <= maxLength {
		return value
	}
	return value[:maxLength]
}

func encodeCursor(sortKey string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(sortKey))
}

func decodeCursor(cursor string) (string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", fmt.Errorf("invalid cursor: %w", err)
	}
	if len(decoded) == 0 || len(decoded) > 1024 {
		return "", errors.New("invalid cursor")
	}
	return string(decoded), nil
}

func SortFolders(folders []domain.Folder) {
	sort.Slice(folders, func(i, j int) bool {
		return folders[i].GSI1SK < folders[j].GSI1SK
	})
}
