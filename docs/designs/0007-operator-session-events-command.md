---
id: 0007
title: Operator Session Events Command
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "sessions", "events", "operators", "cli", "sqlite"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0007: Operator Session Events Command

## Status

Accepted and implemented.

This design follows `docs/designs/0006-session-lifecycle-cleanup-and-events.md`.
That design made refresh-token replay durable and safe to store. This design
defines the first read path for those events.

## Summary

Adds a local operator command, `go-auth events`, that reads safe session events
from SQLite and prints bounded newline-delimited JSON. The command uses only
storage configuration, exposes copied internal identifiers and event metadata,
and avoids HTTP admin surfaces, free-form SQL, or protected auth data.

## Context

`go-auth` now records `refresh_token_replay` rows in `session_events`. The
table is intentionally not a general audit platform. It contains copied local
IDs and generation metadata so replay remains observable after old token
sessions are cleaned up.

Without a supported read path, operators have to inspect SQLite manually. That
creates two problems:

- manual queries are easy to drift from the documented safe field set
- ad hoc database inspection can accidentally expose token hashes, OAuth flow
  material, email addresses, or provider metadata from neighboring tables

The project still has no operator authentication model. A local command fits
the current shape better than an HTTP endpoint.

## Mental Model

Session events are safe operational facts, not request logs and not bearer
state. The command is a small reader over an already-safe table. It should be
boring to run from a shell, cron job, incident note, or local test fixture.

Key invariants:

- reading events never requires GitHub credentials or encryption keys
- output never includes bearer values, token hashes, OAuth state, PKCE
  verifier material, provider tokens, email addresses, request bodies, cookie
  headers, authorization headers, IP addresses, or user-agent strings
- output is bounded by default and bounded by validation even when the caller
  supplies a limit
- the command does not mutate event rows
- the command does not become an operator HTTP API by accident

## Goals / Non-goals

### Goals

- Give operators a supported way to inspect safe replay events.
- Keep the read path local, deterministic, and scriptable.
- Define a stable first output format that tests can assert directly.
- Use only Go standard-library APIs and existing SQLite storage.
- Keep storage-only configuration separate from server configuration.

### Non-goals

- HTTP operator endpoints.
- Authentication or authorization for remote operators.
- SQL query passthrough.
- General audit search.
- Exporting user emails, provider login names, provider tokens, token hashes,
  request metadata, IP addresses, user-agent strings, or request bodies.
- Event retention changes.
- Replaying cleanup or recovering deleted session rows.

## Decision

Add the command:

```bash
go-auth events
```

The command should:

- load only `GO_AUTH_DATABASE_PATH`
- open SQLite and run migrations
- read safe session lifecycle events
- print newline-delimited JSON, one event per line
- sort by `created_at` descending, then `id` descending for deterministic ties
- default to the newest 100 events
- accept `-limit N` with `1 <= N <= 1000`
- exit `0` when no events exist and print nothing
- exit non-zero for invalid flags, migration errors, storage errors, or output
  encoding errors

First output fields:

- `id`
- `type`
- `session_id`
- `user_id`
- `refresh_generation`
- `current_generation`
- `created_at`

JSON field names should match the storage names. Time values should use RFC
3339 strings because the existing schema stores UTC timestamp strings in that
shape.

Example output:

```json
{"id":"evt_example","type":"refresh_token_replay","session_id":"ses_example","user_id":"usr_example","refresh_generation":1,"current_generation":2,"created_at":"2026-04-29T10:00:00Z"}
```

Use nullable JSON fields for nullable generation columns. Do not invent
derived labels such as `older_than_current` in the first command; the stored
numbers are clearer and easier to test.

## Operability and Observability

Operators can run the command locally on the same database file used by the
server:

```bash
GO_AUTH_DATABASE_PATH=/var/lib/go-auth/go-auth.db go-auth events -limit 50
```

The command should not log event contents to stderr. It writes event JSON to
stdout and operational errors to stderr. Errors may name the operation and
table class, but must not include row contents or SQL parameter values.

Repeated reads are safe. Concurrent server writes may mean an event appears in
one run and not a prior run; the command makes no snapshot promise beyond one
SQLite read transaction.

## Stability and Compatibility

`go-auth events` is an operator contract. Future fields may be added only if
they are safe by the same rules. Removing or renaming fields requires a design
update because scripts may consume the JSON.

The command does not change browser HTTP endpoints, cookies, token formats,
refresh-token rotation, replay handling, cleanup retention, or provider
integration.

## Alternatives Considered

### Manual SQLite Queries

- benefits: no code
- drawbacks: leaks table details, encourages unsafe joins, hard to test,
  likely to drift from the approved safe field set
- decision: reject

### HTTP Admin Endpoint

- benefits: easy to call remotely
- drawbacks: requires operator authentication, authorization, CSRF or bearer
  rules, audit semantics, abuse controls, and rate limiting
- decision: reject until operator auth exists

### Table-Formatted Output

- benefits: easy to read for humans
- drawbacks: harder to parse robustly, creates width/truncation questions,
  makes null handling ambiguous
- decision: reject for the first command

### JSON Array Output

- benefits: familiar JSON document shape
- drawbacks: less stream-friendly and encourages loading all events before
  output
- decision: reject in favor of newline-delimited JSON

## Implementation Notes

- **Phase 1: Storage reader** - add a small SQLite read method that returns
  bounded session events ordered by event time.
- **Phase 2: Command wiring** - add `go-auth events` with `flag.FlagSet`,
  storage-only config, limit validation, and NDJSON output.
- **Phase 3: Tests and docs** - add storage and command tests with temporary
  SQLite databases, then update `README.md`, `docs/development.md`, and the
  session-event references in specs.

Each phase should keep the normal gate passing:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Replay events become useful without manual database inspection.
- The event output contract remains small and safe.
- Operators get a scriptable local interface before the project has remote
  operator auth.
- Tests can prove the output does not need GitHub secrets or encryption keys.

### Negative

- The command layer grows beyond one subcommand.
- NDJSON is more script-focused than human table output.
- The first command exposes only a narrow event view; richer investigation
  still needs future design.

## Open Questions

- Should a later command support `-since` and `-type` filters, or should
  filtering remain outside `go-auth` until more event types exist?
- Should future output include provider name if session events later store it
  explicitly as a safe field?

## Design Drift

This design no longer fits if:

- `go-auth` replaces the local command with authenticated operator HTTP APIs
  without a new operator-auth design
- session events start storing protected user data or request metadata
- operators need high-volume event export rather than bounded local inspection
- storage moves away from SQLite without an equivalent event reader design

## Future Work

- `-since` and `-type` filters after additional event types exist.
- User-wide session revocation is covered by
  `docs/designs/0012-operator-user-session-revocation.md`.
- Authenticated operator HTTP API after an operator-auth design exists.
- Event metadata expansion after privacy and retention rules are approved.

## References

- `docs/designs/0006-session-lifecycle-cleanup-and-events.md`
- `docs/spec/03-product-direction.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/security.md`
- `docs/testing.md`
