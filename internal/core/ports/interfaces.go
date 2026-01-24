package ports

import (
	"context"
	"webCrawler/internal/core/model"
)

// StorageService defines how we save file content (HTML/PDF).
// This is an INTERFACE. In Node/Python, this is like an Abstract Base Class.
// We don't care if it saves to Disk or S3 here, just that it "Save"s.
type StorageService interface {
	// Save stores the raw content and returns the path/ID where it was saved.
	Save(ctx context.Context, filename string, data []byte) (string, error)

	// Get retrieves the content.
	Get(ctx context.Context, path string) ([]byte, error)
}

// MetadataService defines how we save database records (Jobs, Pages).
type MetadataService interface {
	// SaveJob saves the job status.
	SaveJob(ctx context.Context, job *model.CrawlJob) error

	// UpdateJobStatus updates the status of an existing job.
	// Used to track lifecycle: pending → running → completed/failed
	UpdateJobStatus(ctx context.Context, jobID string, status string) error

	// CheckVisited checks if a URL has already been visited (for deduplication).
	CheckVisited(ctx context.Context, url string) (bool, error)

	// SavePage records a visited page.
	SavePage(ctx context.Context, page *model.Page) error
}
