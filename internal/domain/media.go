package domain

import (
	"fmt"
	"path"
	"strings"
)

var imageContentTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
	"image/tiff": ".tiff",
	"image/heic": ".heic",
	"image/heif": ".heif",
	"image/avif": ".avif",
}

var videoContentTypes = map[string]string{
	"video/mp4":        ".mp4",
	"video/quicktime":  ".mov",
	"video/webm":       ".webm",
	"video/x-matroska": ".mkv",
	"video/x-msvideo":  ".avi",
	"video/mxf":        ".mxf",
}

func MediaForContentType(contentType string) (MediaType, bool) {
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if _, ok := imageContentTypes[contentType]; ok {
		return MediaImage, true
	}
	if _, ok := videoContentTypes[contentType]; ok {
		return MediaVideo, true
	}
	return "", false
}

func ValidateFilename(filename string) error {
	if filename == "" {
		return fmt.Errorf("filename is required")
	}
	if len(filename) > 255 {
		return fmt.Errorf("filename must be at most 255 bytes")
	}
	if filename == "." || filename == ".." {
		return fmt.Errorf("filename is invalid")
	}
	if strings.ContainsAny(filename, "/\\\x00\r\n") {
		return fmt.Errorf("filename must not contain path separators or control characters")
	}
	if path.Base(filename) != filename {
		return fmt.Errorf("filename is invalid")
	}
	return nil
}

func (m MediaType) OutputKeys(orgID, assetID string) (preview, thumbnail, poster string) {
	switch m {
	case MediaImage:
		return "", path.Join("thumbnails", orgID, assetID, "thumb_wm.webp"), ""
	case MediaVideo:
		return path.Join("previews", orgID, assetID, "720p.mp4"), "", path.Join("thumbnails", orgID, assetID, "poster.webp")
	default:
		return "", "", ""
	}
}

// OutputKeysForAttempt scopes derivative keys to a processing attempt. A
// worker that loses its lease can no longer overwrite the winning attempt's
// objects. The metadata row points at the winning attempt's keys.
func (m MediaType) OutputKeysForAttempt(orgID, assetID, attemptID string) (preview, thumbnail, poster string) {
	switch m {
	case MediaImage:
		return "", path.Join("thumbnails", orgID, assetID, attemptID, "thumb_wm.webp"), ""
	case MediaVideo:
		return path.Join("previews", orgID, assetID, attemptID, "720p.mp4"), "", path.Join("thumbnails", orgID, assetID, attemptID, "poster.webp")
	default:
		return "", "", ""
	}
}

func CanonicalExtension(contentType string) string {
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if extension, ok := imageContentTypes[contentType]; ok {
		return extension
	}
	return videoContentTypes[contentType]
}

func CanonicalFilename(filename, contentType string) string {
	extension := CanonicalExtension(contentType)
	if extension == "" {
		return filename
	}
	currentExtension := path.Ext(filename)
	base := strings.TrimSuffix(filename, currentExtension)
	if base == "" {
		base = "source"
	}
	return base + extension
}

func AllowedExtensions() map[string]string {
	result := make(map[string]string, len(imageContentTypes)+len(videoContentTypes))
	for contentType, extension := range imageContentTypes {
		result[contentType] = extension
	}
	for contentType, extension := range videoContentTypes {
		result[contentType] = extension
	}
	return result
}
