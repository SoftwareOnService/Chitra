package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/oklog/ulid/v2"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

const singleUploadThreshold = int64(100 * 1024 * 1024)

type createFolderRequest struct {
	ParentFolderID string `json:"parent_folder_id"`
	Name           string `json:"name"`
}

type initUploadRequest struct {
	FolderID    string `json:"folder_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type completeUploadRequest struct {
	Parts []storage.CompletedPart `json:"parts"`
}

type moveAssetRequest struct {
	TargetFolderID string `json:"target_folder_id"`
}

type permissionRequest struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	Relation     string `json:"relation"`
	SubjectType  string `json:"subject_type"`
	SubjectID    string `json:"subject_id"`
	Action       string `json:"action"`
}

func (a *API) createFolder(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	var request createFolderRequest
	if err := echo.BindBody(c, &request); err != nil {
		return err
	}
	request.Name = strings.TrimSpace(request.Name)
	if err := validateFolderName(request.Name); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if !validULID(request.ParentFolderID) {
		return echo.NewHTTPError(http.StatusBadRequest, "parent_folder_id must be a valid ULID")
	}
	if _, err := a.authorizeFolder(c.Request().Context(), principal, request.ParentFolderID, "edit"); err != nil {
		return mapError(err)
	}

	now := a.now().UTC()
	folder := domain.NewFolder(principal.OrgID, ulid.Make().String(), request.ParentFolderID, request.Name, now)
	if err := a.store.CreateFolder(c.Request().Context(), folder); err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusCreated, folder)
}

func (a *API) getFolder(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	folderID := c.Param("id")
	if !validULID(folderID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid folder id")
	}
	folder, err := a.authorizeFolder(c.Request().Context(), principal, folderID, "view")
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, folder)
}

func (a *API) listFolderContents(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	folderID := c.Param("id")
	if !validULID(folderID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid folder id")
	}
	if _, err := a.authorizeFolder(c.Request().Context(), principal, folderID, "view"); err != nil {
		return mapError(err)
	}

	limit := int32(100)
	if rawLimit := c.Request().URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.ParseInt(rawLimit, 10, 32)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "limit should be a integer.")
		}
		if parsed < 1 || parsed > 100 {
			return echo.NewHTTPError(http.StatusBadRequest, "limit should be between 1 and 100.")
		}
		limit = int32(parsed)
	}
	contents, err := a.store.ListFolderContents(
		c.Request().Context(),
		principal.OrgID,
		folderID,
		c.Request().URL.Query().Get("cursor"),
		limit,
	)
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, contents)
}

func (a *API) initUpload(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	var request initUploadRequest
	if err := echo.BindBody(c, &request); err != nil {
		return err
	}
	if !validULID(request.FolderID) {
		return echo.NewHTTPError(http.StatusBadRequest, "folder_id must be a valid ULID")
	}
	if err := domain.ValidateFilename(request.Filename); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if request.SizeBytes <= 0 || request.SizeBytes > a.cfg.MaxUploadBytes {
		return echo.NewHTTPError(http.StatusBadRequest, "size_bytes is outside the allowed range")
	}
	mediaType, ok := domain.MediaForContentType(request.ContentType)
	if !ok {
		return echo.NewHTTPError(http.StatusBadRequest, "unsupported content_type")
	}
	if _, err := a.authorizeFolder(c.Request().Context(), principal, request.FolderID, "edit"); err != nil {
		return mapError(err)
	}

	now := a.now().UTC()
	normalizedContentType := strings.ToLower(strings.TrimSpace(strings.Split(request.ContentType, ";")[0]))
	asset := domain.NewAsset(
		principal.OrgID,
		request.FolderID,
		ulid.Make().String(),
		request.Filename,
		normalizedContentType,
		mediaType,
		request.SizeBytes,
		now,
		now.Add(24*time.Hour),
	)

	response := map[string]any{
		"asset_id":   asset.AssetID,
		"media_type": asset.MediaType,
		"expires_at": now.Add(a.cfg.UploadURLTTL),
	}

	if request.SizeBytes < singleUploadThreshold {
		target, err := a.objects.PresignPut(c.Request().Context(), asset.OriginalKey, asset.ContentType, asset.SizeBytes)
		if err != nil {
			return err
		}
		asset.UploadID = ""
		if err := a.store.CreateAsset(c.Request().Context(), asset); err != nil {
			return mapError(err)
		}
		response["mode"] = "single"
		response["upload"] = target
	} else {
		uploadID, err := a.objects.CreateMultipart(c.Request().Context(), asset.OriginalKey, asset.ContentType)
		if err != nil {
			return err
		}
		asset.UploadID = uploadID
		partSize := storage.PartSize(asset.SizeBytes)
		parts, err := a.objects.PresignParts(c.Request().Context(), asset.OriginalKey, uploadID, asset.SizeBytes, partSize)
		if err != nil {
			_ = a.objects.AbortMultipart(c.Request().Context(), asset.OriginalKey, uploadID)
			return err
		}
		if err := a.store.CreateAsset(c.Request().Context(), asset); err != nil {
			_ = a.objects.AbortMultipart(c.Request().Context(), asset.OriginalKey, uploadID)
			return mapError(err)
		}
		response["mode"] = "multipart"
		response["upload_id"] = uploadID
		response["part_size_bytes"] = partSize
		response["parts"] = parts
	}

	return c.JSON(http.StatusCreated, response)
}

func (a *API) completeUpload(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	assetID := c.Param("id")
	if !validULID(assetID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid asset id")
	}
	asset, err := a.store.GetAsset(c.Request().Context(), principal.OrgID, assetID)
	if err != nil {
		return mapError(err)
	}
	if _, err := a.authorizeFolder(c.Request().Context(), principal, asset.FolderID, "edit"); err != nil {
		return mapError(err)
	}

	if asset.UploadCompletedAt != nil {
		return c.JSON(http.StatusOK, map[string]any{"asset_id": asset.AssetID, "status": asset.Status, "upload_completed": true})
	}

	if asset.UploadID != "" {
		_, headErr := a.objects.Head(c.Request().Context(), asset.OriginalKey)
		objectExists := headErr == nil
		if headErr != nil && !errors.Is(headErr, storage.ErrObjectNotFound) {
			return headErr
		}
		if !objectExists {
			var request completeUploadRequest
			if err := echo.BindBody(c, &request); err != nil {
				return err
			}
			if err := a.objects.CompleteMultipart(c.Request().Context(), asset.OriginalKey, asset.UploadID, request.Parts); err != nil {
				// A retry after a successful S3 completion but failed metadata
				// update can observe NoSuchUpload. If the object now exists, the
				// completion already happened and verification can continue.
				if _, verifyErr := a.objects.Head(c.Request().Context(), asset.OriginalKey); verifyErr != nil {
					return err
				}
			}
		}
	}

	if _, err := a.objects.VerifyObject(c.Request().Context(), asset.OriginalKey, asset.ContentType, asset.SizeBytes); err != nil {
		if errors.Is(err, storage.ErrObjectMismatch) {
			_ = a.objects.Delete(c.Request().Context(), asset.OriginalKey)
		}
		return mapError(err)
	}
	if err := a.store.MarkUploadCompleted(c.Request().Context(), principal.OrgID, asset.AssetID, a.now().UTC()); err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"asset_id":         asset.AssetID,
		"upload_completed": true,
		"message":          "upload verified; processing will begin asynchronously",
	})
}

func (a *API) getAsset(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	assetID := c.Param("id")
	if !validULID(assetID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid asset id")
	}
	asset, err := a.authorizeAsset(c.Request().Context(), principal, assetID, "view_preview")
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, asset)
}

func (a *API) getAssetURL(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	assetID := c.Param("id")
	if !validULID(assetID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid asset id")
	}
	variant := c.Request().URL.Query().Get("variant")
	if variant == "" {
		variant = "preview"
	}

	permission := "view_preview"
	if variant == "original" {
		permission = "download_original"
	} else if variant != "preview" {
		return echo.NewHTTPError(http.StatusBadRequest, "variant must be preview or original")
	}

	asset, err := a.authorizeAsset(c.Request().Context(), principal, assetID, permission)
	if err != nil {
		return mapError(err)
	}

	var key, contentType, disposition string
	switch variant {
	case "preview":
		if asset.Status != domain.AssetReady {
			return echo.NewHTTPError(http.StatusConflict, "preview is not ready")
		}
		if asset.MediaType == domain.MediaImage {
			key = asset.ThumbnailKey
			contentType = "image/webp"
		} else {
			key = asset.PreviewKey
			contentType = "video/mp4"
		}
		disposition = "inline"
	case "original":
		if asset.Status != domain.AssetReady {
			return echo.NewHTTPError(http.StatusConflict, "original is not available until processing completes")
		}
		if _, err := a.objects.Head(c.Request().Context(), asset.OriginalKey); err != nil {
			if errors.Is(err, storage.ErrObjectNotFound) {
				return echo.NewHTTPError(http.StatusConflict, "upload is not complete")
			}
			return err
		}
		key = asset.OriginalKey
		contentType = asset.ContentType
		disposition = "attachment"
	}
	if key == "" {
		return echo.NewHTTPError(http.StatusNotFound, "requested asset variant is unavailable")
	}

	url, expiresAt, err := a.objects.PresignGet(c.Request().Context(), key, asset.Filename, contentType, disposition)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"asset_id":   asset.AssetID,
		"variant":    variant,
		"url":        url,
		"expires_at": expiresAt,
	})
}

func (a *API) moveAsset(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	assetID := c.Param("id")
	if !validULID(assetID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid asset id")
	}
	var request moveAssetRequest
	if err := echo.BindBody(c, &request); err != nil {
		return err
	}
	if !validULID(request.TargetFolderID) {
		return echo.NewHTTPError(http.StatusBadRequest, "target_folder_id must be a valid ULID")
	}

	asset, err := a.store.GetAsset(c.Request().Context(), principal.OrgID, assetID)
	if err != nil {
		return mapError(err)
	}
	if _, err := a.authorizeFolder(c.Request().Context(), principal, asset.FolderID, "edit"); err != nil {
		return mapError(err)
	}
	if _, err := a.authorizeFolder(c.Request().Context(), principal, request.TargetFolderID, "edit"); err != nil {
		return mapError(err)
	}
	if err := a.store.MoveAsset(c.Request().Context(), principal.OrgID, assetID, asset.FolderID, request.TargetFolderID, a.now().UTC()); err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusAccepted, map[string]any{
		"asset_id":         assetID,
		"source_folder_id": asset.FolderID,
		"target_folder_id": request.TargetFolderID,
		"status":           "authorization_sync_pending",
	})
}

func (a *API) changePermission(c *echo.Context) error {
	principal, err := CurrentPrincipal(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthenticated")
	}
	var request permissionRequest
	if err := echo.BindBody(c, &request); err != nil {
		return err
	}
	if request.Action != "grant" && request.Action != "revoke" {
		return echo.NewHTTPError(http.StatusBadRequest, "action must be grant or revoke")
	}
	if !validULID(request.ResourceID) {
		return echo.NewHTTPError(http.StatusBadRequest, "resource_id must be a valid ULID")
	}

	switch request.ResourceType {
	case "folder":
		if _, err := a.authorizeFolder(c.Request().Context(), principal, request.ResourceID, "edit"); err != nil {
			return mapError(err)
		}
	case "asset":
		if _, err := a.authorizeAsset(c.Request().Context(), principal, request.ResourceID, "edit"); err != nil {
			return mapError(err)
		}
	case "team":
		if err := a.authz.Check(c.Request().Context(), authz.CheckRequest{
			OrgID:        principal.OrgID,
			UserID:       principal.UserID,
			ResourceType: "team",
			ResourceID:   request.ResourceID,
			Permission:   "manage",
		}); err != nil {
			return mapError(err)
		}
	default:
		return echo.NewHTTPError(http.StatusBadRequest, "resource_type must be folder, asset, or team")
	}

	token, err := a.authz.WriteRelationship(c.Request().Context(), authz.RelationshipChange{
		OrgID:        principal.OrgID,
		ResourceType: request.ResourceType,
		ResourceID:   request.ResourceID,
		Relation:     request.Relation,
		SubjectType:  request.SubjectType,
		SubjectID:    request.SubjectID,
		Grant:        request.Action == "grant",
	})
	if err != nil {
		return mapError(err)
	}

	switch request.ResourceType {
	case "folder":
		err = a.store.SetFolderZedToken(c.Request().Context(), principal.OrgID, request.ResourceID, token)
	case "asset":
		err = a.store.SetAssetZedToken(c.Request().Context(), principal.OrgID, request.ResourceID, token)
	}
	if err != nil {
		return mapError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"resource_type": request.ResourceType,
		"resource_id":   request.ResourceID,
		"zed_token":     token,
	})
}

func validULID(value string) bool {
	_, err := ulid.Parse(value)
	return err == nil
}

func validateFolderName(name string) error {
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if len(name) > 255 {
		return fmt.Errorf("name must be at most 255 bytes")
	}
	if strings.ContainsAny(name, "\x00\r\n") {
		return fmt.Errorf("name must not contain control characters")
	}
	return nil
}
