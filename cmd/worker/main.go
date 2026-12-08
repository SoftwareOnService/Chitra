package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/media"
	"github.com/SoftwareOnService/Chitra/internal/platform/awsclient"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
	"github.com/SoftwareOnService/Chitra/internal/worker"
)

func main() {
	mediaTypeFlag := flag.String("media-type", "image", "media type to process: image or video")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	var mediaType domain.MediaType
	queueURL := cfg.ImageQueueURL
	switch *mediaTypeFlag {
	case "image":
		mediaType = domain.MediaImage
	case "video":
		mediaType = domain.MediaVideo
		queueURL = cfg.VideoQueueURL
	default:
		logger.Error("invalid media type", "value", *mediaTypeFlag)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	clients, err := awsclient.New(ctx, cfg)
	if err != nil {
		logger.Error("create AWS clients", "error", err)
		os.Exit(1)
	}
	store := repository.NewDynamoStore(clients.DynamoDB, cfg.MetadataTable)
	objects := storage.NewS3Store(clients.S3, clients.S3Presign, cfg.MediaBucket, cfg.UploadURLTTL, cfg.DownloadURLTTL)
	processor := media.NewProcessor(cfg.FFmpegPath, cfg.FFprobePath, cfg.WatermarkPath)
	mediaWorker := worker.New(cfg, mediaType, queueURL, store, objects, clients.SQS, processor, logger)

	logger.Info("starting media worker", "media_type", mediaType, "queue", queueURL)
	if err := mediaWorker.Run(ctx); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}
