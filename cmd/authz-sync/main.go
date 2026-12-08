package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/authzsync"
	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/platform/awsclient"
	"github.com/SoftwareOnService/Chitra/internal/repository"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	clients, err := awsclient.New(ctx, cfg)
	if err != nil {
		logger.Error("create AWS clients", "error", err)
		os.Exit(1)
	}
	authorizer, err := authz.NewSpiceDB(cfg.SpiceDBEndpoint, cfg.SpiceDBPresharedKey, cfg.SpiceDBPlaintext)
	if err != nil {
		logger.Error("create SpiceDB client", "error", err)
		os.Exit(1)
	}
	defer authorizer.Close()

	streamARN := cfg.MetadataStreamARN
	if streamARN == "" {
		table, err := clients.DynamoDB.DescribeTable(ctx, &dynamodb.DescribeTableInput{
			TableName: aws.String(cfg.MetadataTable),
		})
		if err != nil {
			logger.Error("describe metadata table", "error", err)
			os.Exit(1)
		}
		if table.Table == nil || table.Table.LatestStreamArn == nil {
			logger.Error("metadata table has no stream ARN")
			os.Exit(1)
		}
		streamARN = *table.Table.LatestStreamArn
	}

	store := repository.NewDynamoStore(clients.DynamoDB, cfg.MetadataTable)
	checkpoints := authzsync.NewDynamoCheckpointStore(clients.DynamoDB, cfg.AuthzSyncCheckpointTable)
	consumer := authzsync.NewConsumer(clients.DynamoDBStreams, checkpoints, store, authorizer, streamARN, cfg.AuthzBackfillOnStartup, logger)

	logger.Info("starting authorization sync", "stream_arn", streamARN)
	if err := consumer.Run(ctx); err != nil {
		logger.Error("authorization sync stopped", "error", err)
		os.Exit(1)
	}
}
