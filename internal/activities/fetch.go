package activities

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"go.temporal.io/sdk/temporal"
)

type FetchInput struct {
	URL             string `json:"url"`
	IgnoreRobotsTxt bool   `json:"ignore_robots_txt"` // Skip robots.txt check if true
}

type FetchOutput struct {
	Body       []byte              `json:"body"`
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers"`
}

// Fetch handles the HTTP GET request with intelligent error handling.
// - Network errors (DNS, timeout, connection refused) → Retryable
// - HTTP 4xx (404, 403, 401) → Non-retryable
// - HTTP 5xx → Retryable
// - Invalid URL → Non-retryable
func (a *Activities) Fetch(ctx context.Context, input FetchInput) (*FetchOutput, error) {
	// Validate URL first
	if _, err := url.Parse(input.URL); err != nil {
		return nil, temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("invalid URL format: %v", err),
			"InvalidURL",
			err,
		)
	}

	// Check robots.txt compliance (unless explicitly ignored)
	if !input.IgnoreRobotsTxt {
		userAgent := "Go-Temporal-Crawler/0.1"
		allowed, err := a.RobotsCache.CheckAllowed(ctx, input.URL, userAgent)
		// Permissive error handling: on robots.txt fetch/parse errors, we allow crawling
		// This aligns with RFC 9309 which recommends treating fetch errors permissively
		if err != nil {
			// Log for monitoring but don't block the crawl
			// In production, this should be sent to metrics/monitoring system
		}
		if !allowed {
			return nil, temporal.NewNonRetryableApplicationError(
				fmt.Sprintf("URL disallowed by robots.txt: %s", input.URL),
				"RobotsDisallowed",
				nil,
			)
		}
	}

	// Rate limit before fetching to respect target server
	if err := a.RateLimiter.Wait(ctx, input.URL); err != nil {
		return nil, fmt.Errorf("rate limiter error: %w", err)
	}

	// Create a client with a strict timeout
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	req, err := http.NewRequestWithContext(ctx, "GET", input.URL, nil)
	if err != nil {
		return nil, temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("failed to create request: %v", err),
			"BadRequest",
			err,
		)
	}

	// Identify ourselves
	req.Header.Set("User-Agent", "Go-Temporal-Crawler/0.1")

	resp, err := client.Do(req)
	if err != nil {
		// Check if it's a network error (DNS, timeout, connection refused)
		if isNetworkError(err) {
			// These are retryable - temporary issues
			return nil, fmt.Errorf("network error (retryable): %w", err)
		}
		// Other errors are non-retryable
		return nil, temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("HTTP request failed: %v", err),
			"RequestFailed",
			err,
		)
	}
	defer resp.Body.Close()

	// Handle HTTP status codes
	switch {
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		// Page not found / gone - permanent, don't retry
		return &FetchOutput{
				StatusCode: resp.StatusCode,
				Body:       []byte{},
			}, temporal.NewNonRetryableApplicationError(
				fmt.Sprintf("page not found: HTTP %d", resp.StatusCode),
				"PageNotFound",
				nil,
			)

	case resp.StatusCode == 403 || resp.StatusCode == 401:
		// Forbidden / unauthorized - permanent, don't retry
		return &FetchOutput{
				StatusCode: resp.StatusCode,
				Body:       []byte{},
			}, temporal.NewNonRetryableApplicationError(
				fmt.Sprintf("access denied: HTTP %d", resp.StatusCode),
				"AccessDenied",
				nil,
			)

	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		// Other client errors - generally permanent
		return &FetchOutput{
				StatusCode: resp.StatusCode,
				Body:       []byte{},
			}, temporal.NewNonRetryableApplicationError(
				fmt.Sprintf("client error: HTTP %d", resp.StatusCode),
				"ClientError",
				nil,
			)

	case resp.StatusCode >= 500:
		// Server errors - temporary, should retry
		return &FetchOutput{
			StatusCode: resp.StatusCode,
			Body:       []byte{},
		}, fmt.Errorf("server error (retryable): HTTP %d", resp.StatusCode)
	}

	// Read body for successful responses (2xx, 3xx)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	return &FetchOutput{
		Body:       body,
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
	}, nil
}

// isNetworkError checks if an error is a transient network issue.
// These errors should be retried as they're often temporary.
func isNetworkError(err error) bool {
	// DNS errors
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}

	// Timeout errors
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	// Connection refused, reset, etc.
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}

	// URL errors (e.g., unsupported protocol after redirect)
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		// Recursively check the wrapped error
		return isNetworkError(urlErr.Err)
	}

	return false
}
