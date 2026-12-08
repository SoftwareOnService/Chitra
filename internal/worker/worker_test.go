package worker

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/SoftwareOnService/Chitra/internal/media"
	"github.com/SoftwareOnService/Chitra/internal/storage"
)

func TestIsPermanent(t *testing.T) {
	assert.True(t, isPermanent(media.ErrInvalidMedia))
	assert.True(t, isPermanent(storage.ErrObjectMismatch))
	assert.False(t, isPermanent(errors.New("temporary")))
}
