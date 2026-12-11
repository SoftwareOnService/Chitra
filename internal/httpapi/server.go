package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/SoftwareOnService/Chitra/internal/authn"
	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

type ObjectStore interface {
	PresignPut(ctx context.Context, key, contentType string, size int64) (storage.UploadTarget, error)
	CreateMultipart(ctx context.Context, key, contentType string) (string, error)
	PresignParts(ctx context.Context, key, uploadID string, size, partSize int64) ([]storage.PartTarget, error)
	CompleteMultipart(ctx context.Context, key, uploadID string, parts []storage.CompletedPart) error
	AbortMultipart(ctx context.Context, key, uploadID string) error
	Head(ctx context.Context, key string) (storage.ObjectInfo, error)
	VerifyObject(ctx context.Context, key, contentType string, size int64) (storage.ObjectInfo, error)
	PresignGet(ctx context.Context, key, filename, contentType, disposition string) (string, time.Time, error)
	Delete(ctx context.Context, key string) error
}

type API struct {
	cfg      config.Config
	store    repository.Store
	authz    authz.Authorizer
	objects  ObjectStore
	verifier authn.TokenVerifier
	log      *slog.Logger
	now      func() time.Time
}

func New(
	cfg config.Config,
	store repository.Store,
	authorizer authz.Authorizer,
	objects ObjectStore,
	verifier authn.TokenVerifier,
	logger *slog.Logger,
) *API {
	return &API{
		cfg:      cfg,
		store:    store,
		authz:    authorizer,
		objects:  objects,
		verifier: verifier,
		log:      logger,
		now:      time.Now,
	}
}

func (a *API) Register(e *echo.Echo) {
	e.GET("/healthz", a.health)
	e.GET("/readyz", a.ready)

	v1 := e.Group("/api/v1", Authentication(a.cfg, a.verifier))
	v1.POST("/folders", a.createFolder)
	v1.GET("/folders/:id", a.getFolder)
	v1.GET("/folders/:id/contents", a.listFolderContents)
	v1.POST("/assets/init-upload", a.initUpload)
	v1.POST("/assets/:id/complete-upload", a.completeUpload)
	v1.GET("/assets/:id", a.getAsset)
	v1.GET("/assets/:id/url", a.getAssetURL)
	v1.PATCH("/assets/:id/move", a.moveAsset)
	v1.POST("/permissions", a.changePermission)
}

func (a *API) health(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) ready(c *echo.Context) error {
	// Process-level readiness is intentionally lightweight. Deep dependency
	// checks are exposed separately so orchestrators do not restart the API on
	// transient downstream latency.
	return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
}

func (a *API) authorizeFolder(ctx context.Context, principal Principal, folderID, permission string) (*folderAuthorization, error) {
	folder, err := a.store.GetFolder(ctx, principal.OrgID, folderID)
	if err != nil {
		return nil, err
	}
	if err := a.ensureFolderChainSynced(ctx, principal.OrgID, folder); err != nil {
		return nil, err
	}
	if err := a.authz.Check(ctx, authz.CheckRequest{
		OrgID:        principal.OrgID,
		UserID:       principal.UserID,
		ResourceType: "folder",
		ResourceID:   folderID,
		Permission:   permission,
		ZedToken:     folder.ZedToken,
	}); err != nil {
		return nil, err
	}
	return &folder, nil
}

func (a *API) authorizeAsset(ctx context.Context, principal Principal, assetID, permission string) (*assetAuthorization, error) {
	asset, err := a.store.GetAsset(ctx, principal.OrgID, assetID)
	if err != nil {
		return nil, err
	}
	if err := a.ensureAssetSynced(asset); err != nil {
		return nil, err
	}
	folder, err := a.store.GetFolder(ctx, principal.OrgID, asset.FolderID)
	if err != nil {
		return nil, err
	}
	if err := a.ensureFolderChainSynced(ctx, principal.OrgID, folder); err != nil {
		return nil, err
	}
	if err := a.authz.Check(ctx, authz.CheckRequest{
		OrgID:        principal.OrgID,
		UserID:       principal.UserID,
		ResourceType: "asset",
		ResourceID:   assetID,
		Permission:   permission,
		ZedToken:     asset.ZedToken,
	}); err != nil {
		return nil, err
	}
	return &asset, nil
}

func (a *API) ensureAssetSynced(asset domain.Asset) error {
	if asset.AuthzVersion != asset.SyncedAuthzVersion {
		return errAuthorizationSyncPending
	}
	return nil
}

func (a *API) ensureFolderChainSynced(ctx context.Context, orgID string, folder domain.Folder) error {
	current := folder
	for depth := 0; depth < 64; depth++ {
		if current.AuthzVersion != current.SyncedAuthzVersion {
			return errAuthorizationSyncPending
		}
		if current.ParentID == "" {
			return nil
		}
		parent, err := a.store.GetFolder(ctx, orgID, current.ParentID)
		if err != nil {
			return err
		}
		current = parent
	}
	return errAuthorizationSyncPending
}

type folderAuthorization = domain.Folder

type assetAuthorization = domain.Asset
