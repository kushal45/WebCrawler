package workflows

import (
	"time"
	"webCrawler/internal/activities"
	"webCrawler/internal/core/model"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// CrawlWorkflow orchestrates the crawling recursively (BFS).
func CrawlWorkflow(ctx workflow.Context, job *model.CrawlJob) error {
	// 1. Setup Options
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: time.Second,
			MaximumAttempts: 3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	logger := workflow.GetLogger(ctx)

	var activity_instance *activities.Activities // dummy for names

	// 0. Register Job (Once)
	// Only if this is the first run (not ContinueAsNew).
	// For MVP without ContinueAsNew logic passed in input, we assume Register is safe to call idempotent-ly
	// (PostgresAdapter.SaveJob uses ON CONFLICT DO UPDATE, so it is safe).
	err := workflow.ExecuteActivity(ctx, activity_instance.RegisterJob, *job).Get(ctx, nil)
	if err != nil {
		return err
	}

	// 1. Update Status to "running"
	err = workflow.ExecuteActivity(ctx, activity_instance.UpdateJobStatus, job.ID, "running").Get(ctx, nil)
	if err != nil {
		logger.Warn("Failed to update job status to running", "Error", err)
		// Don't fail workflow if status update fails - continue crawling
	}

	// Ensure we update final status on exit (completed or failed)
	defer func() {
		// Use a new context for the final status update
		// This ensures it runs even if the main context is cancelled
		newCtx, cancel := workflow.NewDisconnectedContext(ctx)
		defer cancel()

		finalStatus := "completed"
		if err != nil {
			finalStatus = "failed"
		}

		updateErr := workflow.ExecuteActivity(newCtx, activity_instance.UpdateJobStatus, job.ID, finalStatus).Get(newCtx, nil)
		if updateErr != nil {
			logger.Error("Failed to update final job status", "Status", finalStatus, "Error", updateErr)
		} else {
			logger.Info("Job status updated", "FinalStatus", finalStatus)
		}
	}()

	// ----------------------------------------------------
	// BFS Implementation
	// ----------------------------------------------------

	// State Configuration
	maxPages := 10 // Safety limit for "Orchard" phase

	type QueueItem struct {
		URL   string
		Depth int
	}

	queue := []QueueItem{{URL: job.SeedURL, Depth: 0}}
	visited := make(map[string]bool)
	pagesVisited := 0

	for len(queue) > 0 && pagesVisited < maxPages {
		// Pop
		item := queue[0]
		queue = queue[1:]

		currentURL := item.URL
		currentDepth := item.Depth

		// Depth Check
		if currentDepth > job.MaxDepth {
			continue
		}

		// Deduplication (In-Memory)
		if visited[currentURL] {
			continue
		}

		// Deduplication (Global/DB)
		var isVisitedGlobal bool
		err = workflow.ExecuteActivity(ctx, activity_instance.CheckVisited, currentURL).Get(ctx, &isVisitedGlobal)
		if err != nil {
			logger.Error("CheckVisited failed", "Error", err)
			continue // Skip on error? Or fail? Let's skip safely.
		}
		if isVisitedGlobal {
			logger.Info("Skipping already visited URL (Global)", "URL", currentURL)
			visited[currentURL] = true // Mark local cache
			continue
		}

		// ------------------------------------
		// Process Page
		// ------------------------------------
		logger.Info("Processing URL", "URL", currentURL, "Depth", currentDepth)

		// A. Fetch
		var fetchOutput activities.FetchOutput
		err = workflow.ExecuteActivity(ctx, activity_instance.Fetch, activities.FetchInput{
			URL:             currentURL,
			IgnoreRobotsTxt: job.IgnoreRobotsTxt,
		}).Get(ctx, &fetchOutput)
		if err != nil {
			logger.Error("Fetch failed", "URL", currentURL, "Error", err)
			visited[currentURL] = true // Mark visited so we don't retry immediately in this loop
			continue
		}

		// B. Parse
		var parseOutput activities.ParseOutput
		err = workflow.ExecuteActivity(ctx, activity_instance.Parse, activities.ParseInput{URL: currentURL, Body: fetchOutput.Body}).Get(ctx, &parseOutput)
		if err != nil {
			logger.Error("Parse failed", "URL", currentURL, "Error", err)
			visited[currentURL] = true
			continue
		}

		// C. Persist
		persistInput := activities.PersistInput{
			JobID:      job.ID,
			URL:        currentURL,
			Body:       fetchOutput.Body,
			Title:      parseOutput.Title,
			StatusCode: fetchOutput.StatusCode,
			Links:      parseOutput.Links,
		}
		err = workflow.ExecuteActivity(ctx, activity_instance.Persist, persistInput).Get(ctx, nil)
		if err != nil {
			logger.Error("Persist failed", "URL", currentURL, "Error", err)
			// Don't continue, maybe try next URL
		}

		// ------------------------------------
		// Update State
		// ------------------------------------
		visited[currentURL] = true
		pagesVisited++

		// Append new links to queue
		// (Simple filter: don't add if known visited)
		if currentDepth < job.MaxDepth {
			logger.Info("Found links", "Count", len(parseOutput.Links), "ParentURL", currentURL)
			for _, link := range parseOutput.Links {
				if !visited[link] {
					logger.Info("Queueing new URL", "URL", link, "Depth", currentDepth+1)
					queue = append(queue, QueueItem{
						URL:   link,
						Depth: currentDepth + 1,
					})
				} else {
					logger.Info("Skipping visited link", "URL", link)
				}
			}
		} else {
			logger.Info("Max depth reached, not queueing children", "CurrentDepth", currentDepth, "MaxDepth", job.MaxDepth)
		}
	}

	logger.Info("CrawlWorkflow Completed", "PagesVisited", pagesVisited)
	return nil
}
