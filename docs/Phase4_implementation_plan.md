# Phase 4 Plan: Orchard & Recursion

We are transforming the "Single Step" workflow into a "Recursive Engine".

## 1. Technical Strategy: Iterative BFS (Breadth-First Search)

Instead of using Child Workflows (which can explode the history size if not careful), we will use an **Audit Queue Pattern** inside a single Workflow for the MVP.
*   **Why**: Easier to manage state (visited set) in one place initially.
*   **Correction**: A single workflow has a history size limit (50K events). For a "Real" crawler, we need `ContinueAsNew`. We will implement `ContinueAsNew` in this phase to handle the loop.

## 2. Updated Workflow Logic (`CrawlWorkflow`)

The `CrawlWorkflow` signature changes slightly. It effectively becomes the "Worker Loop".

```go
type CrawlState struct {
    Queue       []string // URLs to visit
    Visited     map[string]bool
    Depth       int
}

func CrawlWorkflow(ctx workflow.Context, input CrawlJob) error {
    // 1. Init State
    queue := []string{input.SeedURL}
    visited := make(map[string]bool)
    
    // 2. Loop until Queue empty OR MaxPages reached
    for len(queue) > 0 {
        // Pop URL
        currentURL := queue[0]
        queue = queue[1:]

        if visited[currentURL] { continue }
        
        // 3. Execution
        // A. Check DB Visited (Double check for persistence)
        // B. Fetch & Parse (Activity)
        // C. Persist (Activity)
        
        // 4. Update State
        visited[currentURL] = true
        queue = append(queue, newLinks...)

        // 5. ContinueAsNew Check
        if historySize > threshold {
            return workflow.NewContinueAsNewError(ctx, CrawlWorkflow, currentInput)
        }
    }
}
```

## 3. Activities Updates
*   **New Activity**: `CheckVisitedActivity(URL)` -> `bool` (Queries DB).
    *   *Why*: The workflow memory is ephemeral if the worker crashes (Temporal recovers it, but it's good to check the persistent store too).
*   **Modification**: `ParseActivity` needs to return specific filtered links (same domain).

## 4. Implementation Steps
1.  **Modify Activities**: Add `CheckVisited`.
2.  **Refactor Workflow**: Implement the Loop + Queue logic.
3.  **Test**: Verified against a small local site or controlled mock.
