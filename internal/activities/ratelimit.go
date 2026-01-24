package activities

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimiter implements per-domain rate limiting using token bucket algorithm.
// It ensures we don't overwhelm target servers and respect web crawling etiquette.
type RateLimiter struct {
	limiters map[string]*rate.Limiter
	mu       sync.Mutex
	// Default: 1 request per second per domain
	requestsPerSecond rate.Limit
	burstSize         int
}

// NewRateLimiter creates a new RateLimiter with default settings.
// Default: 1 request/second per domain with burst size of 1.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		limiters:          make(map[string]*rate.Limiter),
		requestsPerSecond: rate.Every(1 * time.Second), // 1 req/sec
		burstSize:         1,
	}
}

// NewRateLimiterWithConfig creates a RateLimiter with custom rate settings.
func NewRateLimiterWithConfig(requestsPerSecond float64, burstSize int) *RateLimiter {
	return &RateLimiter{
		limiters:          make(map[string]*rate.Limiter),
		requestsPerSecond: rate.Limit(requestsPerSecond),
		burstSize:         burstSize,
	}
}

// Wait blocks until the rate limiter allows a request to the given URL's domain.
// It extracts the domain from the URL and applies per-domain rate limiting.
//
// Returns error if:
// - URL is invalid/malformed
// - Context is cancelled while waiting
func (rl *RateLimiter) Wait(ctx context.Context, targetURL string) error {
	u, err := url.Parse(targetURL)
	if err != nil {
		return fmt.Errorf("invalid URL for rate limiting: %w", err)
	}

	domain := u.Host
	if domain == "" {
		return fmt.Errorf("URL has no host: %s", targetURL)
	}

	// Get or create limiter for this domain
	rl.mu.Lock()
	limiter, exists := rl.limiters[domain]
	if !exists {
		limiter = rate.NewLimiter(rl.requestsPerSecond, rl.burstSize)
		rl.limiters[domain] = limiter
	}
	rl.mu.Unlock()

	// Block until we can proceed
	return limiter.Wait(ctx)
}

// GetDomainLimiterCount returns the number of domains currently tracked.
// Useful for debugging and metrics.
func (rl *RateLimiter) GetDomainLimiterCount() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.limiters)
}
