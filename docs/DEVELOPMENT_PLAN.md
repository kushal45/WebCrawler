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

*   [ ] **5.1 Robots.txt**
    *   Add a pre-check Activity: `RobotsCheckActivity`.
*   [ ] **5.2 Rate Limiting**
    *   Implement basic Token Bucket within the Worker or use `workflow.Sleep` constraints.
*   [ ] **5.3 Error Handling**
    *   Handle `301 Redirects`.
    *   Handle `429 Too Many Requests` with backoff.

## Phase 6: Post-MVP Polish (Future)
*   [ ] **6.1 Dashboard**: Simple HTMX UI to view current jobs.
*   [ ] **6.2 S3 Migration**: Swap FileSystemAdapter for AWS S3.
*   [ ] **6.3 Distributed Workers**: Dockerize the worker to run multiple instances.
