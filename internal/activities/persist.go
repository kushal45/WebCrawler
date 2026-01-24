package activities

import (
	"context"
	"fmt"
	"time"
	"webCrawler/internal/core/model"
)

type PersistInput struct {
	JobID      string   `json:"job_id"`
	URL        string   `json:"url"`
	Body       []byte   `json:"body"`
	Title      string   `json:"title"`
	StatusCode int      `json:"status_code"`
	Links      []string `json:"links"`
}

// Persist saves the HTML to storage AND the metadata to DB.
func (a *Activities) Persist(ctx context.Context, input PersistInput) error {
	// 1. Save Blob (HTML)
	// Filename strategy: "jobID_sanitizedURL.html" or similar.
	// For MVP, simplistic name:
	filename := fmt.Sprintf("%s_%d.html", input.JobID, time.Now().UnixNano())

	savedPath, err := a.Storage.Save(ctx, filename, input.Body)
	if err != nil {
		return fmt.Errorf("failed to save blob: %w", err)
	}

	// 2. Save Metadata (DB)
	page := &model.Page{
		JobID:       input.JobID,
		URL:         input.URL,
		StatusCode:  input.StatusCode,
		Title:       input.Title,
		ContentPath: savedPath,
		Links:       input.Links,
		CrawledAt:   time.Now(),
	}

	if err := a.Metadata.SavePage(ctx, page); err != nil {
		return fmt.Errorf("failed to save page metadata: %w", err)
	}

	return nil
}

// RegisterJob saves the initial job state to the database.
func (a *Activities) RegisterJob(ctx context.Context, job model.CrawlJob) error {
	if err := a.Metadata.SaveJob(ctx, &job); err != nil {
		return fmt.Errorf("failed to register job: %w", err)
	}
	return nil
}

// UpdateJobStatus updates the status of an existing job.
// Used to track job lifecycle: pending → running → completed → failed
func (a *Activities) UpdateJobStatus(ctx context.Context, jobID string, status string) error {
	if err := a.Metadata.UpdateJobStatus(ctx, jobID, status); err != nil {
		return fmt.Errorf("failed to update job status to '%s': %w", status, err)
	}
	return nil
}
