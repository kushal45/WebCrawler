package integration

import (
	"context"
	"testing"
	"time"
	"webCrawler/internal/activities"
	"webCrawler/internal/adapters/db"
	"webCrawler/internal/adapters/storage"
	"webCrawler/internal/core/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
)

func TestUpdateJobStatus_DatabaseIntegration(t *testing.T) {
	t.Skip("Requires database connection - run manually with Docker")

	// Setup database connection
	dsn := "postgres://crawler_user:crawler_pass@localhost:5432/crawler_db?sslmode=disable"
	adapter, err := db.NewPostgresAdapter(dsn)
	require.NoError(t, err)
	defer adapter.Close()

	ctx := context.Background()

	// Create a test job
	jobID := "test-job-" + time.Now().Format("20060102150405")
	job := &model.CrawlJob{
		ID:        jobID,
		SeedURL:   "https://example.com",
		MaxDepth:  2,
		Status:    "pending",
		CreatedAt: time.Now(),
	}

	// 1. Save job
	err = adapter.SaveJob(ctx, job)
	require.NoError(t, err)

	// Verify initial status
	var status string
	err = adapter.DB.QueryRowContext(ctx, "SELECT status FROM jobs WHERE id = $1", jobID).Scan(&status)
	require.NoError(t, err)
	assert.Equal(t, "pending", status, "Initial status should be 'pending'")

	// 2. Update to "running"
	err = adapter.UpdateJobStatus(ctx, jobID, "running")
	require.NoError(t, err)

	// Verify status changed
	err = adapter.DB.QueryRowContext(ctx, "SELECT status FROM jobs WHERE id = $1", jobID).Scan(&status)
	require.NoError(t, err)
	assert.Equal(t, "running", status, "Status should be 'running'")

	// 3. Update to "completed"
	err = adapter.UpdateJobStatus(ctx, jobID, "completed")
	require.NoError(t, err)

	// Verify final status
	err = adapter.DB.QueryRowContext(ctx, "SELECT status FROM jobs WHERE id = $1", jobID).Scan(&status)
	require.NoError(t, err)
	assert.Equal(t, "completed", status, "Final status should be 'completed'")

	// Cleanup
	_, err = adapter.DB.ExecContext(ctx, "DELETE FROM jobs WHERE id = $1", jobID)
	require.NoError(t, err)
}

func TestUpdateJobStatus_NonExistentJob(t *testing.T) {
	t.Skip("Requires database connection - run manually with Docker")

	dsn := "postgres://crawler_user:crawler_pass@localhost:5432/crawler_db?sslmode=disable"
	adapter, err := db.NewPostgresAdapter(dsn)
	require.NoError(t, err)
	defer adapter.Close()

	ctx := context.Background()

	// Try to update a job that doesn't exist
	err = adapter.UpdateJobStatus(ctx, "nonexistent-job-id", "running")
	assert.Error(t, err, "Should return error for non-existent job")
	assert.Contains(t, err.Error(), "job not found", "Error should mention job not found")
}

func TestUpdateJobStatus_Activity(t *testing.T) {
	// Create test environment
	testSuite := &testsuite.WorkflowTestSuite{}
	env := testSuite.NewTestActivityEnvironment()

	// Create mock storage and metadata adapters
	storageAdapter, err := storage.NewFileSystemAdapter("./test_data")
	require.NoError(t, err)
	metadata := &MockMetadataService{}

	act := activities.NewActivities(storageAdapter, metadata)

	// Register the activity
	env.RegisterActivity(act.UpdateJobStatus)

	// Test UpdateJobStatus activity
	_, err = env.ExecuteActivity(act.UpdateJobStatus, "test-job-123", "running")
	require.NoError(t, err)

	// Verify the mock was called correctly
	assert.Equal(t, 1, metadata.UpdateStatusCallCount)
	assert.Equal(t, "test-job-123", metadata.LastJobID)
	assert.Equal(t, "running", metadata.LastStatus)
}

// MockMetadataService for testing
type MockMetadataService struct {
	UpdateStatusCallCount int
	LastJobID             string
	LastStatus            string
}

func (m *MockMetadataService) SaveJob(ctx context.Context, job *model.CrawlJob) error {
	return nil
}

func (m *MockMetadataService) UpdateJobStatus(ctx context.Context, jobID string, status string) error {
	m.UpdateStatusCallCount++
	m.LastJobID = jobID
	m.LastStatus = status
	return nil
}

func (m *MockMetadataService) CheckVisited(ctx context.Context, url string) (bool, error) {
	return false, nil
}

func (m *MockMetadataService) SavePage(ctx context.Context, page *model.Page) error {
	return nil
}
