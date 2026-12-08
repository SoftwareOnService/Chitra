package repository

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/SoftwareOnService/Chitra/internal/domain"
)

var (
	ErrNotFound      = errors.New("resource not found")
	ErrConflict      = errors.New("resource state conflict")
	ErrAlreadyExists = errors.New("resource already exists")
	ErrLeaseLost     = errors.New("processing lease lost")
)

type StructuralPage struct {
	Folders    []domain.Folder
	Assets     []domain.Asset
	NextCursor map[string]types.AttributeValue
}

type Store interface {
	CreateFolder(ctx context.Context, folder domain.Folder) error
	GetFolder(ctx context.Context, orgID, folderID string) (domain.Folder, error)
	ListFolderContents(ctx context.Context, orgID, folderID, cursor string, limit int32) (domain.FolderContents, error)
	ListStructuralItems(ctx context.Context, entityType string, cursor map[string]types.AttributeValue, limit int32) (StructuralPage, error)

	CreateAsset(ctx context.Context, asset domain.Asset) error
	GetAsset(ctx context.Context, orgID, assetID string) (domain.Asset, error)
	MoveAsset(ctx context.Context, orgID, assetID, sourceFolderID, targetFolderID string, now time.Time) error
	MarkUploadCompleted(ctx context.Context, orgID, assetID string, now time.Time) error

	ClaimAsset(ctx context.Context, orgID, assetID, workerID string, now, leaseExpiresAt time.Time) (domain.Asset, error)
	RenewLease(ctx context.Context, orgID, assetID, workerID string, leaseExpiresAt time.Time) error
	ListExpiredProcessing(ctx context.Context, now time.Time, limit int32) ([]domain.Asset, error)
	MarkAssetReady(ctx context.Context, asset domain.Asset, workerID string, now time.Time) error
	MarkAssetPending(ctx context.Context, orgID, assetID, workerID, message string, now time.Time) error
	MarkAssetFailed(ctx context.Context, orgID, assetID, workerID, message string, now time.Time) error

	SetAssetZedToken(ctx context.Context, orgID, assetID, token string) error
	SetFolderZedToken(ctx context.Context, orgID, folderID, token string) error
	CompleteAuthorizationSync(ctx context.Context, orgID, resourceType, resourceID string, version int64, token string) error
}

type UploadPart struct {
	PartNumber int32  `json:"part_number"`
	ETag       string `json:"etag"`
}
