package activities

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/temoto/robotstxt"
)

// RobotsCache manages robots.txt files with TTL-based caching per domain.
// It implements RFC 9309 compliant robots.txt parsing and caching.
type RobotsCache struct {
	cache map[string]*robotsCacheEntry
	mu    sync.RWMutex
	ttl   time.Duration
}

type robotsCacheEntry struct {
	data      *robotstxt.RobotsData
	fetchedAt time.Time
}

// NewRobotsCache creates a new RobotsCache with 24-hour TTL (RFC 9309 recommendation).
func NewRobotsCache() *RobotsCache {
	return &RobotsCache{
		cache: make(map[string]*robotsCacheEntry),
		ttl:   24 * time.Hour,
	}
}

// CheckAllowed verifies if a URL can be crawled according to robots.txt.
// It follows a permissive stance: if robots.txt cannot be fetched, crawling is allowed.
//
// Returns:
//   - true: URL is allowed to be crawled
//   - false: URL is disallowed by robots.txt
//   - error: Only for URL parsing errors (not robots.txt fetch errors)
func (rc *RobotsCache) CheckAllowed(ctx context.Context, targetURL, userAgent string) (bool, error) {
	u, err := url.Parse(targetURL)
	if err != nil {
		return false, fmt.Errorf("invalid URL: %w", err)
	}

	robotsURL := fmt.Sprintf("%s://%s/robots.txt", u.Scheme, u.Host)

	// Get or fetch robots.txt
	robotsData, err := rc.getRobotsData(ctx, robotsURL)
	if err != nil {
		// Permissive stance: on fetch error, allow crawling
		// This prevents temporary network issues from blocking all crawls
		return true, nil
	}

	// Check if path is allowed for our user agent
	group := robotsData.FindGroup(userAgent)
	return group.Test(u.Path), nil
}

// getRobotsData fetches or retrieves cached robots.txt data.
// Uses double-checked locking pattern for thread-safe caching.
func (rc *RobotsCache) getRobotsData(ctx context.Context, robotsURL string) (*robotstxt.RobotsData, error) {
	// Check cache first (read lock)
	rc.mu.RLock()
	entry, exists := rc.cache[robotsURL]
	rc.mu.RUnlock()

	if exists && time.Since(entry.fetchedAt) < rc.ttl {
		return entry.data, nil
	}

	// Need to fetch - acquire write lock
	rc.mu.Lock()
	defer rc.mu.Unlock()

	// Double-check after acquiring write lock (another goroutine may have fetched)
	entry, exists = rc.cache[robotsURL]
	if exists && time.Since(entry.fetchedAt) < rc.ttl {
		return entry.data, nil
	}

	// Fetch from server
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, "GET", robotsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch robots.txt: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 || resp.StatusCode == 410 {
		// No robots.txt = allow all (create empty robots.txt)
		emptyRobots, err := robotstxt.FromString("")
		if err != nil {
			// This should never happen for an empty string, but handle it anyway
			return nil, fmt.Errorf("failed to create empty robots.txt: %w", err)
		}
		rc.cache[robotsURL] = &robotsCacheEntry{
			data:      emptyRobots,
			fetchedAt: time.Now(),
		}
		return emptyRobots, nil
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("robots.txt returned status %d", resp.StatusCode)
	}

	// Parse robots.txt
	robotsData, err := robotstxt.FromResponse(resp)
	if err != nil {
		return nil, fmt.Errorf("failed to parse robots.txt: %w", err)
	}

	// Cache the result
	rc.cache[robotsURL] = &robotsCacheEntry{
		data:      robotsData,
		fetchedAt: time.Now(),
	}

	return robotsData, nil
}

// GetCrawlDelay returns the crawl delay specified in robots.txt for a domain.
// Returns 0 if no crawl delay is specified or if robots.txt cannot be fetched.
func (rc *RobotsCache) GetCrawlDelay(ctx context.Context, targetURL, userAgent string) (time.Duration, error) {
	u, err := url.Parse(targetURL)
	if err != nil {
		return 0, fmt.Errorf("invalid URL: %w", err)
	}

	robotsURL := fmt.Sprintf("%s://%s/robots.txt", u.Scheme, u.Host)
	robotsData, err := rc.getRobotsData(ctx, robotsURL)
	if err != nil {
		return 0, nil // Default to no delay on error
	}

	group := robotsData.FindGroup(userAgent)
	return group.CrawlDelay, nil
}

// GetCacheSize returns the number of domains currently cached.
// Useful for debugging and monitoring.
func (rc *RobotsCache) GetCacheSize() int {
	rc.mu.RLock()
	defer rc.mu.RUnlock()
	return len(rc.cache)
}
