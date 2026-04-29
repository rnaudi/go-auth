# Development Guide

This project is `go-auth`, an early Go authentication product.

Current state: the first GitHub OAuth slice exists. It provides a `go-auth`
command, runtime auth configuration, HTTP server wiring, `GET /healthz`,
`GET /readyz`, GitHub login and callback routes, SQLite schema migrations,
encrypted PKCE verifier storage, local user/account upsert, and browser
credential cookie issuance. Refresh-token rotation, replay revocation, browser
logout, lifecycle cleanup, session-event inspection, and user-session operator
revocation are implemented. Opaque access-token validation exists as an
in-process auth service boundary and as a first-party HTTP validation endpoint
when `GO_AUTH_SERVICE_TOKEN` is configured.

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
go fmt ./...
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
mkdir -p .local
GO_AUTH_ADDR=:8080 \
GO_AUTH_DATABASE_PATH=.local/go-auth.db \
GO_AUTH_PUBLIC_ORIGIN=http://localhost:8080 \
GO_AUTH_GITHUB_CLIENT_ID=<github-oauth-client-id> \
GO_AUTH_GITHUB_CLIENT_SECRET=<github-oauth-client-secret> \
GO_AUTH_ENCRYPTION_KEY=<base64-32-byte-key> \
GO_AUTH_SERVICE_TOKEN=<high-entropy-service-token> \
GO_AUTH_COOKIE_SECURE=false \
go run -mod=vendor -tags libsqlite3 ./cmd/go-auth
```

Then call:

```bash
curl -i http://localhost:8080/healthz
curl -i http://localhost:8080/readyz
```

Start browser login with:

```bash
curl -i "http://localhost:8080/login/github?redirect_uri=/"
```

Use a real GitHub OAuth app for local manual login. Normal tests use a local
fake GitHub provider and do not require real credentials. Generate local
encryption key material outside the repository and keep the value out of docs,
shell history, and commits.

## Mechanical Quality Gate

For documentation-only changes:

- review changed docs against `docs/documentation.md`
- check that specs and ADRs do not claim implementation status prematurely
- check for stale commands or package paths that do not exist

For current Go changes:

- `go fmt ./...`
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

Project-specific expectations for auth implementation:

- tests must be designed from the approved spec
- tests must not require real secrets, production data, or external services
- auth behavior should be covered through package or handler boundaries
- every change that affects public behavior should trace back to a spec update

## Coding Conventions

See `docs/go.md` for Go style.

Do not treat suggested package names in style docs as authorization to implement
them. Package boundaries should follow the approved spec and any approved ADR.

## Environment

Current runtime variables:

- `GO_AUTH_ADDR`: optional HTTP listen address, default `:8080`
- `GO_AUTH_DATABASE_PATH`: SQLite database path
- `GO_AUTH_PUBLIC_ORIGIN`: public service origin, scheme and host only
- `GO_AUTH_GITHUB_CLIENT_ID`: GitHub OAuth app client ID
- `GO_AUTH_GITHUB_CLIENT_SECRET`: GitHub OAuth app client secret
- `GO_AUTH_ENCRYPTION_KEY`: base64-encoded 32-byte key for protected OAuth
  flow material
- `GO_AUTH_SERVICE_TOKEN`: optional high-entropy bearer secret for trusted
  first-party services calling `POST /access-token/validate`
- `GO_AUTH_COOKIE_SECURE`: optional boolean, default `true`; set `false` only
  for local HTTP development with `GO_AUTH_PUBLIC_ORIGIN` set to `http` and a
  localhost or loopback host

Do not commit real values for any secret variable.

## Commands

Start the HTTP server with no command arguments:

```bash
go-auth
```

Read the current SQLite schema version with only `GO_AUTH_DATABASE_PATH` set:

```bash
go-auth schema-version
```

The command opens SQLite, runs migrations, and prints only
`schema_version=<number>`.

Run one storage cleanup pass with only `GO_AUTH_DATABASE_PATH` set:

```bash
go-auth cleanup
```

Cleanup opens SQLite, runs migrations, applies the fixed retention policy from
`docs/designs/0006-session-lifecycle-cleanup-and-events.md`, and prints only
aggregate row counts.

Read recent safe session lifecycle events with only `GO_AUTH_DATABASE_PATH`
set:

```bash
go-auth events -limit 50
```

Events output is newline-delimited JSON. It includes copied local identifiers
and generation metadata only; it does not include token values, token hashes,
provider metadata, request bodies, headers, IP addresses, or user-agent
strings.

Revoke every non-revoked token session for one local user with only
`GO_AUTH_DATABASE_PATH` set:

```bash
go-auth revoke-user-sessions -user-id usr_example
```

The command marks token sessions with `operator_revoke`, marks associated
access tokens revoked, and prints only aggregate counts.

Disable one local user with only `GO_AUTH_DATABASE_PATH` set:

```bash
go-auth disable-user -user-id usr_example
```

The command sets `users.disabled_at`, marks non-revoked token sessions with
`operator_revoke`, marks associated access tokens revoked, and prints only
aggregate counts.

Enable one local user with only `GO_AUTH_DATABASE_PATH` set:

```bash
go-auth enable-user -user-id usr_example
```

The command clears `users.disabled_at` and prints only aggregate counts. It
does not revive old token sessions or access tokens.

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
