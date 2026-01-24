package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"webCrawler/internal/activities"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRobotsCache_DisallowedPath(t *testing.T) {
	// Create mock server with robots.txt
	robotsTxt := `User-agent: *
Disallow: /private/
Disallow: /admin/
Allow: /public/`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(200)
			w.Write([]byte(robotsTxt))
			return
		}
		w.WriteHeader(404)
	}))
	defer server.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Test disallowed paths
	allowed, err := cache.CheckAllowed(ctx, server.URL+"/private/data.html", "*")
	require.NoError(t, err)
	assert.False(t, allowed, "private path should be disallowed")

	allowed, err = cache.CheckAllowed(ctx, server.URL+"/admin/panel", "*")
	require.NoError(t, err)
	assert.False(t, allowed, "admin path should be disallowed")

	// Test allowed path
	allowed, err = cache.CheckAllowed(ctx, server.URL+"/public/data.html", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "public path should be allowed")

	// Test root path (not explicitly disallowed)
	allowed, err = cache.CheckAllowed(ctx, server.URL+"/index.html", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "root path should be allowed by default")
}

func TestRobotsCache_NoRobotsTxt(t *testing.T) {
	// Mock server with no robots.txt (404)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	}))
	defer server.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Should allow all when no robots.txt exists
	allowed, err := cache.CheckAllowed(ctx, server.URL+"/any/path", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "should allow all when robots.txt is missing")

	allowed, err = cache.CheckAllowed(ctx, server.URL+"/private/admin", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "should allow all paths when no robots.txt")
}

func TestRobotsCache_Caching(t *testing.T) {
	fetchCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fetchCount++
			w.WriteHeader(200)
			w.Write([]byte("User-agent: *\nDisallow: /admin/"))
			return
		}
		w.WriteHeader(404)
	}))
	defer server.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// First request - should fetch
	cache.CheckAllowed(ctx, server.URL+"/page1", "*")
	assert.Equal(t, 1, fetchCount, "should fetch robots.txt once")

	// Second request - should use cache
	cache.CheckAllowed(ctx, server.URL+"/page2", "*")
	assert.Equal(t, 1, fetchCount, "should use cached robots.txt")

	// Third request to different path - still cached
	cache.CheckAllowed(ctx, server.URL+"/admin/dashboard", "*")
	assert.Equal(t, 1, fetchCount, "should still use cached robots.txt")

	// Verify cache size
	assert.Equal(t, 1, cache.GetCacheSize(), "should have 1 domain cached")
}

func TestRobotsCache_UserAgentSpecific(t *testing.T) {
	robotsTxt := `User-agent: Go-Temporal-Crawler
Disallow: /private/
Disallow: /api/

User-agent: *
Disallow: /admin/`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(200)
			w.Write([]byte(robotsTxt))
			return
		}
		w.WriteHeader(404)
	}))
	defer server.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Our crawler should be blocked from /private/
	allowed, err := cache.CheckAllowed(ctx, server.URL+"/private/data", "Go-Temporal-Crawler")
	require.NoError(t, err)
	assert.False(t, allowed, "should block /private/ for Go-Temporal-Crawler")

	// Our crawler should be blocked from /api/
	allowed, err = cache.CheckAllowed(ctx, server.URL+"/api/v1/users", "Go-Temporal-Crawler")
	require.NoError(t, err)
	assert.False(t, allowed, "should block /api/ for Go-Temporal-Crawler")

	// But generic bots blocked from /admin/
	allowed, err = cache.CheckAllowed(ctx, server.URL+"/admin/", "*")
	require.NoError(t, err)
	assert.False(t, allowed, "should block /admin/ for generic bots")

	// Our crawler should be allowed to /admin/ (not in our rules)
	allowed, err = cache.CheckAllowed(ctx, server.URL+"/admin/", "Go-Temporal-Crawler")
	require.NoError(t, err)
	assert.True(t, allowed, "should allow /admin/ for Go-Temporal-Crawler")
}

func TestRobotsCache_CrawlDelay(t *testing.T) {
	robotsTxt := `User-agent: *
Crawl-delay: 5
Disallow: /admin/`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(200)
			w.Write([]byte(robotsTxt))
			return
		}
		w.WriteHeader(404)
	}))
	defer server.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Get crawl delay
	delay, err := cache.GetCrawlDelay(ctx, server.URL+"/page", "*")
	require.NoError(t, err)
	assert.Equal(t, 5*time.Second, delay, "should return 5 second crawl delay")
}

func TestRobotsCache_MultipleDomains(t *testing.T) {
	// Server 1 - strict rules
	server1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(200)
			w.Write([]byte("User-agent: *\nDisallow: /"))
			return
		}
		w.WriteHeader(404)
	}))
	defer server1.Close()

	// Server 2 - permissive
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(200)
			w.Write([]byte("User-agent: *\nAllow: /"))
			return
		}
		w.WriteHeader(404)
	}))
	defer server2.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Server 1 should block all
	allowed, err := cache.CheckAllowed(ctx, server1.URL+"/page", "*")
	require.NoError(t, err)
	assert.False(t, allowed, "server1 should block all paths")

	// Server 2 should allow all
	allowed, err = cache.CheckAllowed(ctx, server2.URL+"/page", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "server2 should allow all paths")

	// Verify both domains are cached
	assert.Equal(t, 2, cache.GetCacheSize(), "should have 2 domains cached")
}

func TestRobotsCache_InvalidURL(t *testing.T) {
	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Invalid URL should return error
	_, err := cache.CheckAllowed(ctx, "ht!tp://invalid", "*")
	assert.Error(t, err, "should return error for invalid URL")
	assert.Contains(t, err.Error(), "invalid URL", "error should mention invalid URL")
}

func TestRobotsCache_ServerError(t *testing.T) {
	// Mock server that returns 500 for robots.txt
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(404)
	}))
	defer server.Close()

	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Should allow crawling on server error (permissive stance)
	allowed, err := cache.CheckAllowed(ctx, server.URL+"/page", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "should allow crawling when robots.txt returns 500")
}

func TestRobotsCache_PermissiveOnFetchError(t *testing.T) {
	cache := activities.NewRobotsCache()
	ctx := context.Background()

	// Use invalid domain that will cause network error
	allowed, err := cache.CheckAllowed(ctx, "http://this-domain-does-not-exist-123456.com/page", "*")
	require.NoError(t, err)
	assert.True(t, allowed, "should allow crawling on network error (permissive stance)")
}
