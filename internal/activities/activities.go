package activities

import (
	"webCrawler/internal/core/ports"
)

// Activities holds the dependencies required by our business logic steps.
type Activities struct {
	Storage     ports.StorageService
	Metadata    ports.MetadataService
	RateLimiter *RateLimiter
	RobotsCache *RobotsCache
}

// NewActivities creates the container for our activities.
func NewActivities(storage ports.StorageService, metadata ports.MetadataService) *Activities {
	return &Activities{
		Storage:     storage,
		Metadata:    metadata,
		RateLimiter: NewRateLimiter(), // Default: 1 req/sec per domain
		RobotsCache: NewRobotsCache(), // Default: 24-hour TTL
	}
}
