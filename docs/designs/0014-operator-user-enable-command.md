---
id: 0014
title: Operator User Enable Command
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "users", "operators", "sqlite"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0014: Operator User Enable Command

## Status

Accepted and implemented.

## Summary

Adds a local operator command that enables one disabled local user by clearing
`users.disabled_at`. The command does not revive old sessions; sessions revoked
by disablement or operator action remain revoked.

## Context

`go-auth disable-user` gives operators a supported way to set
`users.disabled_at` and revoke existing sessions. That completed the local
disable path, but left recovery as a manual SQLite edit.

Enablement has different security consequences from disablement. The safest
first contract is narrow: clear the local disabled flag so a future upstream
login can create a new token session, while leaving historical sessions
revoked.

## Mental Model

Disablement is a gate on future local credentials. Revocation is a separate
fact about old credentials. Enabling a user reopens future login, but it does
not make old credentials valid again.

Key invariants:

- the command requires only `GO_AUTH_DATABASE_PATH`
- the command does not require GitHub credentials, encryption keys, public
  origin, cookie settings, or a listening address
- only `users.disabled_at` and `users.updated_at` are modified
- token sessions and access tokens are not un-revoked
- no token values, token hashes, OAuth flow material, provider metadata, email
  addresses, or row contents appear in output
- repeating the command is safe and reports zero newly enabled users

## Goals / Non-goals

### Goals

- Add a supported local command for enabling one disabled local user.
- Keep enablement intentionally narrower than disablement.
- Preserve old session revocation state.
- Print only safe aggregate counts.
- Cover behavior through storage and command tests.

### Non-goals

- Revoke or un-revoke sessions.
- Re-link provider accounts.
- User lookup by email, provider login, or provider ID.
- GitHub grant restoration or revocation.
- Browser or remote operator HTTP endpoints.
- Notification, recovery workflow, or audit-event expansion.

## Decision

Add the command:

```bash
go-auth enable-user -user-id usr_example
```

The command should:

- load only `GO_AUTH_DATABASE_PATH`
- open SQLite and run migrations
- require a non-empty `-user-id`
- clear `users.disabled_at` when it is currently non-null
- update `users.updated_at` when it enables a user
- leave token-session and access-token revocation state unchanged
- print only aggregate counts
- exit `0` when the user is missing or already enabled
- exit non-zero for invalid flags, missing database configuration, migration
  errors, storage errors, or output errors

Output:

```text
users_enabled=1
```

The output intentionally does not echo the user ID. Operators should treat this
as an action result, not a row inspection command.

## Operability and Observability

Operators can run the command locally on the same database file used by the
server:

```bash
GO_AUTH_DATABASE_PATH=/var/lib/go-auth/go-auth.db \
  go-auth enable-user -user-id usr_example
```

After commit:

- new GitHub login for the linked account can create a new local session
- old token sessions revoked by `disable-user` or `revoke-user-sessions` remain
  revoked
- old access tokens remain inactive
- old refresh tokens remain unusable

## Stability and Compatibility

This adds one local command and one SQLite storage method. It does not change
browser HTTP endpoints, cookies, token formats, cleanup retention, session
events, or provider integration.

The command deliberately does not inspect provider account metadata. Operators
must supply a local user ID from a safe source.

## Alternatives Considered

### Manual SQLite Update

- benefits: no code
- drawbacks: easy to accidentally inspect protected rows or revive stale
  assumptions about sessions
- decision: reject

### Enable and Un-Revoke Sessions

- benefits: restores prior browser sessions without another login
- drawbacks: revalidates credentials that were intentionally invalidated
- decision: reject

### Enable by Provider Login

- benefits: friendlier for humans
- drawbacks: provider login is mutable metadata and exposes lookup semantics
- decision: reject for the first enable command

### Enable and Force GitHub Revalidation

- benefits: stronger recovery workflow
- drawbacks: no local command can force browser revalidation without a separate
  user-facing flow
- decision: future account recovery design

## Implementation Notes

- Add `sqlite.Store.EnableUser(ctx, userID, now)`.
- Add `go-auth enable-user -user-id USER_ID`.
- Update command usage and operator docs.
- Test that old sessions remain revoked and a new login can create a session
  after enablement.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Operators can reverse local disablement without hand-editing protected auth
  rows.
- Existing revocation invariants remain intact.
- Recovery requires a fresh login and new token-session rows.

### Negative

- Operators still need the local user ID from a safe source.
- There is no provider-login lookup or user-facing recovery workflow.

## Design Drift

Revisit this design if:

- enablement needs provider-login or provider-ID lookup
- account recovery or notification workflows are added
- operator HTTP APIs are introduced
- enabling should require a reason, audit event, or approval flow

## References

- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/designs/0011-disabled-user-login-rejection.md`
- `docs/designs/0013-operator-user-disable-command.md`
