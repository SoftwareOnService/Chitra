package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewFolderKeys(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 6, time.FixedZone("offset", 5*60*60))

	folder := NewFolder("org-1", "folder-1", "parent-1", "My Folder", now)

	assert.Equal(t, "ORG#org-1#FOLDER#folder-1", folder.PK)
	assert.Equal(t, "METADATA", folder.SK)
	assert.Equal(t, "FOLDER", folder.EntityType)
	assert.Equal(t, "ORG#org-1#PARENT#parent-1", folder.GSI1PK)
	assert.Equal(t, "FOLDER#my folder#folder-1", folder.GSI1SK)
	assert.Equal(t, "org-1", folder.OrgID)
	assert.Equal(t, "folder-1", folder.FolderID)
	assert.Equal(t, "parent-1", folder.ParentID)
	assert.Equal(t, "My Folder", folder.Name)
	assert.Equal(t, int64(1), folder.AuthzVersion)
	assert.Equal(t, int64(0), folder.SyncedAuthzVersion)
	assert.Equal(t, now.UTC(), folder.CreatedAt)
	assert.Equal(t, now.UTC(), folder.UpdatedAt)
	assert.Equal(t, time.UTC, folder.CreatedAt.Location())
}

func TestNewFolderRootParent(t *testing.T) {
	now := time.Date(2026, time.February, 3, 4, 5, 6, 0, time.UTC)

	folder := NewFolder("org-1", "folder-1", "", "Root", now)

	assert.Equal(t, "ORG#org-1#PARENT#", folder.GSI1PK)
	assert.Equal(t, "FOLDER#root#folder-1", folder.GSI1SK)
}

func TestNewAssetKeys(t *testing.T) {
	now := time.Date(2026, time.March, 4, 5, 6, 7, 8, time.FixedZone("offset", -7*60*60))
	ttl := now.Add(24 * time.Hour)

	asset := NewAsset("org-1", "folder-1", "asset-1", "Photo.JPG", "image/jpeg", MediaImage, 1234, now, ttl)

	assert.Equal(t, "ORG#org-1#ASSET#asset-1", asset.PK)
	assert.Equal(t, "METADATA", asset.SK)
	assert.Equal(t, "ASSET", asset.EntityType)
	assert.Equal(t, "ORG#org-1#PARENT#folder-1", asset.GSI1PK)
	assert.Equal(t, "ASSET#asset-1", asset.GSI1SK)
	assert.Equal(t, "ORG#org-1#STATUS#PENDING", asset.GSI2PK)
	assert.Equal(t, now.UTC().Format(time.RFC3339Nano)+"#asset-1", asset.GSI2SK)
	assert.Equal(t, "org-1", asset.OrgID)
	assert.Equal(t, "asset-1", asset.AssetID)
	assert.Equal(t, "folder-1", asset.FolderID)
	assert.Equal(t, "Photo.JPG", asset.Filename)
	assert.Equal(t, "image/jpeg", asset.ContentType)
	assert.Equal(t, MediaImage, asset.MediaType)
	assert.Equal(t, int64(1234), asset.SizeBytes)
	assert.Equal(t, AssetPending, asset.Status)
	assert.Equal(t, "originals/org-1/asset-1/Photo.jpg", asset.OriginalKey)
	assert.Equal(t, int64(1), asset.AuthzVersion)
	assert.Equal(t, int64(0), asset.SyncedAuthzVersion)
	require.NotNil(t, asset.TTL)
	assert.Equal(t, ttl.Unix(), *asset.TTL)
	assert.Equal(t, now.UTC(), asset.CreatedAt)
	assert.Equal(t, now.UTC(), asset.UpdatedAt)
	assert.Equal(t, time.UTC, asset.CreatedAt.Location())
}

func TestNewAssetKeyHelpers(t *testing.T) {
	assert.Equal(t, map[string]string{
		"PK": "ORG#org-1#ASSET#asset-1",
		"SK": "METADATA",
	}, AssetKey("org-1", "asset-1"))
	assert.Equal(t, map[string]string{
		"PK": "ORG#org-1#FOLDER#folder-1",
		"SK": "METADATA",
	}, FolderKey("org-1", "folder-1"))
}

func TestAssetSetFolder(t *testing.T) {
	now := time.Date(2026, time.April, 5, 6, 7, 8, 0, time.UTC)
	later := now.Add(time.Hour)
	asset := NewAsset("org-1", "folder-1", "asset-1", "clip.mov", "video/quicktime", MediaVideo, 10, now, now.Add(time.Hour))

	asset.SetFolder("folder-2", later)

	assert.Equal(t, "folder-2", asset.FolderID)
	assert.Equal(t, "ORG#org-1#PARENT#folder-2", asset.GSI1PK)
	assert.Equal(t, later.UTC(), asset.UpdatedAt)
}

func TestMediaForContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		want        MediaType
		wantOK      bool
	}{
		{name: "jpeg", contentType: "image/jpeg", want: MediaImage, wantOK: true},
		{name: "uppercase", contentType: "IMAGE/PNG", want: MediaImage, wantOK: true},
		{name: "parameters", contentType: "image/webp; charset=binary", want: MediaImage, wantOK: true},
		{name: "whitespace", contentType: "  image/avif  ", want: MediaImage, wantOK: true},
		{name: "mp4", contentType: "video/mp4", want: MediaVideo, wantOK: true},
		{name: "quicktime", contentType: "video/quicktime; codecs=h264", want: MediaVideo, wantOK: true},
		{name: "matroska", contentType: "video/x-matroska", want: MediaVideo, wantOK: true},
		{name: "unknown", contentType: "application/pdf", want: "", wantOK: false},
		{name: "empty", contentType: "", want: "", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := MediaForContentType(tt.contentType)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCanonicalExtension(t *testing.T) {
	tests := []struct {
		contentType string
		want        string
	}{
		{contentType: "image/jpeg", want: ".jpg"},
		{contentType: "image/jpeg; charset=utf-8", want: ".jpg"},
		{contentType: " IMAGE/PNG ", want: ".png"},
		{contentType: "image/heic", want: ".heic"},
		{contentType: "video/mp4", want: ".mp4"},
		{contentType: "video/x-msvideo", want: ".avi"},
		{contentType: "application/octet-stream", want: ""},
		{contentType: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			assert.Equal(t, tt.want, CanonicalExtension(tt.contentType))
		})
	}
}

func TestCanonicalFilename(t *testing.T) {
	tests := []struct {
		name        string
		filename    string
		contentType string
		want        string
	}{
		{name: "replaces extension", filename: "photo.jpeg", contentType: "image/jpeg", want: "photo.jpg"},
		{name: "adds extension", filename: "photo", contentType: "image/png", want: "photo.png"},
		{name: "keeps single base", filename: "archive.tar.gz", contentType: "video/mp4", want: "archive.tar.mp4"},
		{name: "lowercases canonical extension", filename: "scan.TIFF", contentType: "image/tiff", want: "scan.tiff"},
		{name: "unknown type leaves name", filename: "notes.txt", contentType: "text/plain", want: "notes.txt"},
		{name: "dotfile becomes source", filename: ".hidden", contentType: "image/gif", want: "source.gif"},
		{name: "empty filename becomes source", filename: "", contentType: "image/webp", want: "source.webp"},
		{name: "trailing dot", filename: "name.", contentType: "image/avif", want: "name.avif"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, CanonicalFilename(tt.filename, tt.contentType))
		})
	}
}

func TestValidateFilename(t *testing.T) {
	valid := []string{"photo.jpg", "a", ".hidden", "name with spaces.png", strings.Repeat("a", 255)}
	for _, name := range valid {
		assert.NoError(t, ValidateFilename(name), "filename %q", name)
	}

	invalid := []string{"", ".", "..", "a/b", `a\b`, "a\x00b", "a\nb", strings.Repeat("a", 256)}
	for _, name := range invalid {
		assert.Error(t, ValidateFilename(name), "filename %q", name)
	}
}

func TestAllowedExtensions(t *testing.T) {
	allowed := AllowedExtensions()

	assert.Equal(t, ".jpg", allowed["image/jpeg"])
	assert.Equal(t, ".png", allowed["image/png"])
	assert.Equal(t, ".mp4", allowed["video/mp4"])
	assert.Equal(t, ".mov", allowed["video/quicktime"])
	assert.Len(t, allowed, 14)

	delete(allowed, "image/jpeg")
	assert.Len(t, allowed, 13)

	fresh := AllowedExtensions()
	assert.Len(t, fresh, 14)
	assert.Equal(t, ".jpg", fresh["image/jpeg"], "mutating the copy must not affect the source maps")
}

func TestMediaTypeOutputKeys(t *testing.T) {
	preview, thumbnail, poster := MediaImage.OutputKeys("org-1", "asset-1")
	assert.Empty(t, preview)
	assert.Equal(t, "thumbnails/org-1/asset-1/thumb_wm.webp", thumbnail)
	assert.Empty(t, poster)

	preview, thumbnail, poster = MediaVideo.OutputKeys("org-1", "asset-1")
	assert.Equal(t, "previews/org-1/asset-1/720p.mp4", preview)
	assert.Empty(t, thumbnail)
	assert.Equal(t, "thumbnails/org-1/asset-1/poster.webp", poster)

	preview, thumbnail, poster = MediaType("AUDIO").OutputKeys("org-1", "asset-1")
	assert.Empty(t, preview)
	assert.Empty(t, thumbnail)
	assert.Empty(t, poster)
}
