package model

import "time"

// CrawlJob represents a request to crawl a specific URL.
// In Node/Python, this would be your main "Job" object or dictionary.
type CrawlJob struct {
	ID              string    `json:"id"`
	SeedURL         string    `json:"seed_url"`
	MaxDepth        int       `json:"max_depth"`
	Status          string    `json:"status"`            // "pending", "in_progress", "completed", "failed"
	IgnoreRobotsTxt bool      `json:"ignore_robots_txt"` // If true, skip robots.txt checks (for testing)
	CreatedAt       time.Time `json:"created_at"`
}

// Page represents a single visited webpage.
type Page struct {
	JobID       string    `json:"job_id"` // Link to the parent Job
	URL         string    `json:"url"`
	StatusCode  int       `json:"status_code"`
	Title       string    `json:"title"`
	Links       []string  `json:"links"`        // List of outgoing URLs found on the page
	ContentPath string    `json:"content_path"` // File path where raw HTML is stored locally
	CrawledAt   time.Time `json:"crawled_at"`
}
