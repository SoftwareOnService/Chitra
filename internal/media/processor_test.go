package media

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCompatibleContentType(t *testing.T) {
	assert.True(t, compatibleContentType("image/jpeg", "image/jpeg"))
	assert.True(t, compatibleContentType("image/heic", "image/heif"))
	assert.True(t, compatibleContentType("video/x-matroska", "video/webm"))
	assert.True(t, compatibleContentType("video/mxf", "application/mxf"))
	assert.False(t, compatibleContentType("image/jpeg", "image/png"))
	assert.False(t, compatibleContentType("video/mp4", "audio/mp4"))
}

func TestLimitedBuffer(t *testing.T) {
	buffer := &limitedBuffer{limit: 5}
	written, err := buffer.Write([]byte("abcdefgh"))
	assert.NoError(t, err)
	assert.Equal(t, 8, written)
	assert.Equal(t, "abcde", buffer.String())

	written, err = buffer.Write([]byte(strings.Repeat("x", 10)))
	assert.NoError(t, err)
	assert.Equal(t, 10, written)
	assert.Equal(t, "abcde", buffer.String())
}
