# CI Workflow

This workflow records the project's quality checks.

Current state: the first GitHub OAuth slice exists. CI should run the Go
checks below plus documentation review for changed docs.

The Go checks require cgo, a C compiler, and system SQLite headers/library
because the SQLite driver is `github.com/mattn/go-sqlite3` built with
`-tags libsqlite3`.

## Green Main

The preferred invariant is:

```text
main only advances to commits whose required checks are known to pass
```

Use a merge queue, protected branch, or project-specific equivalent when the
team needs one. Do not make humans repeatedly reconcile stale CI by hand.

## Current Required Checks

GitHub Actions runs these checks in `.github/workflows/ci.yml`.

For Go changes:

```bash
gofmt -l cmd internal
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

The `gofmt -l` command should print no files.

For documentation-only work:

- review changed docs against `docs/documentation.md`
- verify specs and ADRs have accurate status
- verify docs do not claim unimplemented auth behavior exists

## Tidy Checks

Use tidy checks for mechanical rules that are easier to automate than remember:

- no generated drift
- no forbidden large files
- no stale placeholders in curated docs
- no unsupported dependency versions
- no checked-in secret-looking fixtures

## Dependency Automation

Avoid alert and PR noise.

Prefer targeted checks that identify real risk:

- vulnerability checks filtered to reachable or relevant dependencies when the
  ecosystem supports it
- scheduled latest-dependency test runs
- explicit review before dependency upgrades are committed
- project-specific validation before production rollout
