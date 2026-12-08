package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOutputKeysForAttempt(t *testing.T) {
	preview, thumbnail, poster := MediaVideo.OutputKeysForAttempt("org-1", "asset-1", "worker-1")
	assert.Equal(t, "previews/org-1/asset-1/worker-1/720p.mp4", preview)
	assert.Empty(t, thumbnail)
	assert.Equal(t, "thumbnails/org-1/asset-1/worker-1/poster.webp", poster)

	preview, thumbnail, poster = MediaImage.OutputKeysForAttempt("org-1", "asset-1", "worker-2")
	assert.Empty(t, preview)
	assert.Equal(t, "thumbnails/org-1/asset-1/worker-2/thumb_wm.webp", thumbnail)
	assert.Empty(t, poster)
}
