# Development Guide & Architectural Standards

## 1. Core Architecture: Hexagonal (Ports & Adapters)
**Goal**: Decoupling. Core logic must not know about Postgres or S3.

### Rules
*   **Dependency Rule**: `core` -> `adapters`. Never the reverse.
*   **Interfaces**: Define dependencies in `internal/core/ports`.
*   **Dependency Injection**: Pass specific adapters (e.g., `NewPostgresAdapter`) into Workflow/Service constructors.

## 2. Technology Constraints (MVP)
*   **Storage**: Local Filesystem (`./data`).
*   **DB**: PostgreSQL (Docker). Raw SQL via `pgx` or `database/sql`.
*   **Config**: Environment Variables only.

## 3. Temporal Implementation Standards (CRITICAL)
To avoid non-deterministic errors and ensure reliability:

### 3.1 Workflow Rules (Determinism)
*   **NO Global State**: Workflows can be evicted and replayed. Do not use global variables.
*   **NO Native Time**: Use `workflow.Now(ctx)` instead of `time.Now()`.
*   **NO Native Sleep**: Use `workflow.Sleep(ctx, duration)`.
*   **NO Goroutines**: Use `workflow.Go(ctx, func(ctx workflow.Context) { ... })`.
*   **NO Randomness**: Use `workflow.SideEffect` if you absolutely need a random UUID, or generate it in an Activity.
*   **Versioning**: All changes to Workflow Logic that affect the history (e.g., adding/removing steps) MUST use `workflow.GetVersion`.

### 3.2 Activity Rules
*   **Idempotency**: Activities *will* retry on failure. Ensure `SaveToDB` handles "Duplicate Key" errors gracefully (e.g., `ON CONFLICT DO NOTHING`).
*   **Context Propagation**: Always pass `ctx` to DB/Network calls to respect timeouts.
*   **Heartbeating**: Long-running activities (e.g., "Download Large File") MUST `activity.RecordHeartbeat` to verify liveness.

### 3.3 Data Passing
*   **Structs**: Use strict structs (defined in `internal/core/model`) for Activity Inputs/Outputs.
*   **JSON Safe**: Ensure all data passed to Activities is serializable.

## 4. Go Coding Standards
*   **Clean Comments**: Document *Why*, not *What*. (e.g., "Mutex used to prevent race on map write" vs "Lock the mutex"), dont add obvious redundant comments.
*   **Error Wrapping**: `fmt.Errorf("fetching url %s: %w", url, err)`.
*   **Project Layout**:
    *   `/internal/core`: Pure components (Models, Interfaces).
    *   `/internal/adapters`: Dirty components (DB, FileSystem).
    *   `/internal/workflows`: Orchestration logic.
    *   `/internal/activities`: Business steps.
*  **Avoid Global Variables**: Workflows can be evicted and replayed. Do not use global variables.

