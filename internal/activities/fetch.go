package activities

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

type FetchInput struct {
	URL string `json:"url"`
}

type FetchOutput struct {
	Body       []byte              `json:"body"`
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers"`
}

// Fetch handles the HTTP GET request.
func (a *Activities) Fetch(ctx context.Context, input FetchInput) (*FetchOutput, error) {
	// Create a client with a strict timeout
	// Ideally, this should be configurable or reused, but simple client is fine for MVP.
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	req, err := http.NewRequestWithContext(ctx, "GET", input.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}

	// Identify ourselves
	req.Header.Set("User-Agent", "Go-Temporal-Crawler/0.1")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	return &FetchOutput{
		Body:       body,
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
	}, nil
}
