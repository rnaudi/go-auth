---
id: 0013
title: Operator User Disable Command
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "users", "sessions", "operators", "sqlite"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0013: Operator User Disable Command

## Status

Accepted and implemented.

## Summary

Adds a local operator command that disables one local user and revokes every
non-revoked token session for that user in the same SQLite transaction. The
command is storage-only and prints aggregate counts only.

## Context

`users.disabled_at` is already part of the persistence model. Login-session
creation rejects disabled existing users, refresh rejects disabled users, and
access-token validation returns inactive for disabled users.

The missing part was a supported operator write path. Without it, operators had
to edit SQLite manually to set `disabled_at`, and they had to know whether to
also revoke token sessions and access tokens.

## Mental Model

Disabling a user is stronger than revoking current sessions. It prevents new
login sessions for the existing linked account and makes current credentials
inactive. Existing token-session rows are also revoked so a future enable
workflow cannot accidentally revive old credentials.

Key invariants:

- the command requires only `GO_AUTH_DATABASE_PATH`
- the command does not require GitHub credentials, encryption keys, public
  origin, cookie settings, or a listening address
- the user row is marked disabled before the transaction commits
- non-revoked token sessions for the user are marked with `operator_revoke`
- associated non-revoked access tokens are revoked in the same transaction
- no token values, token hashes, OAuth flow material, provider metadata, email
  addresses, or row contents appear in output
- repeating the command is safe and reports zero newly disabled users

## Goals / Non-goals

### Goals

- Add a supported local command for disabling one local user.
- Keep disablement and session revocation transactional.
- Reuse the storage-only operator shape from cleanup, events, and revocation.
- Print only safe aggregate counts.
- Cover behavior through storage and command tests.

### Non-goals

- User enable command.
- User lookup by email, provider login, or provider ID.
- GitHub grant revocation.
- Browser or remote operator HTTP endpoints.
- Notification, step-up, incident workflow, or audit-event expansion.
- Organization, team, verified-email, or authorization policy.

## Decision

Add the command:

```bash
go-auth disable-user -user-id usr_example
```

The command should:

- load only `GO_AUTH_DATABASE_PATH`
- open SQLite and run migrations
- require a non-empty `-user-id`
- set `users.disabled_at` for the local user when it is currently null
- revoke every non-revoked token session for the local user
- mark associated non-revoked access tokens revoked
- print only aggregate counts
- exit `0` when the user is missing or already disabled
- exit non-zero for invalid flags, missing database configuration, migration
  errors, storage errors, or output errors

Output:

```text
users_disabled=1
token_sessions_revoked=2
access_tokens_revoked=2
```

The output intentionally does not echo the user ID. Operators should treat this
as an action result, not a row inspection command.

## Operability and Observability

Operators can run the command locally on the same database file used by the
server:

```bash
GO_AUTH_DATABASE_PATH=/var/lib/go-auth/go-auth.db \
  go-auth disable-user -user-id usr_example
```

After commit:

- new GitHub login for the linked account fails before local credentials are
  created
- refresh for existing sessions fails
- access-token validation for existing tokens returns inactive
- already-revoked sessions keep their existing revocation timestamp and reason

## Stability and Compatibility

This adds one local command and one SQLite storage method. It does not change
browser HTTP endpoints, cookies, token formats, cleanup retention, session
events, or provider integration.

This command deliberately does not add `enable-user`. Enabling has different
security consequences and needs its own design, especially around whether old
provider links and sessions may become usable again.

## Alternatives Considered

### Manual SQLite Update

- benefits: no code
- drawbacks: inconsistent session handling, hard to review, easy to leak row
  data during ad hoc inspection
- decision: reject

### Disable Without Session Revocation

- benefits: fewer row updates
- drawbacks: a future enable workflow could reactivate old sessions if it only
  clears `disabled_at`
- decision: reject

### Disable and Delete Sessions

- benefits: removes active credentials entirely
- drawbacks: loses operational history before retention policy says rows should
  disappear
- decision: reject

### Enable Command in the Same Slice

- benefits: symmetric operator surface
- drawbacks: enablement requires separate policy for old sessions, provider
  links, and account recovery
- decision: defer

## Implementation Notes

- Add `sqlite.Store.DisableUser(ctx, userID, now)`.
- Reuse the same user-session revocation helper used by
  `RevokeUserSessions`.
- Add `go-auth disable-user -user-id USER_ID`.
- Update command usage and operator docs.
- Test disablement at the storage boundary and command boundary.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Operators can disable a local user without hand-editing protected auth rows.
- Existing credentials become inactive through both user state and session
  revocation.
- Future enablement cannot accidentally revive sessions disabled by this
  command.

### Negative

- Operators still need the local user ID from a safe source.
- Re-enabling users remains a future account lifecycle feature.

## Design Drift

Revisit this design if:

- user enable commands are added
- account recovery or notification workflows are added
- operator HTTP APIs are introduced
- disablement needs provider-login or provider-ID lookup

## References

- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/designs/0011-disabled-user-login-rejection.md`
- `docs/designs/0012-operator-user-session-revocation.md`
