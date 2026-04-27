# Development Guide

This project is `go-auth`, an early Go authentication product.

Current state: the first neutral Go slice exists. It provides a `go-auth`
command, runtime address configuration, HTTP server wiring, `GET /healthz`, and
SQLite schema migrations. OAuth, tokens, cookies, and GitHub integration are
still governed by the specs and design docs and should not be implemented
before their blocking decisions are approved.

## Toolchain

Required tools:

- Go
- `gofmt`
- a C compiler for `github.com/mattn/go-sqlite3`
- system SQLite headers and library for `-tags libsqlite3`
- `jj` for version control
- Beads (`bd`) for issue tracking

`forge.bootstrap.toml` records these expected tools.

Dependencies are vendored. Use `-mod=vendor` for normal local and CI checks so
builds do not fetch modules implicitly.

SQLite builds use `-tags libsqlite3`. The large bundled SQLite amalgamation
from `go-sqlite3` is intentionally ignored, so local and CI environments need a
system SQLite library and headers.

## Build

```bash
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Test

```bash
go test -mod=vendor -tags libsqlite3 ./...
```

## Vet

```bash
go vet -mod=vendor -tags libsqlite3 ./...
```

## Format

```bash
gofmt -w cmd internal
```

## Fast Feedback Loop

Useful feedback loop for documentation and code shape:

```bash
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Run Locally

```bash
GO_AUTH_ADDR=:8080 go run ./cmd/go-auth
```

Then call:

```bash
curl -i http://localhost:8080/healthz
```

Only `GET /healthz` is implemented. Auth routes remain spec and design work.

## Mechanical Quality Gate

For documentation-only changes:

- review changed docs against `docs/documentation.md`
- check that specs and ADRs do not claim implementation status prematurely
- check for stale commands or package paths that do not exist

For current Go changes:

- `gofmt -w cmd internal`
- `go test -mod=vendor -tags libsqlite3 ./...`
- `go vet -mod=vendor -tags libsqlite3 ./...`
- `go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth`

## Guide Quality Gate

Mechanical checks are necessary but not enough. Before returning work as ready
for human approval, review, or commit, apply the relevant repo guides:

- Go code changes: `docs/go.md`
- test changes or test gaps: `docs/testing.md`
- docs and comments: `docs/documentation.md`
- implementation review: `docs/process/code-review.md`
- spec or ADR changes: `docs/process/planning.md#reviewing-specs-and-adrs`
- signing keys, tokens, credentials, auth behavior, or protected-data changes:
  `docs/security.md`

The handoff should mention which gates ran and any gate that was skipped or
could not run.

## Testing Strategy

See `docs/testing.md` for the intended testing style.

Project-specific expectations before auth implementation:

- tests must be designed from the approved spec
- tests must not require real secrets, production data, or external services
- auth behavior should be covered through package or handler boundaries once
  those boundaries are approved
- every change that affects public behavior should trace back to a spec update

## Coding Conventions

See `docs/go.md` for Go style.

Do not treat suggested package names in style docs as authorization to implement
them. Package boundaries should follow the approved spec and any approved ADR.

## Environment

Auth runtime environment variables are not finalized yet.

Specs may name proposed secret variables, but no production or local secret
values belong in this repository.

Current non-secret variables:

- `GO_AUTH_ADDR`: optional HTTP listen address, default `:8080`

Persistence runtime configuration is not wired into service startup yet.
SQLite is available through `internal/storage/sqlite` for implementation and
tests.

## Workflow

Use `jj` for version control and Beads (`bd`) for issue tracking. The
repository keeps the concrete adapter in `workflows/jj-bd.md`.

Follow the repository lifecycle:

```text
understand -> plan/design -> approve -> implement -> review -> commit
```

See also:

- `workflows/bootstrap.md` for fresh-checkout setup
- `workflows/ci.md` for quality-gate policy
- `docs/go.md` for Go style
- `docs/testing.md` for testing style
- `docs/documentation.md` for prose and code-comment style
- `docs/security.md` for secret-handling rules

## Troubleshooting

Add concrete setup failures here as they are discovered. Keep secret examples to
names only and never include secret values.
