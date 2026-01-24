# Web Crawler with Temporal

A production-ready, distributed web crawler built with [Temporal](https://temporal.io/) and Go, featuring ethical crawling practices, job lifecycle tracking, and hexagonal architecture.

## 🌟 Features

### Core Capabilities
- **🤖 Robots.txt Compliance** - RFC 9309 compliant with intelligent caching and user-agent support
- **⚡ Rate Limiting** - Per-domain token bucket algorithm to respect server resources
- **📊 Job Status Tracking** - Real-time visibility into crawl job lifecycle
- **💾 Storage Optimization** - Gzip compression for HTML content
- **🔄 BFS Crawling** - Breadth-first search with configurable depth and deduplication
- **🏗️ Hexagonal Architecture** - Clean separation between business logic and infrastructure

### Ethical Crawling
- Respects `robots.txt` directives by default
- Configurable rate limiting (default: 1 req/sec per domain)
- Proper User-Agent identification
- Intelligent error handling (retries for transient errors only)
- Optional `--ignore-robots` flag for testing (use responsibly!)

### Production Features
- Workflow orchestration via Temporal
- PostgreSQL for metadata storage
- File system storage for HTML content
- Comprehensive error classification (retryable vs non-retryable)
- Activity-level retry policies

## 🏛️ Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                      User/CLI                                │
└───────────────────────┬─────────────────────────────────────┘
                        │
                        ▼
┌─────────────────────────────────────────────────────────────┐
│                   Temporal Server                            │
│  (Workflow Orchestration & Event Sourcing)                  │
└───────────────────────┬─────────────────────────────────────┘
                        │
                        ▼
┌─────────────────────────────────────────────────────────────┐
│                    Worker Process                            │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │             CrawlWorkflow (BFS)                     │    │
│  │  • RegisterJob → UpdateStatus → Crawl → Complete   │    │
│  └────────────────────────────────────────────────────┘    │
│                         │                                    │
│  ┌──────────────────────┴──────────────────────┐           │
│  │            Activities Layer                  │           │
│  │  • Fetch (robots.txt + rate limit + HTTP)   │           │
│  │  • Parse (extract title & links)             │           │
│  │  • Persist (save to DB + file system)        │           │
│  │  • UpdateJobStatus (track lifecycle)         │           │
│  └──────────────────────┬──────────────────────┘           │
└─────────────────────────┼──────────────────────────────────┘
                          │
        ┌─────────────────┴─────────────────┐
        │                                   │
        ▼                                   ▼
┌──────────────────┐              ┌──────────────────┐
│   PostgreSQL     │              │  File System     │
│  (Metadata)      │              │  (HTML Content)  │
│  • Jobs table    │              │  • Compressed    │
│  • Pages table   │              │  • Gzipped       │
└──────────────────┘              └──────────────────┘
```

### Technology Stack

| Component | Technology | Purpose |
|-----------|-----------|---------|
| **Orchestration** | Temporal | Workflow engine, retries, event sourcing |
| **Language** | Go 1.21+ | High performance, concurrency |
| **Database** | PostgreSQL 18 | Job/page metadata |
| **Storage** | File System | HTML content (gzip compressed) |
| **Testing** | testify | Unit & integration tests |
| **Containerization** | Docker Compose | Local development setup |

## 🚀 Quick Start

### Prerequisites

- **Go** 1.21 or higher ([install](https://go.dev/doc/install))
- **Docker** & **Docker Compose** ([install](https://docs.docker.com/get-docker/))
- **Git** ([install](https://git-scm.com/downloads))

### Installation

```bash
# 1. Clone the repository
git clone https://github.com/yourusername/webCrawler.git
cd webCrawler

# 2. Start infrastructure (Temporal + PostgreSQL)
docker-compose up -d

# 3. Wait for services to be ready (~10 seconds)
sleep 10

# 4. Install Go dependencies
go mod download

# 5. Run database migrations
go run cmd/worker/main.go  # Auto-runs migrations on startup
```

### First Crawl

```bash
# Terminal 1: Start the worker
go run cmd/worker/main.go

# Terminal 2: Trigger a crawl job
go run cmd/starter/main.go -url https://example.com -depth 2

# Output:
# Started workflow ID=crawl_job_https://example.com RunID=<uuid>
```

### View Results

**Check Job Status** (PostgreSQL):
```bash
docker exec -it crawler_postgres psql -U crawler_user -d crawler_db \
  -c "SELECT id, seed_url, status FROM jobs ORDER BY created_at DESC LIMIT 5;"
```

**View Crawled Pages**:
```bash
docker exec -it crawler_postgres psql -U crawler_user -d crawler_db \
  -c "SELECT url, title, status_code FROM pages LIMIT 10;"
```

**Temporal UI**: http://localhost:8080

**Stored HTML Content**: `./data/crawled_content/`

## 📖 Usage

### Basic Crawl

```bash
go run cmd/starter/main.go \
  -url https://go.dev \
  -depth 2
```

### Ignore Robots.txt (Testing Only)

```bash
go run cmd/starter/main.go \
  -url https://example.com \
  -depth 1 \
  --ignore-robots

# ⚠️  WARNING: Use responsibly! Only for testing.
```

### CLI Options

| Flag | Default | Description |
|------|---------|-------------|
| `-url` | `https://example.com` | Seed URL to start crawling |
| `-depth` | `2` | Maximum crawl depth |
| `--ignore-robots` | `false` | Skip robots.txt check (testing only) |

## 🧪 Testing

### Run All Tests

```bash
# Unit tests
go test ./test -v

# Specific test suite
go test ./test -v -run TestRobots

# With coverage
go test ./test -cover
```

### Test Suites

- **`robots_test.go`** - Robots.txt compliance (9 tests)
- **`ratelimit_test.go`** - Rate limiting logic (5 tests)
- **`job_status_test.go`** - Job status tracking (3 tests)
- **`storage_compression_test.go`** - Gzip compression (3 tests)

### Integration Tests

```bash
# Requires Docker to be running
go test ./test -v -run TestWorkflowEndToEnd
```

## 🏗️ Project Structure

```
webCrawler/
├── cmd/
│   ├── starter/          # CLI to trigger crawl jobs
│   └── worker/           # Temporal worker process
├── internal/
│   ├── activities/       # Temporal activities (Fetch, Parse, Persist)
│   │   ├── fetch.go      # HTTP fetching with robots.txt check
│   │   ├── parse.go      # HTML parsing
│   │   ├── persist.go    # Storage orchestration
│   │   ├── robots.go     # Robots.txt cache
│   │   └── ratelimit.go  # Per-domain rate limiting
│   ├── workflows/        # Temporal workflows
│   │   └── crawl_workflow.go  # BFS orchestration
│   ├── adapters/         # Infrastructure implementations
│   │   ├── db/           # PostgreSQL adapter
│   │   └── storage/      # File system adapter
│   └── core/
│       ├── model/        # Domain models
│       └── ports/        # Interface definitions (hexagonal)
├── test/                 # All test files
├── docs/                 # Architecture & planning docs
├── migrations/           # Database schema
├── data/                 # Crawled content (gitignored)
└── docker-compose.yml    # Infrastructure setup
```

## 📚 Key Concepts

### Job Lifecycle

```
pending → running → completed
                 ↘ failed
```

1. **pending**: Job created, not yet started
2. **running**: Workflow actively crawling
3. **completed**: All pages crawled successfully
4. **failed**: Critical error occurred

### Robots.txt Flow

```mermaid
graph LR
    A[Fetch Activity] --> B{Check IgnoreRobots?}
    B -->|false| C[Get robots.txt]
    B -->|true| F[Skip Check]
    C --> D{Allowed?}
    D -->|Yes| F[Make HTTP Request]
    D -->|No| E[Return RobotsDisallowed Error]
    F --> G[Continue Crawl]
```

### Error Handling Strategy

| Error Type | Retryable? | Temporal Action |
|------------|------------|-----------------|
| Network timeout | ✅ Yes | Retry with backoff |
| DNS failure | ✅ Yes | Retry with backoff |
| HTTP 5xx | ✅ Yes | Retry up to 3 times |
| HTTP 404 | ❌ No | Mark as non-retryable |
| HTTP 403 | ❌ No | Mark as non-retryable |
| Robots.txt block | ❌ No | Skip URL |
| Invalid URL | ❌ No | Mark as non-retryable |

## 🔧 Configuration

### Rate Limiting

Modify in `internal/activities/ratelimit.go`:

```go
func NewRateLimiter() *RateLimiter {
    return &RateLimiter{
        limiters: make(map[string]*rate.Limiter),
        rate:     rate.Limit(1.0),  // Change to 2.0 for 2 req/sec
        burst:    5,                 // Max burst size
    }
}
```

### Database Connection

Update `docker-compose.yml` or set environment variables:

```yaml
environment:
  POSTGRES_USER: crawler_user
  POSTGRES_PASSWORD: crawler_pass
  POSTGRES_DB: crawler_db
```

### Storage Path

Modify in `cmd/worker/main.go`:

```go
storageAdapter, err := storage.NewFileSystemAdapter("./data/custom_path")
```

## 🐛 Troubleshooting

### Worker not picking up jobs

**Problem**: Started a crawl but nothing happens

**Solution**:
```bash
# Check if worker is running
ps aux | grep worker

# Check Temporal connection
docker logs crawler_temporal

# Restart worker
# Ctrl+C to stop, then:
go run cmd/worker/main.go
```

### Database connection refused

**Problem**: `connection refused` on port 5432

**Solution**:
```bash
# Check if PostgreSQL is running
docker ps | grep postgres

# Restart containers
docker-compose down
docker-compose up -d
```

### Robots.txt blocking everything

**Problem**: All sites return "RobotsDisallowed"

**Solution**:
```bash
# For testing, use --ignore-robots
go run cmd/starter/main.go -url https://example.com --ignore-robots

# Or test with crawler-friendly sites:
go run cmd/starter/main.go -url https://example.com
go run cmd/starter/main.go -url https://httpbin.org/html
```

## 📈 Monitoring

### Temporal UI

Visit http://localhost:8080 to:
- View workflow execution history
- Inspect activity results
- Debug failed workflows
- See retry attempts

### Database Queries

```sql
-- Job success rate
SELECT 
    status,
    COUNT(*) as count,
    ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER(), 2) as percentage
FROM jobs
GROUP BY status;

-- Long-running jobs
SELECT id, seed_url, status, created_at
FROM jobs
WHERE status = 'running'
AND created_at < NOW() - INTERVAL '30 minutes';

-- Most crawled domains
SELECT 
    SUBSTRING(url FROM 'https?://([^/]+)') as domain,
    COUNT(*) as pages_count
FROM pages
GROUP BY domain
ORDER BY pages_count DESC
LIMIT 10;
```

## 🤝 Contributing

We welcome contributions! Here's how to get started:

### Development Workflow

1. **Fork** the repository
2. **Create** a feature branch: `git checkout -b feat/amazing-feature`
3. **Make** your changes
4. **Test** thoroughly: `go test ./test -v`
5. **Commit** with conventional commits: `feat: add xyz`
6. **Push** to your fork: `git push origin feat/amazing-feature`
7. **Open** a Pull Request

### Commit Message Format

We use [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add support for sitemap.xml parsing
fix: handle nil pointer in robots.txt cache
docs: update README with new examples
test: add integration tests for rate limiter
refactor: extract URL validation to helper
```

### Code Style

- Follow [Effective Go](https://go.dev/doc/effective_go) guidelines
- Run `go fmt` before committing
- Add comments for exported functions
- Write tests for new features

### Testing Requirements

- Unit tests for new business logic
- Integration tests for database interactions
- Test coverage should not decrease

## 📝 Documentation

- **[DEVELOPMENT_PLAN.md](docs/DEVELOPMENT_PLAN.md)** - Project roadmap & phases
- **[ARCHITECTURAL_LEARNINGS.md](docs/ARCHITECTURAL_LEARNINGS.md)** - Design decisions & patterns
- **[Phase5_implementation_plan.md](docs/Phase5_implementation_plan.md)** - Detailed Phase 5 specs

## 🗺️ Roadmap

### ✅ Completed (Phase 5)
- [x] Robots.txt compliance (RFC 9309)
- [x] Rate limiting (per-domain)
- [x] Job status tracking
- [x] Error handling & retries
- [x] Storage compression

### 🚧 In Progress (Phase 6)
- [ ] ContinueAsNew for large crawls
- [ ] Observability & metrics (Prometheus)
- [ ] Distributed tracing (Jaeger)

### 📅 Planned (Future)
- [ ] Sitemap.xml support
- [ ] JavaScript rendering (headless browser)
- [ ] Multi-worker deployment
- [ ] S3 storage adapter
- [ ] GraphQL API

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🙏 Acknowledgments

- [Temporal](https://temporal.io/) - Workflow engine
- [temoto/robotstxt](https://github.com/temoto/robotstxt) - Robots.txt parser
- [golang.org/x/time/rate](https://pkg.go.dev/golang.org/x/time/rate) - Rate limiting

## 💬 Support

- **Issues**: [GitHub Issues](https://github.com/yourusername/webCrawler/issues)
- **Discussions**: [GitHub Discussions](https://github.com/yourusername/webCrawler/discussions)
- **Email**: your.email@example.com

---

**Built with ❤️ using Go and Temporal**

*Crawl responsibly. Respect robots.txt. Rate limit appropriately.*
