package integration

import (
	"context"
	"testing"
	"time"
	"webCrawler/internal/activities"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimiter_SingleDomain(t *testing.T) {
	rl := activities.NewRateLimiter()
	ctx := context.Background()

	url := "https://example.com/page1"

	start := time.Now()

	// First request should pass immediately
	err := rl.Wait(ctx, url)
	require.NoError(t, err)
	firstDuration := time.Since(start)
	assert.Less(t, firstDuration, 100*time.Millisecond, "first request should be immediate")

	// Second request should wait ~1 second
	err = rl.Wait(ctx, url)
	require.NoError(t, err)
	secondDuration := time.Since(start)
	assert.GreaterOrEqual(t, secondDuration, 900*time.Millisecond, "second request should wait ~1 second")
	assert.Less(t, secondDuration, 1200*time.Millisecond, "second request should not wait too long")
}

func TestRateLimiter_MultipleDomains(t *testing.T) {
	rl := activities.NewRateLimiter()
	ctx := context.Background()

	url1 := "https://example.com/page"
	url2 := "https://golang.org/doc"

	start := time.Now()

	// First request to example.com
	err := rl.Wait(ctx, url1)
	require.NoError(t, err)

	// Request to different domain should pass immediately
	err = rl.Wait(ctx, url2)
	require.NoError(t, err)
	duration := time.Since(start)
	assert.Less(t, duration, 200*time.Millisecond, "different domains should not block each other")

	// Verify we have 2 domain limiters
	assert.Equal(t, 2, rl.GetDomainLimiterCount())
}

func TestRateLimiter_InvalidURL(t *testing.T) {
	rl := activities.NewRateLimiter()
	ctx := context.Background()

	tests := []struct {
		name string
		url  string
	}{
		{"malformed url", "ht!tp://invalid"},
		{"missing host", "file:///local/path"},
		{"empty string", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := rl.Wait(ctx, tt.url)
			assert.Error(t, err, "should reject invalid URLs")
		})
	}
}

func TestRateLimiter_ContextCancellation(t *testing.T) {
	rl := activities.NewRateLimiter()
	url := "https://example.com/page"

	// First request exhausts the token
	err := rl.Wait(context.Background(), url)
	require.NoError(t, err)

	// Second request with cancelled context should fail
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	err = rl.Wait(ctx, url)
	assert.Error(t, err, "should fail on cancelled context")
	assert.Contains(t, err.Error(), "context canceled")
}

func TestRateLimiter_CustomConfig(t *testing.T) {
	// 10 requests/second with burst of 2
	rl := activities.NewRateLimiterWithConfig(10, 2)
	ctx := context.Background()
	url := "https://example.com/page"

	start := time.Now()

	// First 2 requests should pass immediately (burst)
	for i := 0; i < 2; i++ {
		err := rl.Wait(ctx, url)
		require.NoError(t, err)
	}
	burstDuration := time.Since(start)
	assert.Less(t, burstDuration, 100*time.Millisecond, "burst should be immediate")

	// Third request should wait ~100ms (1/10 second)
	err := rl.Wait(ctx, url)
	require.NoError(t, err)
	totalDuration := time.Since(start)
	assert.GreaterOrEqual(t, totalDuration, 80*time.Millisecond, "third request should wait")
	assert.Less(t, totalDuration, 200*time.Millisecond, "wait should not be too long")
}
