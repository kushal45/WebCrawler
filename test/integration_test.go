package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"webCrawler/internal/adapters/db"
	"webCrawler/internal/adapters/storage"
	"webCrawler/internal/core/model"
)

// TestAdapters Integration Test.
// Requires Docker Containers to be running.
// Run with: go test ./test/... -v
func TestAdapters(t *testing.T) {
	// 1. Setup Postgres Connection
	// DSN format: postgres://user:password@localhost:port/dbname?sslmode=disable
	dsn := "postgres://crawler_user:crawler_password@localhost:5432/crawler_db?sslmode=disable"

	pgAdapter, err := db.NewPostgresAdapter(dsn)
	if err != nil {
		t.Skipf("Skipping integration test: database not available: %v", err)
		return
	}

	// 2. Setup Schema (Migrate)
	// Clean slate for testing
	_, _ = pgAdapter.DB.Exec("DROP TABLE IF EXISTS pages CASCADE")
	_, _ = pgAdapter.DB.Exec("DROP TABLE IF EXISTS jobs CASCADE")

	// We read the schema file relative to this test file
	err = pgAdapter.EnsureSchema("../migrations/001_initial_schema.sql")
	if err != nil {
		t.Fatalf("Failed to run migrations: %v", err)
	}

	// 3. Setup FileSystem Adapter
	fsAdapter, err := storage.NewFileSystemAdapter("../data/test_crawled_data")
	if err != nil {
		t.Fatalf("Failed to create fs adapter: %v", err)
	}
	// Clean up after test
	defer os.RemoveAll("../data/test_crawled_data")

	ctx := context.Background()

	// ---------------------------------------------------------
	// TestCase A: Save and Read File
	// ---------------------------------------------------------
	fileName := "example_com.html"
	content := []byte("<html><body>Hello World</body></html>")

	savedPath, err := fsAdapter.Save(ctx, fileName, content)
	if err != nil {
		t.Errorf("FS Save failed: %v", err)
	}

	// Check if file exists
	loadedContent, err := fsAdapter.Get(ctx, savedPath)
	if err != nil {
		t.Errorf("FS Get failed: %v", err)
	}
	if string(loadedContent) != string(content) {
		t.Errorf("Content mismatch. Got %s, want %s", loadedContent, content)
	}

	// ---------------------------------------------------------
	// TestCase B: Save Job and Page to DB
	// ---------------------------------------------------------
	jobID := "11111111-1111-1111-1111-111111111111"
	job := &model.CrawlJob{
		ID:        jobID,
		SeedURL:   "http://example.com",
		MaxDepth:  1,
		Status:    "running",
		CreatedAt: time.Now(),
	}

	if err := pgAdapter.SaveJob(ctx, job); err != nil {
		t.Fatalf("DB SaveJob failed: %v", err)
	}

	// DEBUG: Verify Job exists
	var count int
	err = pgAdapter.DB.QueryRow("SELECT COUNT(*) FROM jobs WHERE id = $1", jobID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to count jobs: %v", err)
	}
	t.Logf("DEBUG: Found %d jobs with ID %s", count, jobID)
	if count == 0 {
		t.Fatalf("Job was NOT saved! This explains the FK error.")
	}

	// Test CheckVisited (Should be false)
	exists, err := pgAdapter.CheckVisited(ctx, "http://example.com/page1")
	if err != nil {
		t.Errorf("CheckVisited 1 failed: %v", err)
	}
	if exists {
		t.Errorf("Expected URL to be NOT visited")
	}

	// Save Page
	page := &model.Page{
		JobID:       jobID,
		URL:         "http://example.com/page1",
		StatusCode:  200,
		Title:       "Example Page",
		ContentPath: savedPath,
		Links:       []string{"http://example.com/page2"},
		CrawledAt:   time.Now(),
	}

	if err := pgAdapter.SavePage(ctx, page); err != nil {
		t.Fatalf("DB SavePage failed: %v", err)
	}

	// Test CheckVisited (Should be true now)
	exists, err = pgAdapter.CheckVisited(ctx, "http://example.com/page1")
	if err != nil {
		t.Errorf("CheckVisited 2 failed: %v", err)
	}
	if !exists {
		t.Errorf("Expected URL to be visited after save")
	}

	t.Log("Integration Test Passed! Adapters are working.")
}
