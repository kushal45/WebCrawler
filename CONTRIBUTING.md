# Contributing to Web Crawler

Thank you for considering contributing to this project! 🎉

## Code of Conduct

This project follows a simple code of conduct: be respectful, constructive, and focused on improving the project.

## How to Contribute

### Reporting Bugs

Before creating a bug report:
1. Check if the bug has already been reported in [Issues](https://github.com/yourusername/webCrawler/issues)
2. Try to reproduce the issue with the latest version
3. Gather as much information as possible

**Bug Report Template:**
```markdown
**Description**: Brief description of the bug

**Steps to Reproduce**:
1. Step 1
2. Step 2
3. ...

**Expected Behavior**: What should happen

**Actual Behavior**: What actually happens

**Environment**:
- OS: [e.g., macOS 13.0, Ubuntu 22.04]
- Go Version: [e.g., 1.21.0]
- Temporal Version: [output of `docker --version`]

**Additional Context**: Screenshots, logs, etc.
```

### Suggesting Features

We welcome feature suggestions! Please:
1. Check if the feature has already been suggested
2. Describe the problem you're trying to solve
3. Explain your proposed solution
4. Consider alternatives

### Pull Request Process

1. **Fork the repository** and create your branch from `main`
   ```bash
   git checkout -b feat/amazing-feature
   ```

2. **Make your changes** following our coding standards (see below)

3. **Write or update tests**
   ```bash
   go test ./test -v
   ```

4. **Run linters**
   ```bash
   golangci-lint run --config .golangci.yml
   ```

5. **Update documentation** if needed (README, code comments)

6. **Commit with conventional commits**
   ```
   feat: add support for sitemap.xml
   fix: handle nil pointer in robots cache
   docs: update setup instructions
   ```

7. **Push to your fork** and submit a pull request

8. **Wait for review** - maintainers will review and provide feedback

## Development Setup

See [README.md](README.md#quick-start) for detailed setup instructions.

### Quick Setup

```bash
# Clone your fork
git clone https://github.com/YOUR_USERNAME/webCrawler.git
cd webCrawler

# Start infrastructure
docker-compose up -d

# Install Go dependencies
go mod download

# Run tests
go test ./test -v

# Start worker
go run cmd/worker/main.go
```

## Coding Standards

### Go Style Guide

Follow [Effective Go](https://go.dev/doc/effective_go) and:

- Use `gofmt` and `goimports` for formatting
- Write clear, self-documenting code
- Add comments for exported functions/types
- Keep functions focused and small (<50 lines preferred)
- Handle errors explicitly (no silent failures)

### Code Organization

```go
// ✅ Good: Clear, documented, handles errors
// FetchURL retrieves the content from the specified URL with rate limiting.
// Returns ErrRobotsDenied if blocked by robots.txt.
func (a *Activities) FetchURL(ctx context.Context, url string) (*Response, error) {
    if err := a.checkRobots(url); err != nil {
        return nil, fmt.Errorf("robots check failed: %w", err)
    }
    // ...
}

// ❌ Bad: No comments, ignores errors
func fetch(u string) *Response {
    resp, _ := http.Get(u)
    return resp
}
```

### Testing Requirements

- Write tests for new features
- Aim for >70% code coverage
- Use table-driven tests where appropriate
- Mock external dependencies (HTTP, database)

**Example Test:**
```go
func TestRobotsCache_CheckAllowed(t *testing.T) {
    tests := []struct {
        name      string
        url       string
        userAgent string
        want      bool
    }{
        {"allowed path", "https://example.com/page", "bot", true},
        {"disallowed path", "https://example.com/admin", "bot", false},
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := cache.CheckAllowed(ctx, tt.url, tt.userAgent)
            assert.NoError(t, err)
            assert.Equal(t, tt.want, got)
        })
    }
}
```

### Commit Message Format

We use [Conventional Commits](https://www.conventionalcommits.org/):

```
<type>[optional scope]: <description>

[optional body]

[optional footer(s)]
```

**Types:**
- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation only
- `style`: Formatting changes
- `refactor`: Code restructuring
- `test`: Adding tests
- `chore`: Maintenance tasks
- `perf`: Performance improvements
- `ci`: CI/CD changes
- `build`: Build system changes

**Examples:**
```
feat(robots): add sitemap.xml support
fix(rate-limit): correct token bucket calculation
docs: update architecture diagrams
test(fetch): add integration tests for HTTP errors
```

## CI/CD Pipeline

All pull requests must pass:

- ✅ **Linting** (golangci-lint)
- ✅ **Unit Tests** (all tests passing)
- ✅ **Code Coverage** (>70%)
- ✅ **Security Scan** (gosec)
- ✅ **Build** (for Linux, macOS, Windows)

The CI pipeline runs automatically on every PR.

## Review Process

1. **Automated Checks**: CI must pass (see above)
2. **Code Review**: At least one maintainer approval required
3. **Discussion**: Address feedback and questions
4. **Approval**: Once approved, maintainer will merge

**Review Timeline:**
- Initial review: within 2-3 days
- Follow-up reviews: within 1-2 days
- Mergergence: after approval and CI passing

## What We Look For

✅ **Good Pull Requests:**
- Focused on a single feature/fix
- Well-tested with good coverage
- Clear commit messages
- Updated documentation
- Passes all CI checks

❌ **Problematic Pull Requests:**
- Multiple unrelated changes
- No tests or failing tests
- Poor code quality or style violations
- Breaking changes without discussion
- Incomplete documentation

## Getting Help

- **Questions**: Open a [Discussion](https://github.com/yourusername/webCrawler/discussions)
- **Bugs**: Open an [Issue](https://github.com/yourusername/webCrawler/issues)
- **PRs**: Comment on your PR if you need help

## Recognition

Contributors will be:
- Listed in README.md
- Mentioned in release notes
- Given credit in commits (`Co-authored-by`)

## License

By contributing, you agree that your contributions will be licensed under the MIT License.

---

**Thank you for contributing! 🙌**
