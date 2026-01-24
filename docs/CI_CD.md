# CI/CD Pipeline Documentation

## Overview

This project uses GitHub Actions for comprehensive CI/CD automation, ensuring code quality, security, and reliability for both AI and human-generated code.

## Workflows

### 1. CI Workflow (`.github/workflows/ci.yml`)

**Triggers**: Push to `main`/`develop`, Pull Requests

**Jobs**:
- **Lint** - Code quality checks with golangci-lint
- **Test** - Unit tests with PostgreSQL and Temporal services
- **Security** - Gosec security scanning with SARIF upload
- **Dependency Review** - Check dependencies for vulnerabilities
- **Build** - Multi-platform build verification (Linux, macOS)
- **Coverage** - Generate and archive coverage reports

**Status Checks**: All jobs must pass before merge

### 2. Release Workflow (`.github/workflows/release.yml`)

**Triggers**: Git tags (`v*.*.*`)

**Features**:
- Multi-platform binary builds (Linux, macOS, Windows for AMD64/ARM64)
- Automatic changelog generation from commits
- GitHub Release creation with binaries
- Docker image build and push to GitHub Container Registry

**Example Release**:
```bash
git tag v1.0.0
git push origin v1.0.0
# Automated release created with binaries
```

### 3. Code Quality Workflow (`.github/workflows/code-quality.yml`)

**Triggers**: Pull Requests

**Checks**:
- **ReviewDog** - Inline code review comments
- **TODO Check** - Track new TODOs/FIXMEs
- **Commit Lint** - Validate conventional commits format
- **Coverage Check** - Enforce minimum 70% coverage
- **Go Mod Tidy** - Ensure dependencies are clean

## Linter Configuration

**File**: `.golangci.yml`

**Enabled Linters** (25 total):
- Code Quality: gofmt, goimports, govet, errcheck, staticcheck
- Style: revive, stylecheck, gosimple, misspell
- Bugs: bodyclose, noctx, rowserrcheck, sqlclosecheck
- Security: gosec
- Performance: prealloc
- Complexity: gocyclo, dupl, funlen, gocognit

**Settings**:
- Max cyclomatic complexity: 15
- Max function length: 100 lines
- Cognitive complexity: 20
- Duplication threshold: 100 tokens

## Code Quality Standards

### Required for PR Approval

1. ✅ All linter checks pass
2. ✅ All tests pass (unit + integration)
3. ✅ Code coverage ≥ 70%
4. ✅ No security vulnerabilities
5. ✅ Build succeeds on all platforms
6. ✅ Commit messages follow conventional commits
7. ✅ Go modules are tidy

### Automatic Enforcement

**Branch Protection** (recommended settings):
```yaml
Protect main branch:
  - Require pull request reviews (1 approver)
  - Require status checks to pass
    ✓ Lint
    ✓ Test
    ✓ Security
    ✓ Build
  - Require conversation resolution
  - Require linear history
  - Include administrators
```

## Local Development Checks

Before pushing, run these locally:

```bash
# Run linter
golangci-lint run --config .golangci.yml

# Run tests with coverage
go test ./test -v -cover

# Check go mod
go mod tidy
git status go.mod go.sum

# Run security scan
gosec ./...

# Test build
go build -o bin/worker ./cmd/worker
go build -o bin/starter ./cmd/starter
```

## IDE Integration

### VS Code

Install extensions:
- **Go** (golang.go)
- **golangci-lint** (golangci-lint.golangci-lint-action)

Add to `.vscode/settings.json`:
```json
{
  "go.lintTool": "golangci-lint",
  "go.lintFlags": ["--config=.golangci.yml"],
  "go.formatTool": "goimports",
  "editor.formatOnSave": true,
  "go.testFlags": ["-v", "-race"]
}
```

### GoLand/IntelliJ

1. Settings → Tools → File Watchers → Add golangci-lint
2. Settings → Editor → Code Style → Go → Set from: gofmt
3. Settings → Tools → External Tools → Add gosec

## Security Scanning

### Gosec

Scans for common security issues:
- SQL injection
- Path traversal
- Weak crypto
- Unsafe type assertions
- Error handling issues

Results uploaded to GitHub Security tab (SARIF format)

### Dependency Review

Automatic on PRs - checks for:
- Known vulnerabilities in dependencies
- License compliance issues
- Dependency version changes

## Coverage Requirements

- **Minimum**: 70% overall coverage
- **Recommended**: 80%+ for critical paths
- **Exemptions**: Test files excluded from complexity checks

**View Coverage Locally**:
```bash
go test ./test -coverprofile=coverage.out
go tool cover -html=coverage.out
```

## Release Process

### Creating a Release

1. **Update version** in code if applicable
2. **Commit changes**: `git commit -m "chore: prepare v1.0.0"`
3. **Create tag**: `git tag v1.0.0`
4. **Push tag**: `git push origin v1.0.0`
5. **Automated**: Workflow builds binaries and creates GitHub Release

### Release Artifacts

- `worker-linux-amd64` / `starter-linux-amd64`
- `worker-linux-arm64` / `starter-linux-arm64`
- `worker-darwin-amd64` / `starter-darwin-amd64`
- `worker-darwin-arm64` / `starter-darwin-arm64`
- `worker-windows-amd64.exe` / `starter-windows-amd64.exe`
- Docker image: `ghcr.io/username/webcrawler:v1.0.0`

## Troubleshooting

### CI Failures

**Lint failures**:
```bash
# Run locally to see issues
golangci-lint run --config .golangci.yml

# Auto-fix some issues
golangci-lint run --fix
```

**Test failures**:
```bash
# Run tests with verbose output
go test ./test -v

# Run specific test
go test ./test -v -run TestRobots
```

**Coverage below threshold**:
```bash
# Identify untested code
go test ./test -coverprofile=coverage.out
go tool cover -func=coverage.out | grep -E '^[^t]' | grep -v 100.0%
```

**Build failures**:
```bash
# Test cross-compilation locally
GOOS=linux GOARCH=amd64 go build ./cmd/worker
GOOS=darwin GOARCH=arm64 go build ./cmd/starter
```

### Dependency Issues

```bash
# Update all dependencies
go get -u ./...
go mod tidy

# Check for vulnerabilities
go list -json -m all | docker run --rm -i sonatypecommunity/nancy:latest sleuth
```

## Best Practices

1. **Commit Often**: Small, focused commits pass CI faster
2. **Run Locally**: Test before pushing to save CI time
3. **Fix Lints**: Don't ignore linter warnings
4. **Write Tests**: Maintain/improve coverage with new code
5. **Conventional Commits**: Makes changelog generation automatic
6. **Review Dependabot**: Keep dependencies updated

## Metrics & Monitoring

### CI Dashboard

View at: `https://github.com/username/webCrawler/actions`

**Metrics to track**:
- Build success rate
- Average build time
- Test pass rate
- Coverage trends
- Security issues discovered

### Code Quality Trends

- Linter issues over time
- Cyclomatic complexity trends
- Code duplication percentage
- Test coverage by module

---

**Maintained by**: Project Maintainers
**Last Updated**: 2026-01-25
