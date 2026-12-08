package storage

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testMiB = int64(1024 * 1024)
	testTiB = int64(1024 * 1024 * 1024 * 1024)
)

func TestPartSize(t *testing.T) {
	minPart := 8 * testMiB

	tests := []struct {
		name string
		size int64
		want int64
	}{
		{name: "zero", size: 0, want: minPart},
		{name: "one byte", size: 1, want: minPart},
		{name: "just below minimum part", size: minPart - 1, want: minPart},
		{name: "exactly minimum part", size: minPart, want: minPart},
		{name: "just above minimum part", size: minPart + 1, want: minPart},
		{name: "exactly ten thousand minimum parts", size: 10000 * minPart, want: minPart},
		{name: "one byte over ten thousand minimum parts", size: 10000*minPart + 1, want: 9 * testMiB},
		{name: "exactly ten thousand nine MiB parts", size: 10000 * 9 * testMiB, want: 9 * testMiB},
		{name: "one byte over ten thousand nine MiB parts", size: 10000*9*testMiB + 1, want: 10 * testMiB},
		{name: "one TiB", size: testTiB, want: 105 * testMiB},
		{name: "five TiB", size: 5 * testTiB, want: 525 * testMiB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, PartSize(tt.size))
		})
	}
}

func TestPartSizeInvariants(t *testing.T) {
	sizes := []int64{
		1,
		8 * testMiB,
		10000*8*testMiB + 1,
		testTiB,
		5 * testTiB,
		100 * testTiB,
	}

	for _, size := range sizes {
		partSize := PartSize(size)
		require.Positive(t, partSize, "size %d", size)
		assert.GreaterOrEqual(t, partSize, 8*testMiB, "size %d", size)
		assert.Zero(t, partSize%testMiB, "part size must be a whole MiB for size %d", size)

		partCount := (size + partSize - 1) / partSize
		assert.LessOrEqual(t, partCount, int64(10000), "size %d produced %d parts", size, partCount)
		assert.Positive(t, partCount, "size %d", size)
	}
}

func TestClientSettableHeadersFiltersTransportHeaders(t *testing.T) {
	headers := map[string][]string{
		"Host":              {"bucket.s3.amazonaws.com"},
		"Content-Length":    {"1234"},
		"content-type":      {"image/png"},
		"X-Amz-Meta-Source": {"camera"},
		"X-Amz-Date":        {"20260101T000000Z"},
	}

	filtered := clientSettableHeaders(headers)

	assert.Equal(t, map[string][]string{
		"content-type":      {"image/png"},
		"X-Amz-Meta-Source": {"camera"},
		"X-Amz-Date":        {"20260101T000000Z"},
	}, filtered)
	assert.Len(t, headers, 5, "input must not be mutated")
}

func TestClientSettableHeadersCaseInsensitive(t *testing.T) {
	headers := map[string][]string{
		"host":           {"example.com"},
		"CONTENT-LENGTH": {"42"},
		"Content-MD5":    {"abc"},
	}

	filtered := clientSettableHeaders(headers)

	assert.Equal(t, map[string][]string{"Content-MD5": {"abc"}}, filtered)
}

func TestClientSettableHeadersEmpty(t *testing.T) {
	filtered := clientSettableHeaders(nil)

	require.NotNil(t, filtered)
	assert.Empty(t, filtered)
}
