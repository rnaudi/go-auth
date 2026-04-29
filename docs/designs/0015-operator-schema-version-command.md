---
id: 0015
title: Operator Schema Version Command
status: accepted
authors: ["arnau.diaz"]
tags: ["database", "sqlite", "operators", "migrations"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0015: Operator Schema Version Command

## Status

Accepted and implemented.

## Summary

Adds a local operator command that prints the current SQLite schema migration
version after applying known migrations. The command is intentionally narrow:
it reports only a single safe aggregate value and does not inspect or dump auth
tables.

## Context

Spec 05 requires schema version visibility for operators and tests. Design 0002
keeps migrations project-owned and records an operator-facing migration status
command as future work.

The first useful operator surface does not need a general migration dashboard.
It needs a cheap, local answer to one question: what schema version is this
database on after the binary has applied its known migrations?

## Mental Model

Schema version is operational metadata, not auth data. Operators can safely
learn the highest applied migration version without learning row contents,
token state, provider metadata, OAuth flow material, or protected user data.

Key invariants:

- the command requires only `GO_AUTH_DATABASE_PATH`
- the command does not require GitHub credentials, encryption keys, public
  origin, cookie settings, or a listening address
- the command opens SQLite and runs migrations before reading the version
- output contains only `schema_version=<number>`
- version `0` means the migrations table exists but no migration has been
  recorded
- no database rows, SQL parameter values, token material, OAuth flow material,
  provider metadata, email addresses, or file paths appear in output

## Goals / Non-goals

### Goals

- Add a supported local command for reading the current SQLite schema version.
- Keep the command safe for operational checks and CI smoke tests.
- Reuse the project-owned migration table rather than adding a migration tool.
- Cover the storage and command behavior through standard-library tests.

### Non-goals

- Authenticated operator HTTP diagnostics.
- A full migration status report with names, timestamps, or pending versions.
- Rollback, backup, restore, or repair commands.
- Reading arbitrary database tables.
- Logging or printing database paths or row contents.
- Supporting a second database engine.

## Decision

Add the command:

```bash
go-auth schema-version
```

The command should:

- load only `GO_AUTH_DATABASE_PATH`
- open SQLite and run migrations
- read the highest version from `schema_migrations`
- print a single line:

```text
schema_version=4
```

The printed number changes when new migrations are added and applied. The key
name stays stable.

## Operability and Observability

Operators can run the command locally on the same database file used by the
server:

```bash
GO_AUTH_DATABASE_PATH=/var/lib/go-auth/go-auth.db go-auth schema-version
```

The command is suitable for local smoke checks, release validation, and support
handoffs where the operator needs to know whether a database has reached the
binary's current schema.

The command does not replace `GET /readyz`. Readiness remains a cheap local
dependency check while the server is already running. `schema-version` is an
explicit operator action that may apply migrations before reporting.

## Stability and Compatibility

This adds one local command and one SQLite storage method. It does not change
HTTP endpoints, cookies, token formats, session behavior, cleanup retention,
provider integration, or runtime configuration for the server.

The output is deliberately line-oriented `key=value` text to match the existing
operator commands and remain easy to parse with standard shell tools.

## Alternatives Considered

### Print Full Migration Rows

- benefits: more diagnostic detail
- drawbacks: exposes names and timestamps that are not needed for the first
  operator contract and encourages row-dump commands
- decision: reject

### Add Migration Status to `/readyz`

- benefits: one HTTP surface for health and schema checks
- drawbacks: readiness should not rerun migrations or disclose operational
  internals through an unauthenticated endpoint
- decision: reject

### Add a General `migrations` Command

- benefits: extensible command family
- drawbacks: broader surface before there is a second operation with a real
  product contract
- decision: defer

## Implementation Notes

- Add `sqlite.Store.SchemaVersion(ctx)`.
- Add `go-auth schema-version`.
- Update the operator docs and architecture overview.
- Test version `0` before migrations through the storage package.
- Test command output through `cmd/go-auth` with a temporary SQLite database.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Operators get a supported schema visibility path without manual SQLite
  inspection.
- CI and local support can assert the applied schema through the command layer.
- Readiness stays narrow and non-diagnostic.

### Negative

- The command applies migrations, so it is not a read-only inspection command.
- Operators who need pending migration details still need a later design.

## Design Drift

Revisit this design if:

- deployments need a read-only migration inspection mode
- operators need pending migration names, timestamps, or rollback state
- a second database engine is added
- authenticated operator HTTP APIs are introduced

## References

- `docs/spec/05-database-and-persistence-model.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/designs/0008-readiness-endpoint.md`
