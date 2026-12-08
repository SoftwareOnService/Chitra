package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

var (
	ErrObjectNotFound = errors.New("object not found")
	ErrObjectMismatch = errors.New("uploaded object does not match reservation")
)

type S3API interface {
	CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

type ObjectInfo struct {
	Size        int64
	ContentType string
	ETag        string
}

type UploadTarget struct {
	URL       string              `json:"url"`
	Method    string              `json:"method"`
	Headers   map[string][]string `json:"headers,omitempty"`
	ExpiresAt time.Time           `json:"expires_at"`
}

type PartTarget struct {
	PartNumber int32     `json:"part_number"`
	URL        string    `json:"url"`
	Method     string    `json:"method"`
	Offset     int64     `json:"offset"`
	Length     int64     `json:"length"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type CompletedPart struct {
	PartNumber int32  `json:"part_number"`
	ETag       string `json:"etag"`
}

type S3Store struct {
	client      S3API
	presign     *s3.PresignClient
	bucket      string
	uploadTTL   time.Duration
	downloadTTL time.Duration
}

func NewS3Store(client *s3.Client, presign *s3.PresignClient, bucket string, uploadTTL, downloadTTL time.Duration) *S3Store {
	return &S3Store{
		client:      client,
		presign:     presign,
		bucket:      bucket,
		uploadTTL:   uploadTTL,
		downloadTTL: downloadTTL,
	}
}

func (s *S3Store) PresignPut(ctx context.Context, key, contentType string, size int64) (UploadTarget, error) {
	request, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, func(options *s3.PresignOptions) {
		options.Expires = s.uploadTTL
	})
	if err != nil {
		return UploadTarget{}, fmt.Errorf("presign put object: %w", err)
	}
	return UploadTarget{
		URL:       request.URL,
		Method:    request.Method,
		Headers:   clientSettableHeaders(request.SignedHeader),
		ExpiresAt: time.Now().Add(s.uploadTTL).UTC(),
	}, nil
}

// clientSettableHeaders omits transport-controlled headers. Browsers set Host
// and Content-Length themselves; attempting to set them from JavaScript fails.
// The presigned signature still covers them, and the browser sends the reserved
// content length from the request body.
func clientSettableHeaders(headers map[string][]string) map[string][]string {
	result := make(map[string][]string, len(headers))
	for name, values := range headers {
		switch strings.ToLower(name) {
		case "host", "content-length":
			continue
		default:
			result[name] = values
		}
	}
	return result
}

func (s *S3Store) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	response, err := s.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", fmt.Errorf("create multipart upload: %w", err)
	}
	if response.UploadId == nil || *response.UploadId == "" {
		return "", errors.New("create multipart upload returned an empty upload id")
	}
	return *response.UploadId, nil
}

func (s *S3Store) PresignParts(ctx context.Context, key, uploadID string, size, partSize int64) ([]PartTarget, error) {
	partCount := int((size + partSize - 1) / partSize)
	if partCount < 1 || partCount > 10000 {
		return nil, fmt.Errorf("invalid multipart part count %d", partCount)
	}
	parts := make([]PartTarget, 0, partCount)
	for index := 0; index < partCount; index++ {
		partNumber := int32(index + 1)
		offset := int64(index) * partSize
		length := partSize
		if remaining := size - offset; remaining < length {
			length = remaining
		}
		request, err := s.presign.PresignUploadPart(ctx, &s3.UploadPartInput{
			Bucket:        aws.String(s.bucket),
			Key:           aws.String(key),
			UploadId:      aws.String(uploadID),
			PartNumber:    aws.Int32(partNumber),
			ContentLength: aws.Int64(length),
		}, func(options *s3.PresignOptions) {
			options.Expires = s.uploadTTL
		})
		if err != nil {
			return nil, fmt.Errorf("presign upload part %d: %w", partNumber, err)
		}
		parts = append(parts, PartTarget{
			PartNumber: partNumber,
			URL:        request.URL,
			Method:     request.Method,
			Offset:     offset,
			Length:     length,
			ExpiresAt:  time.Now().Add(s.uploadTTL).UTC(),
		})
	}
	return parts, nil
}

func (s *S3Store) CompleteMultipart(ctx context.Context, key, uploadID string, parts []CompletedPart) error {
	if len(parts) == 0 {
		return errors.New("at least one completed part is required")
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })
	completed := make([]types.CompletedPart, 0, len(parts))
	seen := make(map[int32]struct{}, len(parts))
	for _, part := range parts {
		if part.PartNumber < 1 || part.PartNumber > 10000 {
			return fmt.Errorf("invalid part number %d", part.PartNumber)
		}
		if _, ok := seen[part.PartNumber]; ok {
			return fmt.Errorf("duplicate part number %d", part.PartNumber)
		}
		if strings.TrimSpace(part.ETag) == "" {
			return fmt.Errorf("part %d has an empty ETag", part.PartNumber)
		}
		seen[part.PartNumber] = struct{}{}
		completed = append(completed, types.CompletedPart{
			PartNumber: aws.Int32(part.PartNumber),
			ETag:       aws.String(strings.Trim(part.ETag, "\"")),
		})
	}
	_, err := s.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(s.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completed,
		},
	})
	if err != nil {
		return fmt.Errorf("complete multipart upload: %w", err)
	}
	return nil
}

func (s *S3Store) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := s.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(s.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	if err != nil {
		return fmt.Errorf("abort multipart upload: %w", err)
	}
	return nil
}

func (s *S3Store) Head(ctx context.Context, key string) (ObjectInfo, error) {
	response, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		var apiError smithy.APIError
		if errors.As(err, &apiError) {
			switch apiError.ErrorCode() {
			case "NotFound", "NoSuchKey", "404":
				return ObjectInfo{}, ErrObjectNotFound
			}
		}
		return ObjectInfo{}, fmt.Errorf("head object: %w", err)
	}
	info := ObjectInfo{}
	if response.ContentLength != nil {
		info.Size = *response.ContentLength
	}
	if response.ContentType != nil {
		info.ContentType = *response.ContentType
	}
	if response.ETag != nil {
		info.ETag = strings.Trim(*response.ETag, "\"")
	}
	return info, nil
}

func (s *S3Store) VerifyObject(ctx context.Context, key, contentType string, size int64) (ObjectInfo, error) {
	info, err := s.Head(ctx, key)
	if err != nil {
		return ObjectInfo{}, err
	}
	if info.Size != size {
		return info, fmt.Errorf("%w: expected %d bytes, got %d", ErrObjectMismatch, size, info.Size)
	}
	if !strings.EqualFold(strings.TrimSpace(strings.Split(info.ContentType, ";")[0]), contentType) {
		return info, fmt.Errorf("%w: expected content type %q, got %q", ErrObjectMismatch, contentType, info.ContentType)
	}
	return info, nil
}

func (s *S3Store) PresignGet(ctx context.Context, key, filename, contentType, disposition string) (string, time.Time, error) {
	mediaType := strings.TrimSpace(strings.Split(contentType, ";")[0])
	if mediaType == "" {
		mediaType = "application/octet-stream"
		switch strings.ToLower(filepath.Ext(key)) {
		case ".webp":
			mediaType = "image/webp"
		case ".mp4":
			mediaType = "video/mp4"
		}
	}
	contentDisposition := mime.FormatMediaType(disposition, map[string]string{"filename": filename})
	request, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(key),
		ResponseContentType:        aws.String(mediaType),
		ResponseContentDisposition: aws.String(contentDisposition),
	}, func(options *s3.PresignOptions) {
		options.Expires = s.downloadTTL
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("presign get object: %w", err)
	}
	return request.URL, time.Now().Add(s.downloadTTL).UTC(), nil
}

func (s *S3Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	response, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("get object: %w", err)
	}
	return response.Body, nil
}

func (s *S3Store) Put(ctx context.Context, key, contentType string, body io.Reader) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
		Body:        body,
	})
	if err != nil {
		return fmt.Errorf("put object: %w", err)
	}
	return nil
}

func (s *S3Store) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

// PartSize returns a part size that keeps the upload within S3's 10,000-part
// limit while avoiding tiny parts for small files.
func PartSize(size int64) int64 {
	const (
		minPartSize = int64(8 * 1024 * 1024)
		maxParts    = int64(10000)
	)
	partSize := minPartSize
	if required := (size + maxParts - 1) / maxParts; required > partSize {
		partSize = required
	}
	// Round up to a whole MiB so offsets remain predictable for clients.
	const mib = int64(1024 * 1024)
	if remainder := partSize % mib; remainder != 0 {
		partSize += mib - remainder
	}
	return partSize
}
