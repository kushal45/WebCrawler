package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"webCrawler/internal/core/model"
	// Import pgx driver purely for side-effects (registration)
	_ "github.com/jackc/pgx/v5/stdlib"
)

type PostgresAdapter struct {
	DB *sql.DB
}

func NewPostgresAdapter(dsn string) (*PostgresAdapter, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open db: %w", err)
	}

	// Configure connection pool for stability
	db.SetMaxOpenConns(10)                  // Maximum connections
	db.SetMaxIdleConns(5)                   // Keep 5 idle connections ready
	db.SetConnMaxLifetime(30 * time.Minute) // Recycle connections every 30 min
	db.SetConnMaxIdleTime(5 * time.Minute)  // Close idle connections after 5 min

	// Verify connectivity
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping db: %w", err)
	}

	return &PostgresAdapter{DB: db}, nil
}

// EnsureSchema is a helper for MVP to run the migration on startup.
// In prod, use a real migration tool (golang-migrate/goose).
func (p *PostgresAdapter) EnsureSchema(schemaPath string) error {
	content, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("failed to read schema file: %w", err)
	}
	_, err = p.DB.Exec(string(content))
	return err
}

func (p *PostgresAdapter) SaveJob(ctx context.Context, job *model.CrawlJob) error {
	query := `
		INSERT INTO jobs (id, seed_url, max_depth, status, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET status = $4
	`
	_, err := p.DB.ExecContext(ctx, query, job.ID, job.SeedURL, job.MaxDepth, job.Status, job.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to save job: %w", err)
	}
	return nil
}

// UpdateJobStatus updates the status of an existing job.
// This is idempotent - safe to call multiple times with the same status.
func (p *PostgresAdapter) UpdateJobStatus(ctx context.Context, jobID string, status string) error {
	query := `UPDATE jobs SET status = $1 WHERE id = $2`
	result, err := p.DB.ExecContext(ctx, query, status, jobID)
	if err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}

	// Verify the job exists
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("job not found: %s", jobID)
	}

	return nil
}

func (p *PostgresAdapter) CheckVisited(ctx context.Context, url string) (bool, error) {
	hash := generateHash(url)
	var exists bool
	query := `SELECT EXISTS(SELECT 1 FROM pages WHERE url_hash = $1)`

	err := p.DB.QueryRowContext(ctx, query, hash).Scan(&exists)
	if err != nil {
		// Log error for debugging retry behavior
		fmt.Printf("[CheckVisited] ERROR checking %s: %v\n", url, err)
		return false, fmt.Errorf("failed to check visited: %w", err)
	}
	// fmt.Printf("[CheckVisited] %s -> %v\n", url, exists)
	return exists, nil
}

func (p *PostgresAdapter) SavePage(ctx context.Context, page *model.Page) error {
	hash := generateHash(page.URL)
	query := `
		INSERT INTO pages (url_hash, url, job_id, status_code, title, local_path, links_count, crawled_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (url_hash) DO NOTHING
	`
	// Note: We need a JobID in the Page struct to link foreign keys correctly.
	// The current model might be missing it. We will handle that.
	// For now, assuming we pass a default or link it.
	// WAIT: model.Page in types.go does NOT have JobID.
	// I should update the model in types.go or accept JobID as arg.
	// Strict adherence to interface: SavePage(ctx, page).
	// So Page struct needs JobID.

	_, err := p.DB.ExecContext(ctx, query,
		hash, page.URL, page.JobID,
		page.StatusCode, page.Title, page.ContentPath, len(page.Links), page.CrawledAt,
	)
	if err != nil {
		return fmt.Errorf("failed to save page: %w", err)
	}
	return nil
}

// Ping verifies database connectivity
func (p *PostgresAdapter) Ping(ctx context.Context) error {
	return p.DB.PingContext(ctx)
}

// Close closes the database connection pool
func (p *PostgresAdapter) Close() error {
	return p.DB.Close()
}

func generateHash(s string) string {
	h := sha256.New()
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}
