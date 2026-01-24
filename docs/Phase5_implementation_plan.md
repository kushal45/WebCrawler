# Phase 5: Scalability & Production Readiness

## Goal

Transform the web crawler from a functional MVP into a production-ready system capable of large-scale crawls. This phase addresses the limitations identified in Phase 4 and adds critical features for reliability, performance, and compliance.

## User Review Required

> [!IMPORTANT]
> **Breaking Change: ContinueAsNew State Management**
> 
> Implementing `ContinueAsNew` will change the workflow's state handling. The in-memory queue will be serialized and passed to the new workflow execution. This means:
> - Workflow IDs will remain the same, but Run IDs will change
> - Event history will reset at each continuation
> - Debugging will require tracing across multiple workflow runs
> 
> **Alternative**: Use Child Workflows instead of a single iterative workflow. Trade-offs:
> - ✅ Simpler state management (each child is independent)
> - ✅ Better fault isolation (one child failure doesn't block others)
> - ❌ More complex orchestration logic
> - ❌ Higher overhead (more workflow executions)
> 
> **Recommendation**: Proceed with `ContinueAsNew` for MVP, but design the queue state struct to be easily portable to Child Workflows if needed.

> [!WARNING]
> **Rate Limiting Configuration**
> 
> Adding rate limiting will slow down crawls significantly. Need to decide:
> - Global rate limit across all workers? (Requires distributed coordination)
> - Per-worker rate limit? (Simpler, but may violate politeness if multiple workers crawl the same domain)
> - Respect `Crawl-delay` from robots.txt? (Standard practice, but some sites set unreasonably high values)
> 
> **Questions for User**:
> 1. What is the acceptable crawl rate? (e.g., max 10 requests/second per domain)
> 2. Should we implement a robots.txt parser, or start with a fixed delay?
> 3. Priority: Crawl speed vs. server politeness?

---

## Proposed Changes

### Component 1: Workflow State Management

#### [MODIFY] [crawl_workflow.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/workflows/crawl_workflow.go)

**Current Problem**: Workflow event history grows unbounded. Each URL crawled adds ~6-8 events (Schedule → Start → Complete for Fetch, Parse, Persist). For 10,000 URLs, this exceeds Temporal's 50K event limit.

**Solution**: Implement `ContinueAsNew` to reset history while preserving state.

**Changes**:
1. Define `WorkflowState` struct to serialize queue and progress:
   ```go
   type WorkflowState struct {
       Queue       []QueueItem
       Visited     map[string]bool
       PagesCrawled int
       LastDepth    int
   }
   ```

2. Add continuation logic after processing N URLs:
   ```go
   const MAX_URLS_PER_CONTINUATION = 100
   
   if pagesCrawled >= MAX_URLS_PER_CONTINUATION && len(queue) > 0 {
       state := WorkflowState{
           Queue:       queue,
           Visited:     visited,
           PagesCrawled: pagesCrawled,
       }
       return workflow.NewContinueAsNewError(ctx, "CrawlWorkflow", job, state)
   }
   ```

3. Modify workflow signature to accept optional state:
   ```go
   func CrawlWorkflow(ctx workflow.Context, job *model.CrawlJob, state *WorkflowState) error
   ```

4. Restore state at workflow start:
   ```go
   if state != nil {
       queue = state.Queue
       visited = state.Visited
       pagesCrawled = state.PagesCrawled
   } else {
       queue = []QueueItem{{URL: job.SeedURL, Depth: 0}}
       visited = make(map[string]bool)
       pagesCrawled = 0
   }
   ```

**Testing**: Create a test with a deep link structure (100+ URLs) to verify continuation works correctly.

---

### Component 2: Rate Limiting

#### [NEW] [internal/activities/ratelimit.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/ratelimit.go)

**Approach**: Start with a simple per-worker, per-domain rate limiter using `golang.org/x/time/rate`.

**Implementation**:
```go
package activities

import (
    "context"
    "fmt"
    "net/url"
    "sync"
    "time"
    "golang.org/x/time/rate"
)

type RateLimiter struct {
    limiters map[string]*rate.Limiter
    mu       sync.Mutex
}

func NewRateLimiter() *RateLimiter {
    return &RateLimiter{
        limiters: make(map[string]*rate.Limiter),
    }
}

func (rl *RateLimiter) Wait(ctx context.Context, targetURL string) error {
    u, err := url.Parse(targetURL)
    if err != nil {
        return fmt.Errorf("invalid URL: %w", err)
    }
    
    domain := u.Host
    rl.mu.Lock()
    limiter, exists := rl.limiters[domain]
    if !exists {
        // 1 request per second per domain
        limiter = rate.NewLimiter(rate.Every(1*time.Second), 1)
        rl.limiters[domain] = limiter
    }
    rl.mu.Unlock()
    
    return limiter.Wait(ctx)
}
```

#### [MODIFY] [fetch.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/fetch.go)

Add rate limiting before making HTTP request:
```go
func (a *Activities) Fetch(ctx context.Context, input FetchInput) (FetchOutput, error) {
    // Rate limit
    if err := a.RateLimiter.Wait(ctx, input.URL); err != nil {
        return FetchOutput{}, fmt.Errorf("rate limiter error: %w", err)
    }
    
    // Existing fetch logic...
}
```

#### [MODIFY] [activities.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/activities.go)

Inject rate limiter:
```go
type Activities struct {
    Storage     ports.StorageService
    Metadata    ports.MetadataService
    RateLimiter *RateLimiter
}

func NewActivities(storage ports.StorageService, metadata ports.MetadataService) *Activities {
    return &Activities{
        Storage:     storage,
        Metadata:    metadata,
        RateLimiter: NewRateLimiter(),
    }
}
```

---

### Component 3: Enhanced Error Handling

#### [MODIFY] [fetch.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/fetch.go)

**Current Problem**: All HTTP errors trigger retries. Some errors are non-retryable (404, 403, invalid URL).

**Solution**: Use `temporal.NewNonRetryableApplicationError` for permanent failures.

**Changes**:
```go
import "go.temporal.io/sdk/temporal"

func (a *Activities) Fetch(ctx context.Context, input FetchInput) (FetchOutput, error) {
    // ... existing code ...
    
    resp, err := client.Get(input.URL)
    if err != nil {
        // Check if it's a DNS error or timeout (retryable)
        if isNetworkError(err) {
            return FetchOutput{}, fmt.Errorf("network error (retryable): %w", err)
        }
        // Invalid URL - non-retryable
        return FetchOutput{}, temporal.NewNonRetryableApplicationError(
            fmt.Sprintf("invalid URL: %v", err),
        )
    }
    
    if resp.StatusCode == 404 || resp.StatusCode == 410 {
        // Page not found - non-retryable
        return FetchOutput{
            StatusCode: resp.StatusCode,
            Error:      "Page not found",
        }, temporal.NewNonRetryableApplicationError(
            fmt.Sprintf("HTTP %d: page not found", resp.StatusCode),
        )
    }
    
    if resp.StatusCode >= 400 && resp.StatusCode < 500 {
        // Client error (403, 401, etc.) - non-retryable
        return FetchOutput{
            StatusCode: resp.StatusCode,
            Error:      fmt.Sprintf("Client error: %d", resp.StatusCode),
        }, temporal.NewNonRetryableApplicationError(
            fmt.Sprintf("HTTP %d: client error", resp.StatusCode),
        )
    }
    
    if resp.StatusCode >= 500 {
        // Server error - retryable
        return FetchOutput{}, fmt.Errorf("HTTP %d: server error (retryable)", resp.StatusCode)
    }
    
    // ... rest of existing code ...
}

func isNetworkError(err error) bool {
    // Check for DNS, timeout, connection refused, etc.
    // Use errors.As to check for specific error types
    return true // Simplified for now
}
```

**Testing**: Create unit tests for each error category to verify retry behavior.

---

### Component 4: Storage Optimization

#### [MODIFY] [filesystem.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/adapters/storage/filesystem.go)

**Current Problem**: HTML files are stored uncompressed, consuming significant disk space.

**Solution**: Compress HTML content using gzip before saving.

**Changes**:
```go
import (
    "compress/gzip"
    "io"
)

func (fs *FileSystemAdapter) SaveHTML(ctx context.Context, jobID, htmlContent string) (string, error) {
    // ... existing filename generation ...
    
    file, err := os.Create(fullPath)
    if err != nil {
        return "", fmt.Errorf("failed to create file: %w", err)
    }
    defer file.Close()
    
    // Compress with gzip
    gzipWriter := gzip.NewWriter(file)
    defer gzipWriter.Close()
    
    _, err = gzipWriter.Write([]byte(htmlContent))
    if err != nil {
        return "", fmt.Errorf("failed to write compressed content: %w", err)
    }
    
    return relativePath + ".gz", nil
}
```

**Note**: Update file extension to `.html.gz` and modify any read operations to decompress.

#### [NEW] [internal/adapters/storage/s3_adapter.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/adapters/storage/s3_adapter.go) (Future)

**Defer to Phase 6**: Implementing S3 storage for scalability. Document the interface contract:
- `SaveHTML(ctx, jobID, content) → (s3Key, error)`
- `GetHTML(ctx, s3Key) → (decompressedContent, error)`

---

### Component 5: Observability

#### [NEW] [internal/core/model/metrics.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/core/model/metrics.go)

**Goal**: Track crawl progress and performance metrics.

**Metrics to Track**:
- Pages crawled per second
- Average fetch time
- Error rate by type (network, HTTP 4xx, HTTP 5xx)
- Queue depth

**Implementation** (Simplified for MVP):
```go
type CrawlMetrics struct {
    PagesCrawled     int
    PagesSkipped     int
    Errors           map[string]int // error type → count
    StartTime        time.Time
    LastUpdateTime   time.Time
}

func (m *CrawlMetrics) RecordSuccess() {
    m.PagesCrawled++
    m.LastUpdateTime = time.Now()
}

func (m *CrawlMetrics) RecordError(errorType string) {
    if m.Errors == nil {
        m.Errors = make(map[string]int)
    }
    m.Errors[errorType]++
    m.LastUpdateTime = time.Now()
}
```

#### [MODIFY] [crawl_workflow.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/workflows/crawl_workflow.go)

Log metrics periodically:
```go
metrics := &CrawlMetrics{StartTime: workflow.Now(ctx)}

for len(queue) > 0 {
    // ... existing BFS logic ...
    
    if err == nil {
        metrics.RecordSuccess()
    } else {
        metrics.RecordError(getErrorType(err))
    }
    
    // Log metrics every 10 pages
    if metrics.PagesCrawled % 10 == 0 {
        logger.Info("Crawl progress", 
            "pagesCrawled", metrics.PagesCrawled,
            "queueDepth", len(queue),
            "errors", metrics.Errors,
        )
    }
}
```

---

## Verification Plan

### Automated Tests

1. **ContinueAsNew Test** ([test/continuation_test.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/test/continuation_test.go))
   - Mock 150 URLs across 3 depth levels
   - Verify workflow continues after 100 URLs
   - Assert state is correctly restored in new execution
   - Command: `go test -v ./test -run TestContinueAsNew`

2. **Rate Limiter Test** ([test/ratelimit_test.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/test/ratelimit_test.go))
   - Verify 1 request/second per domain
   - Test concurrent requests to different domains
   - Command: `go test -v ./test -run TestRateLimiter`

3. **Error Handling Test** ([test/error_handling_test.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/test/error_handling_test.go))
   - Mock HTTP 404, 500, network errors
   - Verify non-retryable errors don't trigger retries
   - Verify retryable errors use exponential backoff
   - Command: `go test -v ./test -run TestErrorHandling`

4. **Compression Test** ([test/storage_test.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/test/storage_test.go))
   - Save 1MB HTML file
   - Verify file size is < 200KB (gzip compression ratio)
   - Verify decompressed content matches original
   - Command: `go test -v ./test -run TestCompression`

### Manual Verification

1. **Large-Scale Crawl**
   - Crawl `https://golang.org` with `depth=3` (expected ~500-1000 URLs)
   - Monitor Temporal UI for `ContinueAsNew` events
   - Verify no event history limit errors
   - Check worker logs for continuation messages

2. **Rate Limiting Verification**
   - Crawl a site with `depth=2`
   - Monitor `worker.log` for rate limiter messages
   - Verify requests to same domain are spaced ≥1 second apart
   - Use `tcpdump` or browser DevTools to confirm

3. **Disk Space Verification**
   - Compare file sizes: uncompressed vs. compressed
   - Verify 70-80% reduction for HTML files
   - Check `data/crawled_content/` directory size

---

## Implementation Order

1. ✅ **Rate Limiting** (Lowest risk, immediate benefit)
2. ✅ **Enhanced Error Handling** (Reduces unnecessary retries)
3. ✅ **Storage Compression** (Independent of workflow logic)
4. ✅ **Observability/Metrics** (Helps debug ContinueAsNew)
5. ✅ **ContinueAsNew** (Highest complexity, test last)

---

## Logging
Proper logging from stdout and stderr redirected to file

## Rollback Plan

If `ContinueAsNew` introduces bugs:
- Revert workflow code to Phase 4 version
- Keep rate limiting and error handling changes (they're orthogonal)
- Deploy without large-scale crawl capability until fixed

---

## Phase 6 Preview (Deferred)

- **Distributed Crawling**: Multiple workers with shared queue (Redis/Kafka)
- **robots.txt Parser**: Use `github.com/temoto/robotstxt` library
- **URL Frontier**: Priority queue for URL scheduling
- **Content Deduplication**: Detect near-duplicate pages using MinHash/SimHash
- **Dashboard**: Web UI to monitor crawl progress and analytics
