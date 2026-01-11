package activities

import (
	"context"
	"fmt"
)

// CheckVisited returns true if the URL has already been crawled.
func (a *Activities) CheckVisited(ctx context.Context, url string) (bool, error) {
	exists, err := a.Metadata.CheckVisited(ctx, url)
	if err != nil {
		return false, fmt.Errorf("failed to check visited status: %w", err)
	}
	return exists, nil
}
