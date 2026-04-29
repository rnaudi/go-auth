---
id: 0012
title: Operator User Session Revocation
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "sessions", "operators", "sqlite"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0012: Operator User Session Revocation

## Status

Accepted and implemented.

## Summary

Adds a local operator command that revokes every non-revoked token session for
one local user ID. The command is storage-only, prints aggregate counts, and
does not expose bearer values, token hashes, provider metadata, email
addresses, or row contents.

## Context

Refresh-token replay and logout already revoke one token-session family.
Disabled-user handling prevents new sessions and makes existing sessions
inactive during refresh and access-token validation, but there was no supported
way for an operator to explicitly revoke all sessions for a user.

Manual SQLite updates are possible, but they are easy to get wrong: an operator
must update `token_sessions`, associated `access_tokens`, and the safe
revocation reason consistently. A local command fits the current operator model
used by `go-auth cleanup` and `go-auth events`.

## Mental Model

User-wide revocation is an operator action over local session state. It is not
an upstream GitHub action and not an HTTP admin API.

Key invariants:

- the command requires only `GO_AUTH_DATABASE_PATH`
- the command does not require GitHub credentials, encryption keys, public
  origin, cookie settings, or a listening address
- token-session rows are marked with the safe reason `operator_revoke`
- associated access-token rows are revoked in the same transaction
- no token plaintext, token hashes, OAuth flow material, provider metadata, or
  protected user data appears in output
- repeating the command is safe and reports zero newly revoked rows

## Goals / Non-goals

### Goals

- Add a supported local command for user-wide session revocation.
- Keep the storage transition transactional.
- Revoke access tokens for the user at the same time as token sessions.
- Print only safe aggregate counts.
- Cover behavior through storage and command tests.

### Non-goals

- User disable or enable commands; user disablement is covered by
  `docs/designs/0013-operator-user-disable-command.md`, and enablement is
  covered by `docs/designs/0014-operator-user-enable-command.md`.
- GitHub grant revocation.
- Browser or remote operator HTTP endpoints.
- Authentication or authorization for remote operators.
- Notification, step-up, incident workflow, or audit-event expansion.
- User lookup by email, provider login, or provider ID.

## Decision

Add the command:

```bash
go-auth revoke-user-sessions -user-id usr_example
```

The command should:

- load only `GO_AUTH_DATABASE_PATH`
- open SQLite and run migrations
- require a non-empty `-user-id`
- revoke every non-revoked token session for the local user ID
- mark associated non-revoked access tokens revoked
- use `operator_revoke` as the token-session revocation reason
- print only aggregate counts
- exit `0` when the user has no sessions or every session was already revoked
- exit non-zero for invalid flags, missing database configuration, migration
  errors, storage errors, or output errors

Output:

```text
token_sessions_revoked=2
access_tokens_revoked=2
```

The output intentionally does not echo the user ID. A local user ID is not a
bearer credential, but command output should stay shaped like operational
counts rather than row inspection.

## Operability and Observability

Operators can run the command locally on the same database file used by the
server:

```bash
GO_AUTH_DATABASE_PATH=/var/lib/go-auth/go-auth.db \
  go-auth revoke-user-sessions -user-id usr_example
```

The command is idempotent. If it runs concurrently with login or refresh, SQLite
serializes the storage updates through the database connection and lock
behavior. A refresh racing with operator revocation may either finish before
the revocation transaction or observe the revoked session afterwards; after the
command commits, future refresh and access-token validation for the revoked
sessions fail.

## Stability and Compatibility

This adds one local command and one SQLite storage method. It does not change
browser HTTP endpoints, cookies, token formats, cleanup retention, session
events, or provider integration.

The `operator_revoke` reason already exists in the refresh-token spec as a safe
reason class. It becomes an implemented storage value with this design.

## Alternatives Considered

### Manual SQLite Update

- benefits: no code
- drawbacks: easy to miss access-token rows or use inconsistent reason values
- decision: reject

### Disable User Command

- benefits: prevents future sessions too
- drawbacks: broader account lifecycle policy and enable/disable semantics
- decision: defer to a separate account lifecycle design

### HTTP Operator Endpoint

- benefits: remote-friendly
- drawbacks: requires operator authentication, authorization, request logging,
  CSRF or bearer rules, and abuse controls
- decision: reject until operator auth exists

### Provider Login Lookup

- benefits: friendlier to humans than local user IDs
- drawbacks: exposes provider-account lookup semantics and protected metadata
  in the first revocation command
- decision: reject for the first command

## Implementation Notes

- Add `session.RevocationReasonOperator`.
- Add `sqlite.Store.RevokeUserSessions(ctx, userID, now)`.
- Add `go-auth revoke-user-sessions -user-id USER_ID`.
- Update command usage and operator docs.
- Test storage revocation with multiple sessions for one user.
- Test the command requires only storage configuration and prints counts.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Operators can invalidate all current credentials for a local user without
  inspecting or editing protected database rows by hand.
- The command reuses the storage-only operator shape already in the project.
- Token validation and refresh observe the revocation through existing
  database-backed checks.

### Negative

- Operators still need the local user ID from a safe source.
- The command does not prevent future login; disabling users remains a separate
  account lifecycle feature.

## Design Drift

Revisit this design if:

- operator HTTP APIs are introduced
- revocation needs provider-login or provider-ID lookup
- revocation needs durable audit events beyond the token-session reason

## References

- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/designs/0006-session-lifecycle-cleanup-and-events.md`
- `docs/designs/0007-operator-session-events-command.md`
- `docs/designs/0011-disabled-user-login-rejection.md`
