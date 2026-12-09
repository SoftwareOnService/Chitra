package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

const testAssetID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
const testFolderID = "01ARZ3NDEKTSV4RRFFQ69G5FAW"

type stubStore struct {
	repository.Store
	asset    domain.Asset
	folder   domain.Folder
	assetOrg string
}

func (s *stubStore) GetAsset(_ context.Context, orgID, _ string) (domain.Asset, error) {
	s.assetOrg = orgID
	return s.asset, nil
}

func (s *stubStore) GetFolder(_ context.Context, _, _ string) (domain.Folder, error) {
	return s.folder, nil
}

type stubAuthorizer struct {
	authz.Authorizer
	checks []authz.CheckRequest
	err    error
}

func (s *stubAuthorizer) Check(_ context.Context, request authz.CheckRequest) error {
	s.checks = append(s.checks, request)
	return s.err
}

type stubObjects struct {
	ObjectStore
	headErr     error
	presignHits int
}

func (s *stubObjects) Head(_ context.Context, _ string) (storage.ObjectInfo, error) {
	return storage.ObjectInfo{}, s.headErr
}

func (s *stubObjects) PresignGet(_ context.Context, _, _, _, _ string) (string, time.Time, error) {
	s.presignHits++
	return "https://example.com/object", time.Now().Add(time.Minute), nil
}

func newTestAPI(status domain.AssetStatus) (*API, *stubStore, *stubAuthorizer, *stubObjects) {
	store := &stubStore{
		asset: domain.Asset{
			OrgID:              "org-1",
			AssetID:            testAssetID,
			FolderID:           testFolderID,
			Filename:           "photo.jpg",
			ContentType:        "image/jpeg",
			MediaType:          domain.MediaImage,
			Status:             status,
			OriginalKey:        "originals/org-1/" + testAssetID + "/photo.jpg",
			ThumbnailKey:       "previews/org-1/" + testAssetID + "/thumb.webp",
			AuthzVersion:       1,
			SyncedAuthzVersion: 1,
		},
		folder: domain.Folder{
			OrgID:              "org-1",
			FolderID:           testFolderID,
			Name:               "Campaign",
			AuthzVersion:       1,
			SyncedAuthzVersion: 1,
		},
	}
	authorizer := &stubAuthorizer{}
	objects := &stubObjects{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := New(config.Config{Environment: "local", AuthMode: "development-header"}, store, authorizer, objects, nil, logger)
	return api, store, authorizer, objects
}

func runAssetURL(t *testing.T, api *API, variant string) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/assets/"+testAssetID+"/url?variant="+variant, nil)
	ctx := context.WithValue(req.Context(), principalContextKey{}, Principal{OrgID: "org-1", UserID: "user-1"})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: testAssetID}})

	if err := api.getAssetURL(c); err != nil {
		e.HTTPErrorHandler(c, err)
	}
	return rec
}

func TestGetAssetURLLocksOriginalUntilReady(t *testing.T) {
	for _, status := range []domain.AssetStatus{domain.AssetPending, domain.AssetProcessing, domain.AssetFailed} {
		t.Run(string(status), func(t *testing.T) {
			api, _, authorizer, objects := newTestAPI(status)

			rec := runAssetURL(t, api, "original")

			assert.Equal(t, http.StatusConflict, rec.Code)
			assert.Equal(t, 0, objects.presignHits, "no presigned URL before validation completes")
			require.Len(t, authorizer.checks, 1)
			assert.Equal(t, "download_original", authorizer.checks[0].Permission)
			assert.Equal(t, "org-1", authorizer.checks[0].OrgID)
		})
	}
}

func TestGetAssetURLAllowsOriginalWhenReady(t *testing.T) {
	api, store, _, objects := newTestAPI(domain.AssetReady)

	rec := runAssetURL(t, api, "original")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, objects.presignHits)
	assert.Equal(t, "org-1", store.assetOrg, "tenant is taken from the authenticated principal")
}

func TestGetAssetURLPreviewRequiresReady(t *testing.T) {
	api, _, _, objects := newTestAPI(domain.AssetProcessing)

	rec := runAssetURL(t, api, "preview")

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, 0, objects.presignHits)
}

func TestGetAssetURLRejectsUnknownVariant(t *testing.T) {
	api, _, _, _ := newTestAPI(domain.AssetReady)

	rec := runAssetURL(t, api, "raw")

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
