package domain

import (
	"fmt"
	"path"
	"strings"
	"time"
)

type AssetStatus string

const (
	AssetPending    AssetStatus = "PENDING"
	AssetProcessing AssetStatus = "PROCESSING"
	AssetReady      AssetStatus = "READY"
	AssetFailed     AssetStatus = "FAILED"
)

type MediaType string

const (
	MediaImage MediaType = "IMAGE"
	MediaVideo MediaType = "VIDEO"
)

type Folder struct {
	PK                 string    `dynamodbav:"PK" json:"-"`
	SK                 string    `dynamodbav:"SK" json:"-"`
	EntityType         string    `dynamodbav:"entity_type" json:"-"`
	GSI1PK             string    `dynamodbav:"GSI1PK" json:"-"`
	GSI1SK             string    `dynamodbav:"GSI1SK" json:"-"`
	OrgID              string    `dynamodbav:"org_id" json:"org_id"`
	FolderID           string    `dynamodbav:"folder_id" json:"id"`
	ParentID           string    `dynamodbav:"parent_id,omitempty" json:"parent_id,omitempty"`
	Name               string    `dynamodbav:"name" json:"name"`
	ZedToken           string    `dynamodbav:"zed_token,omitempty" json:"-"`
	AuthzVersion       int64     `dynamodbav:"authz_version" json:"-"`
	SyncedAuthzVersion int64     `dynamodbav:"synced_authz_version" json:"-"`
	CreatedAt          time.Time `dynamodbav:"created_at" json:"created_at"`
	UpdatedAt          time.Time `dynamodbav:"updated_at" json:"updated_at"`
}

type Asset struct {
	PK                 string      `dynamodbav:"PK" json:"-"`
	SK                 string      `dynamodbav:"SK" json:"-"`
	EntityType         string      `dynamodbav:"entity_type" json:"-"`
	GSI1PK             string      `dynamodbav:"GSI1PK" json:"-"`
	GSI1SK             string      `dynamodbav:"GSI1SK" json:"-"`
	GSI2PK             string      `dynamodbav:"GSI2PK,omitempty" json:"-"`
	GSI2SK             string      `dynamodbav:"GSI2SK,omitempty" json:"-"`
	GSI3PK             string      `dynamodbav:"GSI3PK,omitempty" json:"-"`
	GSI3SK             string      `dynamodbav:"GSI3SK,omitempty" json:"-"`
	OrgID              string      `dynamodbav:"org_id" json:"org_id"`
	AssetID            string      `dynamodbav:"asset_id" json:"id"`
	FolderID           string      `dynamodbav:"folder_id" json:"folder_id"`
	Filename           string      `dynamodbav:"filename" json:"filename"`
	ContentType        string      `dynamodbav:"content_type" json:"content_type"`
	MediaType          MediaType   `dynamodbav:"media_type" json:"media_type"`
	SizeBytes          int64       `dynamodbav:"size_bytes" json:"size_bytes"`
	Status             AssetStatus `dynamodbav:"status" json:"status"`
	OriginalKey        string      `dynamodbav:"original_key" json:"-"`
	PreviewKey         string      `dynamodbav:"preview_key,omitempty" json:"-"`
	ThumbnailKey       string      `dynamodbav:"thumbnail_key,omitempty" json:"-"`
	PosterKey          string      `dynamodbav:"poster_key,omitempty" json:"-"`
	UploadID           string      `dynamodbav:"upload_id,omitempty" json:"-"`
	Width              int         `dynamodbav:"width,omitempty" json:"width,omitempty"`
	Height             int         `dynamodbav:"height,omitempty" json:"height,omitempty"`
	DurationMS         int64       `dynamodbav:"duration_ms,omitempty" json:"duration_ms,omitempty"`
	TTL                *int64      `dynamodbav:"ttl,omitempty" json:"-"`
	ZedToken           string      `dynamodbav:"zed_token,omitempty" json:"-"`
	AuthzVersion       int64       `dynamodbav:"authz_version" json:"-"`
	SyncedAuthzVersion int64       `dynamodbav:"synced_authz_version" json:"-"`
	UploadCompletedAt  *time.Time  `dynamodbav:"upload_completed_at,omitempty" json:"-"`
	ProcessingToken    string      `dynamodbav:"processing_token,omitempty" json:"-"`
	LeaseExpiresAt     *time.Time  `dynamodbav:"lease_expires_at,omitempty" json:"-"`
	AttemptCount       int         `dynamodbav:"attempt_count,omitempty" json:"-"`
	LastError          string      `dynamodbav:"last_error,omitempty" json:"-"`
	CreatedAt          time.Time   `dynamodbav:"created_at" json:"created_at"`
	UpdatedAt          time.Time   `dynamodbav:"updated_at" json:"updated_at"`
}

type FolderContents struct {
	Folders    []Folder `json:"folders"`
	Assets     []Asset  `json:"assets"`
	NextCursor string   `json:"next_cursor,omitempty"`
}

func NewFolder(orgID, folderID, parentID, name string, now time.Time) Folder {
	return Folder{
		PK:           fmt.Sprintf("ORG#%s#FOLDER#%s", orgID, folderID),
		SK:           "METADATA",
		EntityType:   "FOLDER",
		GSI1PK:       parentPartitionKey(orgID, parentID),
		GSI1SK:       fmt.Sprintf("FOLDER#%s#%s", strings.ToLower(name), folderID),
		OrgID:        orgID,
		FolderID:     folderID,
		ParentID:     parentID,
		Name:         name,
		AuthzVersion: 1,
		CreatedAt:    now.UTC(),
		UpdatedAt:    now.UTC(),
	}
}

func NewAsset(orgID, folderID, assetID, filename, contentType string, mediaType MediaType, size int64, now time.Time, ttl time.Time) Asset {
	originalKey := path.Join("originals", orgID, assetID, CanonicalFilename(filename, contentType))
	return Asset{
		PK:           fmt.Sprintf("ORG#%s#ASSET#%s", orgID, assetID),
		SK:           "METADATA",
		EntityType:   "ASSET",
		GSI1PK:       parentPartitionKey(orgID, folderID),
		GSI1SK:       fmt.Sprintf("ASSET#%s", assetID),
		GSI2PK:       jobPartitionKey(orgID, AssetPending),
		GSI2SK:       fmt.Sprintf("%s#%s", now.UTC().Format(time.RFC3339Nano), assetID),
		OrgID:        orgID,
		AssetID:      assetID,
		FolderID:     folderID,
		Filename:     filename,
		ContentType:  contentType,
		MediaType:    mediaType,
		SizeBytes:    size,
		Status:       AssetPending,
		OriginalKey:  originalKey,
		TTL:          int64Ptr(ttl.Unix()),
		AuthzVersion: 1,
		CreatedAt:    now.UTC(),
		UpdatedAt:    now.UTC(),
	}
}

func (a *Asset) SetFolder(folderID string, now time.Time) {
	a.FolderID = folderID
	a.GSI1PK = parentPartitionKey(a.OrgID, folderID)
	a.UpdatedAt = now.UTC()
}

func FolderKey(orgID, folderID string) map[string]string {
	return map[string]string{
		"PK": fmt.Sprintf("ORG#%s#FOLDER#%s", orgID, folderID),
		"SK": "METADATA",
	}
}

func AssetKey(orgID, assetID string) map[string]string {
	return map[string]string{
		"PK": fmt.Sprintf("ORG#%s#ASSET#%s", orgID, assetID),
		"SK": "METADATA",
	}
}

func parentPartitionKey(orgID, parentID string) string {
	return fmt.Sprintf("ORG#%s#PARENT#%s", orgID, parentID)
}

func jobPartitionKey(orgID string, status AssetStatus) string {
	return fmt.Sprintf("ORG#%s#STATUS#%s", orgID, status)
}

func int64Ptr(value int64) *int64 {
	return &value
}
