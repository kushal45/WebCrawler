# High Level Architecture: Modular Web Crawler (Local MVP)

## 1. Executive Summary
This document outlines the architecture for the **MVP (Minimum Viable Product)** of the Web Crawler. The primary goal is to run a fully functional, orchestrated crawling engine locally on a developer machine (Mac), while maintaining strict **modularity**. This ensures that components (storage, database, queuing) can be swapped for scalable cloud-native solutions in the future without rewriting the core logic.

**Core Objectives:**
*   **Local Execution**: Easy setup on a single machine (Docker compose or native binary).
*   **Orchestration**: Usage of **Temporal** to manage crawl lifecycle and retries.
*   **Modularity**: "Ports and Adapters" architecture to decouple business logic from infrastructure.

## 2. Technology Stack (MVP)

### 2.1 Core Services
*   **Language**: **Go (Golang)**
    *   *Why*: Performance, Temporal SDK support, and strict strong typing for defining clean interfaces.
*   **Orchestration**: **Temporal (Local Dev Server)**
    *   *Why*: Provides the same workflow guarantees as production. Easy to run via `temporal server start-dev`.

### 2.2 Data Layer (Local Adaptation)
*   **Metadata & State**: **PostgreSQL** (Docker container)
    *   *Why*: Easy to run locally, relational model simplifies querying for an MVP. Replaces Cassandra/ScyllaDB.
*   **Content Store**: **Local Filesystem**
    *   *Why*: Store HTML/PDFs in a local directory (e.g., `./crawled_data`). Replaces S3.
*   **Rate Limiting**: **In-Memory / Redis (Optional)**
    *   *Why*: Examples will use a simple Token Bucket in memory or a single Redis instance if strict persistence is needed.

## 3. High-Level Modular Design
We follow a **Hexagonal / Clean Architecture** approach to ensure upgradability.

```mermaid
graph TD
    User[CLI / API] -.->|Trigger| TemporalCluster[Temporal Cluster]

    subgraph "Hexagonal Application (Worker)"
        direction TB
        
        subgraph "Core Domain (Pure Go)"
            Model[Models<br/>(types.go)]
            Ports["<< Ports >><br/>StorageService<br/>MetadataService"]
            BusinessLogic[Workflows & Activities]
            
            BusinessLogic --> Model
            BusinessLogic --> Ports
        end
        
        subgraph "Adapters (Infrastructure)"
            PostgresAdapter[PostgresAdapter<br/>(postgres_adapter.go)] -- implements --> Ports
            FSAdapter[FileSystemAdapter<br/>(filesystem.go)] -- implements --> Ports
        end
    end
    
    TemporalCluster <-->|gRPC| BusinessLogic
    
    PostgresAdapter -->|SQL| DB[(PostgreSQL)]
    FSAdapter -->|I/O| Disk[Local Disk /data]
```

## 4. Workflows & Activities

### 4.1 `CrawlWorkflow`
The orchestrator that manages the state of a crawl job.
*   **State**: Keeps track of `Depth`, `PagesVisited`, and `CurrentFrontier`.
*   **Steps**:
    1.  **Validate**: Input URL.
    2.  **Breadth-First Search (BFS) Loop**:
        *   Take batch of URLs from Frontier.
        *   Execute `ProcessBatch` (Activity) in parallel.
        *   Update Frontier with new links.
        *   Check `MaxDepth` or `MaxPages` limits.

### 4.2 Activities
1.  **`FetchAndProcessActivity`**:
    *   Designed to be self-contained for the MVP to reduce IO hops.
    *   **Logic**:
        *   `GET` URL.
        *   `Save` (via Storage Interface).
        *   `Parse` (Extract Links).
        *   `Return` {NewLinks, Metadata}.
    *   *Note*: In a scaled version, this would be split into `Fetch` -> `Queue` -> `Parse` activites.

## 5. Data Model (MVP - Relational)

### 5.1 Tables (Postgres)
*   **`jobs`**: Tracks overall crawl jobs.
    *   `id` (UUID), `status`, `seed_url`, `created_at`.
*   **`pages`**: The "Visited" dataset.
    *   `url_hash` (PK), `url`, `job_id`, `status_code`, `local_path`, `links_found_count`.

## 6. Development Workflow
1.  **Prerequisites**:
    *   Go 1.21+
    *   Docker (for Postgres + Temporal).
2.  **Execution**:
    *   `make up`: Starts Postgres + Temporal.
    *   `go run cmd/worker/main.go`: Starts the worker.
    *   `go run cmd/starter/main.go`: Triggers a crawl.

## 7. Future Migration Path
When moving to production/cloud:
1.  **Storage**: Create `S3StorageProvider` implementing `StorageInterface`. Update config to use S3.
2.  **Database**: Create `ScyllaProvider` implementing `MetadataInterface`. Update config.
3.  **No Code Logic Changes**: The use of Interfaces protects the core workflow logic.
