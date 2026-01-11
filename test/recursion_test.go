package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"

	"webCrawler/internal/activities"
	"webCrawler/internal/core/model"
	"webCrawler/internal/workflows"
)

type RecursionTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *RecursionTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
}

func (s *RecursionTestSuite) AfterTest(suiteName, testName string) {
	s.env.AssertExpectations(s.T())
}

func (s *RecursionTestSuite) TestRecursionLoop() {
	// Job Input
	job := &model.CrawlJob{
		ID:        "job-recursive-mock",
		SeedURL:   "http://mock.com/page1",
		MaxDepth:  2,
		Status:    "pending",
		CreatedAt: time.Now(),
	}

	var a *activities.Activities

	// MOCK: RegisterJob
	s.env.OnActivity(a.RegisterJob, mock.Anything, mock.Anything).Return(nil)

	// MOCK: CheckVisited (Always return false initially)
	s.env.OnActivity(a.CheckVisited, mock.Anything, mock.Anything).Return(false, nil)

	// MOCK: Fetch & Parse logic
	// Page 1 -> Links to Page 2
	s.env.OnActivity(a.Fetch, mock.Anything, activities.FetchInput{URL: "http://mock.com/page1"}).Return(
		&activities.FetchOutput{Body: []byte("page1"), StatusCode: 200}, nil,
	)
	s.env.OnActivity(a.Parse, mock.Anything, activities.ParseInput{URL: "http://mock.com/page1", Body: []byte("page1")}).Return(
		&activities.ParseOutput{Title: "Page 1", Links: []string{"http://mock.com/page2"}}, nil,
	)
	s.env.OnActivity(a.Persist, mock.Anything, mock.MatchedBy(func(input activities.PersistInput) bool {
		return input.URL == "http://mock.com/page1"
	})).Return(nil)

	// Page 2 -> No Links
	s.env.OnActivity(a.Fetch, mock.Anything, activities.FetchInput{URL: "http://mock.com/page2"}).Return(
		&activities.FetchOutput{Body: []byte("page2"), StatusCode: 200}, nil,
	)
	s.env.OnActivity(a.Parse, mock.Anything, activities.ParseInput{URL: "http://mock.com/page2", Body: []byte("page2")}).Return(
		&activities.ParseOutput{Title: "Page 2", Links: []string{}}, nil,
	)
	s.env.OnActivity(a.Persist, mock.Anything, mock.MatchedBy(func(input activities.PersistInput) bool {
		return input.URL == "http://mock.com/page2"
	})).Return(nil)

	// EXECUTE
	s.env.ExecuteWorkflow(workflows.CrawlWorkflow, job)

	s.True(s.env.IsWorkflowCompleted())
	s.NoError(s.env.GetWorkflowError())

	// Ensure calls happened
	// Note: Testsuite validates expectations automatically in AfterTest?
	// Actually we should assert activity call counts if strict, but implicit matching works.
}

func TestRecursionTestSuite(t *testing.T) {
	suite.Run(t, new(RecursionTestSuite))
}
