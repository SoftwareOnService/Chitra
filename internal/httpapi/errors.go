package httpapi

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

var errAuthorizationSyncPending = errors.New("authorization sync pending")

func mapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errAuthorizationSyncPending):
		return echo.NewHTTPError(http.StatusConflict, "authorization is synchronizing; retry shortly")
	case errors.Is(err, authz.ErrDenied):
		return echo.NewHTTPError(http.StatusForbidden, "permission denied")
	case errors.Is(err, authz.ErrInvalidRelation):
		return echo.NewHTTPError(http.StatusBadRequest, "invalid permission relationship")
	case errors.Is(err, repository.ErrNotFound), errors.Is(err, storage.ErrObjectNotFound):
		return echo.NewHTTPError(http.StatusNotFound, "resource not found")
	case errors.Is(err, repository.ErrAlreadyExists), errors.Is(err, repository.ErrConflict), errors.Is(err, repository.ErrLeaseLost):
		return echo.NewHTTPError(http.StatusConflict, "resource state conflict")
	case errors.Is(err, storage.ErrObjectMismatch):
		return echo.NewHTTPError(http.StatusBadRequest, "uploaded object does not match the reserved size or content type")
	default:
		return err
	}
}
