package main

import (
	"context"
	"flag"
	"log"
	"time"

	"go.temporal.io/sdk/client"

	"webCrawler/internal/core/model"
	"webCrawler/internal/workflows"
)

func main() {
	var url string
	var depth int
	flag.StringVar(&url, "url", "https://example.com", "URL to crawl")
	flag.IntVar(&depth, "depth", 2, "Max depth for recursion")
	flag.Parse()

	// 1. Connect to Temporal
	c, err := client.Dial(client.Options{
		HostPort: client.DefaultHostPort,
	})
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	defer c.Close()

	workflowOptions := client.StartWorkflowOptions{
		ID:        "crawl_job_" + url,
		TaskQueue: "crawler-task-queue",
	}

	// Pseudo-random UUID for testing to allow multiple runs
	// In production use github.com/google/uuid
	randomID := "123e4567-e89b-12d3-a456-42661417" + time.Now().Format("0405")

	job := &model.CrawlJob{
		ID:        randomID,
		SeedURL:   url,
		MaxDepth:  depth,
		Status:    "pending",
		CreatedAt: time.Now(),
	}

	// 2. Start Workflow
	we, err := c.ExecuteWorkflow(context.Background(), workflowOptions, workflows.CrawlWorkflow, job)
	if err != nil {
		log.Fatalln("Unable to execute workflow", err)
	}

	log.Printf("Started workflow ID=%s RunID=%s\n", we.GetID(), we.GetRunID())
}
