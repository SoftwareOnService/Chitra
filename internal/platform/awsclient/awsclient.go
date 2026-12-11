package awsclient

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	chitraconfig "github.com/SoftwareOnService/Chitra/internal/config"
)

type Clients struct {
	Config          aws.Config
	S3              *s3.Client
	S3Presign       *s3.PresignClient
	DynamoDB        *dynamodb.Client
	DynamoDBStreams *dynamodbstreams.Client
	SQS             *sqs.Client
}

func New(ctx context.Context, cfg chitraconfig.Config) (*Clients, error) {
	options := []func(*config.LoadOptions) error{
		config.WithRegion(cfg.AWSRegion),
	}

	if cfg.AWSEndpoint != "" {
		options = append(options, config.WithBaseEndpoint(cfg.AWSEndpoint))
	}

	if cfg.IsLocal() {
		// Local emulators use fake credentials. Production uses the standard AWS
		// credential chain and never takes this branch.
		options = append(options, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider("test", "test", ""),
		))
	}

	awsCfg, err := config.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}

	s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = cfg.S3UsePathStyle
	})
	presignS3Client := s3Client
	if cfg.AWSPresignEndpoint != "" {
		presignS3Client = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
			o.UsePathStyle = cfg.S3UsePathStyle
			o.BaseEndpoint = aws.String(cfg.AWSPresignEndpoint)
		})
	}

	return &Clients{
		Config:          awsCfg,
		S3:              s3Client,
		S3Presign:       s3.NewPresignClient(presignS3Client),
		DynamoDB:        dynamodb.NewFromConfig(awsCfg),
		DynamoDBStreams: dynamodbstreams.NewFromConfig(awsCfg),
		SQS:             sqs.NewFromConfig(awsCfg),
	}, nil
}
