package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFormatLeaseTimeSortsChronologically(t *testing.T) {
	base := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	halfSecond := base.Add(500 * time.Millisecond)
	nextSecond := base.Add(time.Second)

	assert.Less(t, formatLeaseTime(base), formatLeaseTime(halfSecond))
	assert.Less(t, formatLeaseTime(halfSecond), formatLeaseTime(nextSecond))
	assert.Equal(t, "2026-12-08T12:00:00.000000000Z", formatLeaseTime(base))
}
