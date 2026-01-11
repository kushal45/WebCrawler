# Architectural Learnings & Decisions
> **Status**: Living Document
> **Audience**: New Engineers / Maintainers
> **Goal**: Explain *Why* the system is built this way.

## 1. The "Job Registration" Pattern
**Context**: In Phase 3, we encountered a Foreign Key violation when saving pages.
*   **The Problem**: We triggered the workflow with a generated `JobID`, but the database had no record of this Job. When the `PersistActivity` tried to save a Page (which references `JobID`), Postgres strictly rejected it.
*   **The Fix**: We introduced a `RegisterJob` activity as the **Step 0** of `CrawlWorkflow`.
*   **Rule**: The Workflow is the Source of Truth for execution flow, but the Database is the Source of Truth for entity existence. Always sync state to DB *before* attempting child operations.

## 2. Hexagonal Architecture (Ports & Adapters)
**Context**: We use `internal/core/ports` interfaces.
*   **Why?**: Notice that `internal/workflows` DOES NOT import `internal/adapters`. It only imports `activities`. The `activities` package imports `ports`.
*   **Benefit**: We verified this in Phase 3 when we swapped the real `PostgresAdapter` into the `NewActivities` constructor. If we wanted to switch to Cassandra later, we just write `CassandraAdapter` and inject it in `cmd/worker/main.go`. No business logic changes needed.

## 3. Workflow Determinism
**Context**: Temporal Workflows must be deterministic.
*   **Gotchak**: We cannot use `time.Now()` or `uuid.New()` inside the Workflow code directly.
*   **Solution**: Pass these values as *Inputs* to the workflow (like we did with `CrawlJob` containing the ID and timestamp) OR use `workflow.SideEffect` (though keep it simple for now).
*   **Current State**: Use `workflow.Now(ctx)` if needed inside the workflow logic.

## 4. Error Handling Strategy
*   **Activities**: Return `error` to trigger Temporal's automatic retry policy (default: exponential backoff).
*   **Fatal Errors**: If an error is non-recoverable (e.g., "Invalid URL"), wrap it in `temporal.NewNonRetryableApplicationError`.

## 5. Next Steps: Recursive Crawling (Phase 4)
We are moving from "Single Step" to "Orchard".
*   **Challenge**: Infinite Loops (A -> B -> A).
*   **Solution**: We must implement a **Deduplication Check** (Bloom Filter or DB Check) *before* scheduling a new activity/child workflow.

## 6. Phase 4 Learnings: Recursion & End-to-End Flow

### Complete Workflow Execution Flow

#### 1. Workflow Initialization
**Entry Point**: `cmd/starter/main.go`
```go
job := &model.CrawlJob{
    ID:        randomID,  // UUID generated per run
    SeedURL:   url,
    MaxDepth:  depth,
    Status:    "pending",
}
c.ExecuteWorkflow(ctx, options, workflows.CrawlWorkflow, job)
```

#### 2. Workflow Orchestration (`internal/workflows/crawl_workflow.go`)

**Step 1: Job Registration**
```go
err := workflow.ExecuteActivity(ctx, activity_instance.RegisterJob, *job).Get(ctx, nil)
```
- Calls `RegisterJob` activity ([persist.go:50-55](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/persist.go#L50-L55))
- Inserts job record into `jobs` table with `ON CONFLICT DO UPDATE`
- **Critical**: Must execute BEFORE any `Persist` calls to satisfy FK constraint

**Step 2: BFS Loop Initialization**
```go
queue := []QueueItem{{URL: job.SeedURL, Depth: 0}}
visited := make(map[string]bool)
```
- Queue stores `{URL, Depth}` pairs for breadth-first traversal
- `visited` map provides O(1) local deduplication

**Step 3: Iterative BFS Processing**
```go
for len(queue) > 0 {
    currentURL := queue[0].URL
    currentDepth := queue[0].Depth
    queue = queue[1:]  // Dequeue
    
    // Tier 1: Local dedup
    if visited[currentURL] { continue }
    visited[currentURL] = true
    
    // Tier 2: Global dedup
    var isVisitedGlobal bool
    err = workflow.ExecuteActivity(ctx, activity_instance.CheckVisited, currentURL).Get(ctx, &isVisitedGlobal)
    if isVisitedGlobal { continue }
    
    // Fetch → Parse → Persist
    // ... (see below)
    
    // Enqueue discovered links
    if currentDepth < job.MaxDepth {
        for _, link := range parseOutput.Links {
            if !visited[link] {
                queue = append(queue, QueueItem{URL: link, Depth: currentDepth + 1})
            }
        }
    }
}
```

#### 3. Activity Execution Chain

**Activity 1: Fetch** ([fetch.go:14-75](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/fetch.go))
```go
var fetchOutput FetchOutput
err = workflow.ExecuteActivity(ctx, activity_instance.Fetch, FetchInput{URL: currentURL}).Get(ctx, &fetchOutput)
```
- Makes HTTP GET request with 30s timeout
- Returns `{Body, StatusCode, Error}`
- Skips non-200 responses

**Activity 2: Parse** ([parse.go:18-95](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/parse.go))
```go
var parseOutput ParseOutput
err = workflow.ExecuteActivity(ctx, activity_instance.Parse, ParseInput{
    URL: currentURL,
    Body: fetchOutput.Body,
}).Get(ctx, &parseOutput)
```
- Extracts title using `golang.org/x/net/html`
- Finds all `<a href>` links
- Resolves relative URLs to absolute
- **Filters internal links**: Strips `www.` prefix and compares hosts
- Returns `{Title, Links}`

**Activity 3: Persist** ([persist.go:20-47](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/persist.go))
```go
err = workflow.ExecuteActivity(ctx, activity_instance.Persist, PersistInput{
    JobID:      job.ID,
    URL:        currentURL,
    Body:       fetchOutput.Body,
    Title:      parseOutput.Title,
    StatusCode: fetchOutput.StatusCode,
    Links:      parseOutput.Links,
}).Get(ctx, nil)
```
- Saves HTML to filesystem ([filesystem.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/adapters/storage/filesystem.go))
- Inserts metadata into `pages` table ([postgres_adapter.go:69-92](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/adapters/db/postgres_adapter.go#L69-L92))
- Uses `ON CONFLICT DO NOTHING` for idempotency

#### 4. Database Schema ([migrations/001_initial_schema.sql](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/migrations/001_initial_schema.sql))

```sql
CREATE TABLE jobs (
    id UUID PRIMARY KEY,
    seed_url TEXT NOT NULL,
    max_depth INTEGER NOT NULL,
    status TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE pages (
    url_hash TEXT PRIMARY KEY,  -- SHA256 of normalized URL
    url TEXT NOT NULL,
    job_id UUID NOT NULL REFERENCES jobs(id),  -- FK constraint
    status_code INTEGER,
    title TEXT,
    local_path TEXT,
    links_count INTEGER,
    crawled_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```

**Key Design Decisions**:
- `url_hash` as PK for fast lookups and deduplication
- FK constraint ensures job exists before pages are saved
- `ON CONFLICT` clauses provide idempotency

### Architectural Patterns

#### 1. Iterative BFS over Recursion
**Why**: Temporal workflows are deterministic and bounded. Recursive calls would create nested executions, hitting event history limits.

**Implementation**:
- Explicit queue management in workflow scope
- `QueueItem{URL, Depth}` struct for depth tracking
- Loop continues until queue is empty

#### 2. Tiered Deduplication Strategy

**Tier 1: In-Memory (`visited` map)**
- O(1) lookups within single workflow run
- Prevents redundant activity executions
- Resets on workflow restart

**Tier 2: Database (`CheckVisited` activity)**
- Persistent across workflow runs
- Prevents re-crawling URLs if workflow fails/restarts
- Uses `url_hash` index for fast lookups

**Flow**:
```go
if visited[url] { continue }           // Tier 1
visited[url] = true

if CheckVisited(url) { continue }      // Tier 2
// Process URL...
```

#### 3. Type-Safe Activity Mocking
**Problem**: Temporal panics if activity name strings don't match registered names.

**Solution**: Use function references in tests ([recursion_test.go](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/test/recursion_test.go)):
```go
// ✅ Correct: Type-safe
env.OnActivity(a.Fetch, mock.Anything).Return(...)

// ❌ Wrong: Runtime panic if name mismatches
env.OnActivity("Fetch", mock.Anything).Return(...)
```

### Critical Debugging Insights (Phase 4)

#### Issue 1: Stale Database Entries
**Symptom**: `CheckVisited` returned `true` for seed URL, causing 0 pages visited.

**Root Cause**: Previous test runs left entries in `pages` table.

**Logs**:
```
INFO Skipping already visited URL (Global) [URL https://go.dev]
INFO CrawlWorkflow Completed [PagesVisited 0]
```

**Solution**: Truncate tables between test runs.

#### Issue 2: Missing `RegisterJob` Activity
**Symptom**: FK constraint error when `Persist` tried to save pages.

**Error**:
```
ERROR: insert or update on table "pages" violates foreign key constraint "pages_job_id_fkey"
```

**Root Cause**: Worker was running **old code** without `RegisterJob` step. Temporal workers cache workflow definitions.

**Temporal UI Evidence**:
- Event History showed: `WorkflowExecutionStarted` → `Fetch` → `Parse` → `Persist` (FAIL)
- No `RegisterJob` activity in history

**Solution**: Restart worker after code changes to force reload.

**Lesson**: Always verify Temporal UI event history when debugging. Missing activities indicate worker/code sync issues.

#### Issue 3: Domain Filtering Edge Case
**Problem**: `go.dev` and `www.go.dev` were treated as different domains, breaking internal link following.

**Solution** ([parse.go:60-64](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/internal/activities/parse.go#L60-L64)):
```go
func stripWWW(host string) string {
    return strings.TrimPrefix(host, "www.")
}

if stripWWW(resolved.Host) == stripWWW(base.Host) {
    internalLinks = append(internalLinks, link)
}
```

### Worker Logging Configuration

**Challenge**: Temporal's default logger doesn't pipe workflow logs to stdout.

**Solution**: Implement custom logger adapter ([cmd/worker/main.go:15-31](file:///Users/kushalbhattacharya/Documents/PersonalProjects/webCrawler/cmd/worker/main.go#L15-L31)):
```go
type StdLogAdapter struct {
    logger *log.Logger
}

func (l *StdLogAdapter) Debug(msg string, keyvals ...interface{}) {
    l.logger.Println("DEBUG", msg, keyvals)
}
// ... Info, Warn, Error

c, err := client.Dial(client.Options{
    Logger: &StdLogAdapter{logger: log.Default()},
})
```

**Result**: `logger.Info()` calls from workflow now appear in `worker.log`.

### Performance Considerations

1. **Activity Retry Overhead**: Each `CheckVisited` call is a separate activity execution. For high-volume crawls, consider batching.
2. **Queue Memory**: In-memory queue grows with discovered links. For large crawls, use `ContinueAsNew` (Phase 5).
3. **Database Contention**: URL hash index is critical for `CheckVisited` performance at scale.
