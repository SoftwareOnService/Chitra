package authzsync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

var ErrCheckpointOwnership = errors.New("checkpoint ownership lost")

const checkpointTimeLayout = "2006-01-02T15:04:05.000000000Z07:00"

type CheckpointStore interface {
	Load(ctx context.Context, shardID string) (string, bool, error)
	TryAcquire(ctx context.Context, shardID, owner string, expiresAt time.Time) (bool, error)
	Release(ctx context.Context, shardID, owner string) error
	Save(ctx context.Context, shardID, owner, sequenceNumber string) error
}

type DynamoCheckpointStore struct {
	client DynamoDBAPI
	table  string
}

type DynamoDBAPI interface {
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

func NewDynamoCheckpointStore(client DynamoDBAPI, table string) *DynamoCheckpointStore {
	return &DynamoCheckpointStore{client: client, table: table}
}

func (s *DynamoCheckpointStore) Load(ctx context.Context, shardID string) (string, bool, error) {
	result, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(s.table),
		Key:            map[string]types.AttributeValue{"shard_id": &types.AttributeValueMemberS{Value: shardID}},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return "", false, fmt.Errorf("load checkpoint: %w", err)
	}
	if len(result.Item) == 0 {
		return "", false, nil
	}
	var item struct {
		SequenceNumber string `dynamodbav:"sequence_number"`
	}
	if err := attributevalue.UnmarshalMap(result.Item, &item); err != nil {
		return "", false, fmt.Errorf("decode checkpoint: %w", err)
	}
	return item.SequenceNumber, item.SequenceNumber != "", nil
}

func (s *DynamoCheckpointStore) TryAcquire(ctx context.Context, shardID, owner string, expiresAt time.Time) (bool, error) {
	now := time.Now().UTC()
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           aws.String(s.table),
		Key:                 map[string]types.AttributeValue{"shard_id": &types.AttributeValueMemberS{Value: shardID}},
		UpdateExpression:    aws.String("SET #owner = :owner, lease_expires_at = :lease"),
		ConditionExpression: aws.String("attribute_not_exists(#owner) OR #owner = :owner OR lease_expires_at < :now"),
		ExpressionAttributeNames: map[string]string{
			"#owner": "owner",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":owner": &types.AttributeValueMemberS{Value: owner},
			":lease": &types.AttributeValueMemberS{Value: expiresAt.UTC().Format(checkpointTimeLayout)},
			":now":   &types.AttributeValueMemberS{Value: now.Format(checkpointTimeLayout)},
		},
	})
	if err != nil {
		var conditional *types.ConditionalCheckFailedException
		if errors.As(err, &conditional) {
			return false, nil
		}
		return false, fmt.Errorf("acquire checkpoint lease: %w", err)
	}
	return true, nil
}

func (s *DynamoCheckpointStore) Release(ctx context.Context, shardID, owner string) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           aws.String(s.table),
		Key:                 map[string]types.AttributeValue{"shard_id": &types.AttributeValueMemberS{Value: shardID}},
		UpdateExpression:    aws.String("REMOVE #owner, lease_expires_at"),
		ConditionExpression: aws.String("#owner = :owner"),
		ExpressionAttributeNames: map[string]string{
			"#owner": "owner",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":owner": &types.AttributeValueMemberS{Value: owner},
		},
	})
	if err != nil {
		var conditional *types.ConditionalCheckFailedException
		if errors.As(err, &conditional) {
			return nil
		}
		return fmt.Errorf("release checkpoint lease: %w", err)
	}
	return nil
}

func (s *DynamoCheckpointStore) Save(ctx context.Context, shardID, owner, sequenceNumber string) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           aws.String(s.table),
		Key:                 map[string]types.AttributeValue{"shard_id": &types.AttributeValueMemberS{Value: shardID}},
		UpdateExpression:    aws.String("SET sequence_number = :sequence, updated_at = :now"),
		ConditionExpression: aws.String("#owner = :owner AND (attribute_not_exists(sequence_number) OR sequence_number <= :sequence)"),
		ExpressionAttributeNames: map[string]string{
			"#owner": "owner",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":owner":    &types.AttributeValueMemberS{Value: owner},
			":sequence": &types.AttributeValueMemberS{Value: sequenceNumber},
			":now":      &types.AttributeValueMemberS{Value: time.Now().UTC().Format(time.RFC3339Nano)},
		},
	})
	if err != nil {
		var conditional *types.ConditionalCheckFailedException
		if errors.As(err, &conditional) {
			return ErrCheckpointOwnership
		}
		return fmt.Errorf("save checkpoint: %w", err)
	}
	return nil
}
