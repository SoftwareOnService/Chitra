package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/oklog/ulid/v2"

	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/media"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

// TODO: Read this god damn file
type SQSAPI interface {
	ReceiveMessage(ctx context.Context, params *sqs.ReceiveMessageInput, optFns ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, params *sqs.DeleteMessageInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
	ChangeMessageVisibility(ctx context.Context, params *sqs.ChangeMessageVisibilityInput, optFns ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityOutput, error)
}

type BlobStore interface {
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Put(ctx context.Context, key, contentType string, body io.Reader) error
	Head(ctx context.Context, key string) (storage.ObjectInfo, error)
}

type Worker struct {
	cfg       config.Config
	mediaType domain.MediaType
	queueURL  string
	store     repository.Store
	objects   BlobStore
	sqs       SQSAPI
	processor *media.Processor
	log       *slog.Logger
	now       func() time.Time
}

func New(cfg config.Config, mediaType domain.MediaType, queueURL string, store repository.Store, objects BlobStore, sqsClient SQSAPI, processor *media.Processor, logger *slog.Logger) *Worker {
	return &Worker{
		cfg:       cfg,
		mediaType: mediaType,
		queueURL:  queueURL,
		store:     store,
		objects:   objects,
		sqs:       sqsClient,
		processor: processor,
		log:       logger,
		now:       time.Now,
	}
}

func (w *Worker) Run(ctx context.Context) error {
	concurrency, visibility, heartbeatInterval := w.settings()
	semaphore := make(chan struct{}, concurrency)
	jobContext, stopJobs := context.WithCancel(context.Background())
	defer stopJobs()

	var jobs sync.WaitGroup
	reconcilerContext, stopReconciler := context.WithCancel(ctx)
	reconcilerDone := make(chan struct{})
	go func() {
		w.reconcilerLoop(reconcilerContext, jobContext, semaphore, &jobs, visibility, heartbeatInterval)
		close(reconcilerDone)
	}()

	pollDone := make(chan struct{})
	go func() {
		w.poll(ctx, jobContext, semaphore, &jobs, visibility, heartbeatInterval)
		close(pollDone)
	}()

	<-ctx.Done()
	stopReconciler()
	<-reconcilerDone
	<-pollDone

	// Stop accepting work first, then give active jobs a bounded drain period.
	done := make(chan struct{}) 
	go func() {
		jobs.Wait()
		close(done)
	}()
	select { // ? how this case work?
	case <-done:
	case <-time.After(w.cfg.WorkerShutdownGrace):
		w.log.Warn("shutdown grace expired; cancelling active jobs", "media_type", w.mediaType)
		stopJobs()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			w.log.Error("jobs did not stop after cancellation", "media_type", w.mediaType)
		}
	}
	return nil
}

func (w *Worker) settings() (int, int32, time.Duration) {
	if w.mediaType == domain.MediaVideo {
		return w.cfg.VideoConcurrency, 900, 60 * time.Second
	}
	return w.cfg.ImageConcurrency, 60, 20 * time.Second
}

func (w *Worker) poll(ctx, jobContext context.Context, semaphore chan struct{}, jobs *sync.WaitGroup, visibility int32, heartbeatInterval time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		select {
		case semaphore <- struct{}{}:
		case <-ctx.Done():
			return
		}

		output, err := w.sqs.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:              aws.String(w.queueURL),
			MaxNumberOfMessages:   1,
			WaitTimeSeconds:       w.cfg.WorkerPollWaitSeconds,
			VisibilityTimeout:     visibility,
			AttributeNames:        []types.QueueAttributeName{types.QueueAttributeNameAll},
			MessageAttributeNames: []string{"All"},
		})
		if err != nil {
			<-semaphore
			if ctx.Err() != nil {
				return
			}
			w.log.Error("receive message", "error", err, "media_type", w.mediaType)
			time.Sleep(time.Second)
			continue
		}
		if len(output.Messages) == 0 {
			<-semaphore
			continue
		}

		message := output.Messages[0]
		jobs.Add(1)
		go func() {
			defer jobs.Done()
			defer func() { <-semaphore }()
			w.handleMessage(jobContext, message, visibility, heartbeatInterval)
		}()
	}
}

func (w *Worker) handleMessage(ctx context.Context, message types.Message, visibility int32, heartbeatInterval time.Duration) {
	receiptHandle := aws.ToString(message.ReceiptHandle)
	asset, orgID, assetID, err := w.assetForMessage(ctx, message)
	if err != nil {
		w.log.Error("invalid queue message", "error", err)
		return
	}
	if asset == nil {
		return
	}

	workerID := ulid.Make().String()
	leaseDuration := w.leaseDuration(visibility)
	claimed, err := w.store.ClaimAsset(ctx, orgID, assetID, workerID, w.now().UTC(), w.now().UTC().Add(leaseDuration))
	if err != nil {
		if errors.Is(err, repository.ErrConflict) || errors.Is(err, repository.ErrLeaseLost) {
			w.handleClaimConflict(ctx, receiptHandle, orgID, assetID)
			return
		}
		w.log.Error("claim asset", "error", err, "asset_id", assetID)
		w.releaseClaim(ctx, orgID, assetID, workerID)
		return
	}

	w.runClaimedJob(ctx, &claimed, workerID, receiptHandle, visibility, heartbeatInterval, true)
}

func (w *Worker) runClaimedJob(
	ctx context.Context,
	asset *domain.Asset,
	workerID, receiptHandle string,
	visibility int32,
	heartbeatInterval time.Duration,
	hasMessage bool,
) {
	jobContext, cancel := context.WithCancelCause(ctx)
	timeoutTimer := time.AfterFunc(w.cfg.WorkerJobTimeout, func() {
		cancel(context.DeadlineExceeded)
	})
	defer timeoutTimer.Stop()

	heartbeatStop := make(chan struct{})
	heartbeatDone := make(chan struct{})
	go func() {
		w.heartbeat(jobContext, heartbeatStop, asset.OrgID, asset.AssetID, workerID, receiptHandle, visibility, w.leaseDuration(visibility), heartbeatInterval, cancel)
		close(heartbeatDone)
	}()

	attempts := asset.AttemptCount
	var processErr error
	for {
		processErr = w.process(jobContext, asset, workerID)
		if processErr == nil {
			break
		}
		cause := context.Cause(jobContext)
		if errors.Is(processErr, repository.ErrLeaseLost) || errors.Is(cause, repository.ErrLeaseLost) {
			break
		}
		if jobContext.Err() != nil {
			break
		}
		if isPermanent(processErr) || attempts >= 3 {
			break
		}
		attempts++
		select {
		case <-time.After(time.Duration(attempts) * 2 * time.Second):
		case <-jobContext.Done():
		}
	}

	cancelCause := context.Cause(jobContext)
	cancel(context.Canceled)
	close(heartbeatStop)
	<-heartbeatDone

	w.finishJob(ctx, asset, workerID, receiptHandle, hasMessage, processErr, cancelCause, attempts)
}

func (w *Worker) finishJob(
	ctx context.Context,
	asset *domain.Asset,
	workerID, receiptHandle string,
	hasMessage bool,
	processErr error,
	cancelCause error,
	attempts int,
) {
	cleanupContext, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancelCleanup()

	if processErr == nil {
		if hasMessage {
			if _, err := w.sqs.DeleteMessage(cleanupContext, &sqs.DeleteMessageInput{
				QueueUrl:      aws.String(w.queueURL),
				ReceiptHandle: aws.String(receiptHandle),
			}); err != nil {
				w.log.Error("delete completed message", "error", err, "asset_id", asset.AssetID)
			}
		}
		return
	}

	w.log.Error("process asset", "error", processErr, "asset_id", asset.AssetID, "attempt", attempts)
	if errors.Is(processErr, repository.ErrLeaseLost) || errors.Is(cancelCause, repository.ErrLeaseLost) {
		return
	}

	if isPermanent(processErr) || attempts >= 3 {
		if err := w.store.MarkAssetFailed(cleanupContext, asset.OrgID, asset.AssetID, workerID, processErr.Error(), w.now().UTC()); err != nil {
			w.log.Error("mark asset failed", "error", err, "asset_id", asset.AssetID)
		}
		// Leave the message for SQS redrive so the DLQ captures the failure.
		return
	}

	if !hasMessage {
		// A reconciler-owned job has no queue message. Leaving it PROCESSING
		// with an expiring lease lets the next reconciliation pass retry it.
		return
	}

	if err := w.store.MarkAssetPending(cleanupContext, asset.OrgID, asset.AssetID, workerID, processErr.Error(), w.now().UTC()); err != nil {
		w.log.Error("mark asset pending", "error", err, "asset_id", asset.AssetID)
		return
	}
	if _, err := w.sqs.ChangeMessageVisibility(cleanupContext, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(w.queueURL),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: 30,
	}); err != nil {
		w.log.Error("reset message visibility", "error", err, "asset_id", asset.AssetID)
	}
}

func (w *Worker) process(ctx context.Context, asset *domain.Asset, workerID string) error {
	workDir, err := os.MkdirTemp(w.cfg.WorkDir, "chitra-"+asset.AssetID+"-")
	if err != nil {
		return fmt.Errorf("create work directory: %w", err)
	}
	defer os.RemoveAll(workDir)

	sourcePath := filepath.Join(workDir, "source"+filepath.Ext(asset.Filename))
	if err := w.download(ctx, asset, sourcePath); err != nil {
		return err
	}
	if err := w.processor.Validate(sourcePath, asset.MediaType, asset.ContentType); err != nil {
		return err
	}
	info, err := w.processor.Probe(ctx, sourcePath)
	if err != nil {
		return err
	}

	previewKey, thumbnailKey, posterKey := asset.MediaType.OutputKeysForAttempt(asset.OrgID, asset.AssetID, workerID)
	switch asset.MediaType {
	case domain.MediaImage:
		thumbnailPath := filepath.Join(workDir, "thumb_wm.webp")
		if err := w.processor.ProcessImage(ctx, sourcePath, thumbnailPath); err != nil {
			return err
		}
		if err := w.upload(ctx, thumbnailKey, "image/webp", thumbnailPath); err != nil {
			return err
		}
		asset.ThumbnailKey = thumbnailKey
	case domain.MediaVideo:
		previewPath := filepath.Join(workDir, "720p.mp4")
		posterPath := filepath.Join(workDir, "poster.webp")
		if err := w.processor.ProcessVideo(ctx, sourcePath, previewPath, posterPath); err != nil {
			return err
		}
		if err := w.upload(ctx, previewKey, "video/mp4", previewPath); err != nil {
			return err
		}
		if err := w.upload(ctx, posterKey, "image/webp", posterPath); err != nil {
			return err
		}
		asset.PreviewKey = previewKey
		asset.PosterKey = posterKey
	default:
		return fmt.Errorf("%w: unsupported media type %q", media.ErrInvalidMedia, asset.MediaType)
	}

	asset.Width = info.Width
	asset.Height = info.Height
	if asset.MediaType == domain.MediaVideo {
		asset.DurationMS = info.DurationMS
	}
	return w.store.MarkAssetReady(ctx, *asset, workerID, w.now().UTC())
}

func (w *Worker) assetForMessage(ctx context.Context, message types.Message) (*domain.Asset, string, string, error) {
	var event struct {
		Detail struct {
			Bucket struct {
				Name string `json:"name"`
			} `json:"bucket"`
			Object struct {
				Key string `json:"key"`
			} `json:"object"`
		} `json:"detail"`
	}
	if err := json.Unmarshal([]byte(aws.ToString(message.Body)), &event); err != nil {
		return nil, "", "", fmt.Errorf("decode event: %w", err)
	}
	if event.Detail.Bucket.Name != w.cfg.MediaBucket {
		return nil, "", "", fmt.Errorf("unexpected bucket %q", event.Detail.Bucket.Name)
	}
	rawKey := event.Detail.Object.Key
	parts := strings.Split(rawKey, "/")
	if len(parts) != 4 || parts[0] != "originals" {
		return nil, "", "", fmt.Errorf("unexpected object key %q", rawKey)
	}
	orgID, assetID := parts[1], parts[2]
	if _, err := ulid.Parse(assetID); err != nil {
		return nil, "", "", fmt.Errorf("invalid asset id in key: %w", err)
	}
	asset, err := w.store.GetAsset(ctx, orgID, assetID)
	if err != nil {
		return nil, "", "", err
	}
	if asset.OriginalKey != rawKey {
		// S3 event notifications URL-encode object keys. Floci normally
		// preserves the raw key, so only fall back to decoding when the raw
		// value does not match the reserved key.
		decodedKey, decodeErr := url.QueryUnescape(rawKey)
		if decodeErr != nil || asset.OriginalKey != decodedKey {
			return nil, "", "", fmt.Errorf("event key does not match asset original key")
		}
	}
	return &asset, orgID, assetID, nil
}

func (w *Worker) handleClaimConflict(ctx context.Context, receiptHandle, orgID, assetID string) {
	asset, err := w.store.GetAsset(ctx, orgID, assetID)
	if err != nil {
		w.log.Error("load conflicted asset", "error", err, "asset_id", assetID)
		return
	}
	switch asset.Status {
	case domain.AssetReady:
		_, _ = w.sqs.DeleteMessage(context.WithoutCancel(ctx), &sqs.DeleteMessageInput{
			QueueUrl:      aws.String(w.queueURL),
			ReceiptHandle: aws.String(receiptHandle),
		})
	case domain.AssetFailed:
		// Leave the message for SQS redrive so the DLQ captures the failure.
	case domain.AssetProcessing:
		// Another worker owns the active lease. Keep this delivery from
		// consuming the redrive budget by hiding it until the lease expires.
		if asset.LeaseExpiresAt != nil {
			remaining := asset.LeaseExpiresAt.Sub(w.now().UTC())
			if remaining > 0 {
				jitter := time.Duration(w.now().UnixNano()%5+1) * time.Second
				w.setVisibility(ctx, receiptHandle, int32((remaining + jitter).Seconds()))
				return
			}
		}
		w.setVisibility(ctx, receiptHandle, 1)
	case domain.AssetPending:
		w.setVisibility(ctx, receiptHandle, 1)
	}
}

func (w *Worker) setVisibility(ctx context.Context, receiptHandle string, seconds int32) {
	if seconds < 1 {
		seconds = 1
	}
	if seconds > 43200 {
		seconds = 43200
	}
	_, _ = w.sqs.ChangeMessageVisibility(context.WithoutCancel(ctx), &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(w.queueURL),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: seconds,
	})
}

func (w *Worker) releaseClaim(ctx context.Context, orgID, assetID, workerID string) {
	releaseContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	asset, err := w.store.GetAsset(releaseContext, orgID, assetID)
	if err != nil {
		return
	}
	if asset.Status != domain.AssetProcessing || asset.ProcessingToken != workerID {
		return
	}
	if err := w.store.MarkAssetPending(releaseContext, orgID, assetID, workerID, "claim interrupted", w.now().UTC()); err != nil {
		w.log.Error("release interrupted claim", "error", err, "asset_id", assetID)
	}
}

func (w *Worker) heartbeat(
	ctx context.Context,
	done <-chan struct{},
	orgID, assetID, workerID, receiptHandle string,
	visibility int32,
	leaseDuration, interval time.Duration,
	cancel context.CancelCauseFunc,
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	leaseFailures := 0
	visibilityFailures := 0
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			callContext, cancelCall := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			err := w.store.RenewLease(callContext, orgID, assetID, workerID, w.now().UTC().Add(leaseDuration))
			cancelCall()
			if err != nil {
				if errors.Is(err, repository.ErrConflict) || errors.Is(err, repository.ErrLeaseLost) {
					cancel(repository.ErrLeaseLost)
					return
				}
				leaseFailures++
				w.log.Error("renew processing lease", "error", err, "asset_id", assetID, "failures", leaseFailures)
				if leaseFailures >= 3 {
					cancel(fmt.Errorf("renew lease: %w", err))
					return
				}
			} else {
				leaseFailures = 0
			}

			if receiptHandle == "" {
				continue
			}
			callContext, cancelCall = context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			_, err = w.sqs.ChangeMessageVisibility(callContext, &sqs.ChangeMessageVisibilityInput{
				QueueUrl:          aws.String(w.queueURL),
				ReceiptHandle:     aws.String(receiptHandle),
				VisibilityTimeout: visibility,
			})
			cancelCall()
			if err != nil {
				visibilityFailures++
				w.log.Error("extend message visibility", "error", err, "asset_id", assetID, "failures", visibilityFailures)
				if visibilityFailures >= 3 {
					cancel(fmt.Errorf("extend visibility: %w", err))
					return
				}
			} else {
				visibilityFailures = 0
			}
		}
	}
}

func (w *Worker) reconcilerLoop(ctx, jobContext context.Context, semaphore chan struct{}, jobs *sync.WaitGroup, visibility int32, heartbeatInterval time.Duration) {
	ticker := time.NewTicker(w.cfg.WorkerReconcileInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.reconcileExpired(ctx, jobContext, semaphore, jobs, visibility, heartbeatInterval)
		}
	}
}

func (w *Worker) reconcileExpired(ctx, jobContext context.Context, semaphore chan struct{}, jobs *sync.WaitGroup, visibility int32, heartbeatInterval time.Duration) {
	assets, err := w.store.ListExpiredProcessing(ctx, w.now().UTC(), 25)
	if err != nil {
		w.log.Error("list expired processing leases", "error", err)
		return
	}
	for _, asset := range assets {
		if asset.MediaType != w.mediaType {
			continue
		}
		select {
		case semaphore <- struct{}{}:
		case <-ctx.Done():
			return
		}
		jobs.Add(1)
		go func(asset domain.Asset) {
			defer jobs.Done()
			defer func() { <-semaphore }()
			workerID := ulid.Make().String()
			leaseDuration := w.leaseDuration(visibility)
			claimed, err := w.store.ClaimAsset(jobContext, asset.OrgID, asset.AssetID, workerID, w.now().UTC(), w.now().UTC().Add(leaseDuration))
			if err != nil {
				return
			}
			w.runClaimedJob(jobContext, &claimed, workerID, "", visibility, heartbeatInterval, false)
		}(asset)
	}
}

func (w *Worker) leaseDuration(visibility int32) time.Duration {
	return time.Duration(visibility)*time.Second + w.cfg.WorkerVisibilityGrace
}

func (w *Worker) download(ctx context.Context, asset *domain.Asset, destination string) error {
	body, err := w.objects.Get(ctx, asset.OriginalKey)
	if err != nil {
		return err
	}
	defer body.Close()

	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(file, io.LimitReader(body, asset.SizeBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != asset.SizeBytes {
		return fmt.Errorf("%w: expected %d bytes, downloaded %d", media.ErrInvalidMedia, asset.SizeBytes, written)
	}
	return nil
}

func (w *Worker) upload(ctx context.Context, key, contentType, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return w.objects.Put(ctx, key, contentType, file)
}

func isPermanent(err error) bool {
	return errors.Is(err, media.ErrInvalidMedia) || errors.Is(err, storage.ErrObjectMismatch)
}
