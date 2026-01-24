# Development Plan: Distributed Web Crawler (MVP)

> **Role**: Product Manager & System Architect
> **Objective**: Build a robust, local-first Web Crawler using Temporal and Go.
> **Philosophy**: "Make it work, Make it right, Make it fast."

## Phase 1: Foundation & Environment (Days 1-2)
**Goal**: Establishing a working "Walking Skeleton" where the environment is set up and we can communicate with Temporal.

*   [x] **1.1 Environment Setup**
    *   Install Go 1.21+.
    *   Setup `docker-compose.yml`:
        *   Temporal Server (Lite/Dev).
        *   Postgres 15 (Metadata Store).
        *   Temporal UI.
*   [x] **1.2 Project Scaffolding**
    *   Initialize Go Module (`go mod init`).
    *   Create Directory Structure (Hexagonal: `core`, `adapters`, `workflows`).
    *   **Success Criteria**: `go run cmd/worker/main.go` starts and connects to Temporal without error.

## Phase 2: Core Domain & Adapters (Days 2-3)
**Goal**: Implement the "Ports and Adapters" layer so our core logic has valid storage mechanisms.

*   [x] **2.1 Domain Definition**
    *   Refine `CrawlJob` and `Page` structs.
    *   Finalize `StorageService` and `MetadataService` interfaces.
*   [x] **2.2 Infrastructure Implementation**
    *   **Adapter A**: `PostgresAdapter` - Implement `SavePage`, `CheckVisited`.
        *   *Tech*: Use `pgx` driver. Write Reusable SQL migrations.
    *   **Adapter B**: `FileSystemAdapter` - Implement `SaveBlob` (HTML files).
*   [x] **2.3 Integration Testing**
    *   Write a test that saves a dummy Page to Postgres and reads it back.

## Phase 3: The "Single Step" Workflow (Days 3-4)
**Goal**: Crawl a **single** URL successfully, processing and saving it. No recursion yet.

*   [x] **3.1 Activities Implementation**
    *   `FetchActivity`: Takes URL -> Returns HTML Body + Status.
    *   `ParseActivity`: Takes HTML -> Returns Title + List of Links.
    *   `PersistActivity`: Call Adapters to save HTML and DB Record.
*   [x] **3.2 Simple Workflow**
    *   Chain the activities: `Fetch` -> `Persist` -> `Parse`.
*   [x] **3.3 Triggering**
    *   Create `cmd/starter/main.go` to inject a CLI argument URL into the workflow.

## Phase 4: Orchard & Recursion (Days 4-6)
**Goal**: The Engine. Implement the crawling loop to traverse links.

*   [ ] **4.1 Frontier Implementation**
    *   Manage a Queue of URLs to visit inside the Workflow state.
*   [ ] **4.2 Deduplication**
    *   Before scheduling `Fetch`, call `CheckVisited` on DB.
*   [ ] **4.3 The Loop**
    *   Refactor Workflow to use a Loop (BFS pattern).
    *   Process URLs in batches (Parallel Activities).
    *   Manage `Depth` count.
*   [ ] **4.4 ContinueAsNew**
    *   Implement history rotation to prevent Temporal History bloat on large crawls.

## Phase 5: Politeness & Robustness (Days 6-7)
**Goal**: Be a good citizen of the internet.

*   [x] **5.1 Robots.txt**
    *   Add a pre-check Activity: `RobotsCheckActivity`.
*   [x] **5.2 Rate Limiting**
    *   Implement basic Token Bucket within the Worker or use `workflow.Sleep` constraints.
*   [x] **5.3 Error Handling**
    *   Handle `301 Redirects`.
    *   Handle `429 Too Many Requests` with backoff.

## Phase 6: Post-MVP Polish (Future)
*   [ ] **6.1 Dashboard**: Simple HTMX UI to view current jobs.
*   [ ] **6.2 S3 Migration**: Swap FileSystemAdapter for AWS S3.
*   [ ] **6.3 Distributed Workers**: Dockerize the worker to run multiple instances.

---

## Phase 6: Production MVP Readiness 🚀

**Status**: 📝 Planned  
**Goal**: Eliminate architectural limitations and achieve production-grade scalability

### Context

Phase 5 validation revealed critical gaps preventing production deployment:
- ❌ **Temporal Payload Limit (4MB)**: Large HTML pages (e.g., repurpose.io) fail during Fetch activity
- ⚠️ **Workflow History Limits**: No `ContinueAsNew` strategy for large-scale crawls (>1000 pages)
- 📊 **Limited Observability**: No metrics, no distributed tracing beyond basic logging
- ⏱️ **Fixed Timeouts**: Activities use default timeouts, not tuned for slow/fast sites

### Objectives

1. **Storage-First Architecture** (CRITICAL)
   - Eliminate payload size limitations
   - Support crawling pages of any size
   - Reduce memory footprint

2. **Large-Scale Crawl Support**
   - Implement `ContinueAsNew` for workflows >1000 pages
   - Handle crawls with 10K-100K pages

3. **Production Observability**
   - Prometheus metrics for monitoring
   - Distributed tracing for debugging
   - Alerting on failures

4. **Performance Tuning**
   - Configurable activity timeouts
   - Adaptive rate limiting
   - Resource optimization

---

### 6.1 Storage-First Architecture (P0 - Critical)

**Problem**: Fetch activity returns full HTML to workflow → Temporal gRPC 4MB limit

**Current Flow**:
```
Fetch → Return []byte (HTML) → Workflow → Parse(html) → Persist(html)
   ❌ Fails if HTML > 4MB
```

**New Flow**:
```
Fetch → Save to Storage → Return storagePath → Parse(storagePath) → Persist(metadata)
   ✅ No size limit, path is ~100 bytes
```

#### Implementation Plan

**6.1.1 Refactor Fetch Activity**
- Change signature: `Fetch(url) → (path string, statusCode int, err)`
- Save HTML directly to blob storage (filesystem/S3)
- Return storage path instead of HTML body
- Add size validation (warn if >10MB)

**6.1.2 Update Parse Activity**
- Change signature: `Parse(storagePath) → (links []string, title string, err)`
- Read HTML from storage path
- Extract links and metadata
- Stream parsing for large files

**6.1.3 Update Persist Activity**
- Change signature: `Persist(input PersistInput)` where input has `StoragePath` not `Body`
- Update database record with existing storage path
- Add metadata compression (JSON, not HTML)

**6.1.4 Update Workflow**
```go
// Before
fetchOut := Fetch(url)
parseOut := Parse(fetchOut.Body)  // Body = 8MB ❌
Persist(fetchOut.Body, parseOut)

// After
fetchOut := Fetch(url)              // Returns path ✅
parseOut := Parse(fetchOut.Path)    // Reads from storage
Persist(fetchOut.Path, parseOut)    // Just metadata
```

**Success Criteria**:
- Crawl repurpose.io successfully (HTML >4MB)
- Crawl 100MB HTML page without errors
- Memory usage <100MB per workflow

---

### 6.2 ContinueAsNew for Large Crawls (P1 - High)

**Problem**: Workflows have event history limits (~50K events). Large crawls (10K+ pages) exceed this.

**Solution**: Periodically restart workflow with `ContinueAsNew`

#### Implementation Plan

**6.2.1 Add State Checkpoint**
```go
type CrawlState struct {
    Visited    map[string]bool  // Already crawled URLs
    Queue      []QueueItem      // Remaining URLs
    PageCount  int              // Total pages crawled
}
```

**6.2.2 Implement ContinueAsNew Logic**
```go
const MAX_PAGES_PER_WORKFLOW = 1000

for len(queue) > 0 {
    // ... process page ...
    
    pagesProcessed++
    
    if pagesProcessed >= MAX_PAGES_PER_WORKFLOW {
        // Save state and continue as new
        return workflow.NewContinueAsNewError(
            ctx, 
            "CrawlWorkflow", 
            CrawlState{Visited: visited, Queue: queue}
        )
    }
}
```

**6.2.3 Load State on Restart**
```go
func CrawlWorkflow(ctx workflow.Context, job CrawJob, state *CrawlState) error {
    if state != nil {
        // Resume from checkpoint
        visited = state.Visited
        queue = state.Queue
    } else {
        // Fresh start
        visited = make(map[string]bool)
        queue = []QueueItem{{URL: job.SeedURL}}
    }
    // Continue crawling...
}
```

**Success Criteria**:
- Crawl 5,000 pages across multiple workflow continuations
- State preserved across restarts
- No duplicate crawls

---

### 6.3 Production Observability (P1 - High)

**Problem**: Limited visibility into crawler health, performance, and failures

#### 6.3.1 Prometheus Metrics

**Metrics to Track**:
```go
// Activity metrics
crawler_fetch_duration_seconds (histogram, labels: domain, status_code)
crawler_fetch_total (counter, labels: domain, status_code)
crawler_fetch_errors_total (counter, labels: domain, error_type)

// Workflow metrics
crawler_workflow_duration_seconds (histogram, labels: workflow_type)
crawler_pages_crawled_total (counter, labels: workflow_id)
crawler_queue_size (gauge, labels: workflow_id)

// Storage metrics
crawler_storage_bytes_total (counter, labels: compression)
crawler_compression_ratio (histogram)

// Database metrics
crawler_db_query_duration_seconds (histogram, labels: query_type)
```

**Implementation**:
- Add `prometheus/client_golang` dependency
- Create `/metrics` HTTP endpoint in worker
- Instrument activities with timers
- Use Temporal's interceptors for workflow metrics

**6.3.2 Distributed Tracing**

**Tools**: OpenTelemetry + Jaeger/Tempo

**Trace Spans**:
```
CrawlWorkflow
├─ RegisterJob
├─ CheckVisited (URL: example.com)
├─ Fetch (URL: example.com)
│  └─ HTTP GET example.com
├─ Parse (path: /data/...")
│  └─ HTML Extraction
└─ Persist
   ├─ DB Write (pages table)
   └─ Storage Write (metadata)
```

**Implementation**:
- Add OpenTelemetry SDK
- Configure Temporal with tracing interceptor
- Propagate trace context to activities
- Export to Jaeger

**6.3.3 Alerting**

**Alert Rules** (Prometheus Alertmanager):
```yaml
- alert: CrawlFailureRateHigh
  expr: rate(crawler_fetch_errors_total[5m]) > 0.1
  for: 5m
  annotations:
    summary: "High crawl failure rate"

- alert: WorkflowStuck
  expr: time() - crawler_workflow_last_activity > 600
  annotations:
    summary: "Workflow hasn't processed a page in 10min"
```

**Success Criteria**:
- Metrics dashboard in Grafana
- Trace visualization in Jaeger
- Alerts firing for failure scenarios

---

### 6.4 Performance Tuning (P2 - Medium)

#### 6.4.1 Configurable Activity Timeouts

**Current**: All activities use default 10s timeout

**New**: Per-activity configuration
```go
fetchOptions := workflow.ActivityOptions{
    StartToCloseTimeout: 30 * time.Second,  // Allow slow sites
    RetryPolicy: &temporal.RetryPolicy{
        MaximumAttempts: 2,  // Fast fail on 4xx
    },
}

parseOptions := workflow.ActivityOptions{
    StartToCloseTimeout: 60 * time.Second,  // Large HTML parsing
}
```

#### 6.4.2 Adaptive Rate Limiting

**Current**: Fixed 1 req/sec per domain

**New**: Dynamic based on server response
```go
type AdaptiveRateLimiter struct {
    baseRate   float64  // 1.0 req/sec
    currentRate float64 // Adjusted dynamically
}

func (r *AdaptiveRateLimiter) AdjustRate(statusCode int) {
    if statusCode == 429 {  // Too Many Requests
        r.currentRate *= 0.5  // Slow down
    } else if statusCode == 200 {
        r.currentRate = min(r.currentRate * 1.1, r.baseRate * 2)  // Speed up
    }
}
```

#### 6.4.3 Resource Optimization

**Optimizations**:
- Connection pooling for HTTP client (reuse connections)
- HTML parser streaming (don't load entire DOM)
- Database batch inserts (bulk save pages)
- Worker autoscaling (scale based on queue depth)

---

### 6.5 Testing Strategy

#### 6.5.1 End-to-End Production Test

**Test Scenario**: Crawl Wikipedia (large, complex domain)
- Seed: `https://en.wikipedia.org/wiki/Web_crawler`
- Depth: 3
- Expected Pages: ~500-1000
- Expected Size: 100MB+ total HTML

**Validation**:
- ✅ All pages crawled successfully
- ✅ No payload size errors
- ✅ ContinueAsNew triggered
- ✅ Metrics visible in Grafana
- ✅ Traces in Jaeger

#### 6.5.2 Stress Test

**Scenario**: Crawl 10,000 page static site
- Use mock HTTP server with generated pages
- Verify memory doesn't grow unbounded
- Confirm ContinueAsNew works at scale

#### 6.5.3 Failure Recovery Test

**Scenarios**:
- Worker crash mid-crawl → Workflow resumes
- Database connection loss → Activity retries
- Network timeout → Exponential backoff works

---

### Implementation Order

1. **Week 1**: Storage-First Architecture (6.1)
   - Day 1-2: Refactor Fetch activity
   - Day 3: Update Parse activity
   - Day 4: Update Persist activity
   - Day 5: Integration testing

2. **Week 2**: ContinueAsNew (6.2)
   - Day 1-2: Implement checkpoint logic
   - Day 3: Add state serialization
   - Day 4-5: Testing with large crawls

3. **Week 3**: Observability (6.3)
   - Day 1-2: Add Prometheus metrics
   - Day 3: Set up tracing
   - Day 4-5: Dashboards + alerts

4. **Week 4**: Performance + Production Test (6.4-6.5)
   - Day 1-2: Timeout configuration + adaptive rate limiting
   - Day 3-5: Wikipedia crawl test + stress testing

---

### Success Criteria (Phase 6 Complete)

| Feature | Target | Validation |
|---------|--------|------------|
| **Max Page Size** | Unlimited | Crawl 100MB HTML |
| **Max Crawl Size** | 10,000 pages | Wikipedia test |
| **ContinueAsNew** | Automatic | Triggered at 1000 pages |
| **Metrics** | Full coverage | Grafana dashboard |
| **Tracing** | End-to-end | Jaeger traces |
| **Memory Usage** | <200MB | Under load |
| **Failure Recovery** | Automatic | Worker crash test |

---

### Production Deployment Checklist

- [ ] Storage-first architecture deployed
- [ ] ContinueAsNew tested at scale
- [ ] Prometheus metrics exported
- [ ] Grafana dashboards created
- [ ] Jaeger tracing configured
- [ ] Alerting rules deployed
- [ ] Load testing completed (10K pages)
- [ ] Failure recovery validated
- [ ] Documentation updated (README, runbooks)
- [ ] Monitoring runbook created

**Post-Phase 6**: System ready for production use at scale 🎉
