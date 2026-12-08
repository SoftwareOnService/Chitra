package httpapi

import (
	"errors"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/repository"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

func TestValidULID(t *testing.T) {
	assert.True(t, validULID("01ARZ3NDEKTSV4RRFFQ69G5FAV"))
	assert.False(t, validULID("not-a-ulid"))
	assert.False(t, validULID(""))
}

func TestValidateFolderName(t *testing.T) {
	assert.NoError(t, validateFolderName("Campaign"))
	assert.Error(t, validateFolderName(""))
	assert.Error(t, validateFolderName("line\nbreak"))
	assert.Error(t, validateFolderName(string(make([]byte, 256))))
}

func TestMapError(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
	}{
		{name: "nil", err: nil, status: 0},
		{name: "sync pending", err: errAuthorizationSyncPending, status: http.StatusConflict},
		{name: "denied", err: authz.ErrDenied, status: http.StatusForbidden},
		{name: "invalid relation", err: authz.ErrInvalidRelation, status: http.StatusBadRequest},
		{name: "not found", err: repository.ErrNotFound, status: http.StatusNotFound},
		{name: "object not found", err: storage.ErrObjectNotFound, status: http.StatusNotFound},
		{name: "conflict", err: repository.ErrConflict, status: http.StatusConflict},
		{name: "lease lost", err: repository.ErrLeaseLost, status: http.StatusConflict},
		{name: "object mismatch", err: storage.ErrObjectMismatch, status: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapped := mapError(tt.err)
			if tt.err == nil {
				assert.NoError(t, mapped)
				return
			}
			require.Error(t, mapped)
			assert.Equal(t, tt.status, echo.StatusCode(mapped))
		})
	}

	original := errors.New("original")
	assert.Equal(t, original, mapError(original))
}
