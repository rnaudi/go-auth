# Bootstrap Workflow

This file describes the fresh-checkout setup path for `go-auth`.

Current state: the first GitHub OAuth slice exists. It builds a `go-auth`
command with `GET /healthz`, GitHub OAuth start and callback routes, SQLite
schema migrations, and HTTP integration tests with a fake GitHub provider.

## Required Tools

Expected tools:

- Go
- `gofmt`
- a C compiler for `github.com/mattn/go-sqlite3`
- system SQLite headers and library for `-tags libsqlite3`
- `jj` for version control
- Beads (`bd`) for issue tracking when tracking is needed

`forge.bootstrap.toml` records these expected tools.

## Setup

For documentation/spec work, start with:

```bash
sed -n '1,220p' AGENTS.md
sed -n '1,220p' docs/development.md
sed -n '1,220p' docs/spec/01-introduction.md
```

For code work, verify the local Go toolchain:

```bash
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Runtime Configuration

Current runtime configuration:

- `GO_AUTH_ADDR`: optional HTTP listen address, default `:8080`
- `GO_AUTH_DATABASE_PATH`: SQLite database path
- `GO_AUTH_PUBLIC_ORIGIN`: public service origin
- `GO_AUTH_GITHUB_CLIENT_ID`: GitHub OAuth app client ID
- `GO_AUTH_GITHUB_CLIENT_SECRET`: GitHub OAuth app client secret
- `GO_AUTH_ENCRYPTION_KEY`: base64-encoded 32-byte key
- `GO_AUTH_COOKIE_SECURE`: optional boolean, default `true`

No secret values belong in this repository.

## Verification

For documentation-only changes:

- review changed docs against `docs/documentation.md`
- verify status fields do not claim implementation prematurely
- verify no real secrets, bearer tokens, signing keys, password material, or
  protected data were added

For code changes:

- `gofmt -w cmd internal`
- `go test -mod=vendor -tags libsqlite3 ./...`
- `go vet -mod=vendor -tags libsqlite3 ./...`
- `go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth`

## Agent Behavior

Agents should be able to:

- detect missing tools
- report missing credentials by environment-variable name only
- avoid claiming build/test/run commands exist before they do
- avoid destructive environment changes unless explicitly approved

## Keep It Boring

Bootstrap should install and verify the toolchain. It should not hide complex
business logic, deploy production by default, or become a private framework.
