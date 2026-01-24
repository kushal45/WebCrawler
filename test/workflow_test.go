package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"

	"webCrawler/internal/activities"
	"webCrawler/internal/adapters/db"
	"webCrawler/internal/adapters/storage"
	"webCrawler/internal/core/model"
	"webCrawler/internal/workflows"
)

type WorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *WorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
}

func (s *WorkflowTestSuite) AfterTest(suiteName, testName string) {
	s.env.AssertExpectations(s.T())
}

// TestWorkflowEndToEnd runs the CrawlWorkflow with REAL Adapters (Integration Check).
func (s *WorkflowTestSuite) TestWorkflowEndToEnd() {
	// Skip this test in CI environment - requires Docker PostgreSQL
	if os.Getenv("CI") != "" {
		s.T().Skip("Skipping integration test in CI - requires Docker PostgreSQL")
	}

	// 1. Setup Real Adapters (connecting to Docker)
	dsn := "postgres://crawler_user:crawler_password@localhost:5432/crawler_db?sslmode=disable"
	pgAdapter, err := db.NewPostgresAdapter(dsn)
	s.Require().NoError(err)

	// Ensure clean slate
	_, _ = pgAdapter.DB.Exec("DROP TABLE IF EXISTS pages CASCADE")
	_, _ = pgAdapter.DB.Exec("DROP TABLE IF EXISTS jobs CASCADE")
	err = pgAdapter.EnsureSchema("../migrations/001_initial_schema.sql")
	s.Require().NoError(err)

	fsAdapter, err := storage.NewFileSystemAdapter("../data/test_workflow_data")
	s.Require().NoError(err)
	defer os.RemoveAll("../data/test_workflow_data")

	// 2. Setup Activities
	a := activities.NewActivities(fsAdapter, pgAdapter)

	// 3. Register with Test Env
	s.env.RegisterWorkflow(workflows.CrawlWorkflow)
	s.env.RegisterActivity(a.Fetch)
	s.env.RegisterActivity(a.Parse)
	s.env.RegisterActivity(a.Persist)
	s.env.RegisterActivity(a.RegisterJob)
	s.env.RegisterActivity(a.CheckVisited)
	s.env.RegisterActivity(a.UpdateJobStatus) // CRITICAL: Must register this activity!

	// 4. Create Job Input
	job := &model.CrawlJob{
		ID:        "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", // Valid UUID required by Postgres
		SeedURL:   "https://example.com",                  // Real internet call!
		MaxDepth:  1,
		Status:    "pending",
		CreatedAt: time.Now(),
	}

	// CRITICAL FIX: We must save the Job to DB because the Persist Activity
	// will try to save a Page linked to this JobID. If Job isn't in DB, FK fails.
	err = pgAdapter.SaveJob(context.Background(), job)
	s.Require().NoError(err)

	// 5. Execute Workflow
	s.env.ExecuteWorkflow(workflows.CrawlWorkflow, job)

	// 6. Assertions
	s.True(s.env.IsWorkflowCompleted())
	s.NoError(s.env.GetWorkflowError())

	// Verify DB side-effects
	exists, err := pgAdapter.CheckVisited(context.Background(), "https://example.com")
	s.NoError(err)
	s.True(exists, "Expected https://example.com to be marked as visited in DB")
}

func TestWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(WorkflowTestSuite))
}
