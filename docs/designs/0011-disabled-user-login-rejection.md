---
id: 0011
title: Disabled User Login Rejection
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "users", "sessions", "sqlite", "github"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0011: Disabled User Login Rejection

## Status

Accepted and implemented.

## Summary

Prevents a disabled local user from receiving a new token session through a
fresh GitHub OAuth callback. If the GitHub account maps to an existing local
user with `disabled_at` set, session creation fails and the callback returns a
generic safe failure without setting credential cookies.

## Context

The persistence spec defines `users.disabled_at` as the local switch that
prevents new sessions. Refresh and access-token validation already treat a
disabled user as inactive, but login-session creation did not check the flag
when an existing GitHub account logged in again.

That left a mismatch: an operator or future account-control feature could
disable a user, but GitHub login could create a new local token session for the
same provider account.

## Mental Model

GitHub proves provider identity. `go-auth` still owns local account state. A
valid upstream login is not enough to create local credentials when the local
user is disabled.

Key invariants:

- disabled users cannot create new token sessions
- disabled users cannot refresh existing token sessions
- access-token validation for disabled users remains inactive
- failed disabled-user login does not disclose account status to the browser
- failed disabled-user login does not set access, refresh, or CSRF cookies
- provider identity metadata is not updated as part of a rejected login

## Goals / Non-goals

### Goals

- Enforce `users.disabled_at` during login-session creation.
- Keep the storage transition transactional.
- Return a stable safe error class from storage to auth orchestration.
- Map disabled-user login to a generic browser callback failure.
- Cover the behavior at storage and HTTP workflow boundaries.

### Non-goals

- Add user-disable operator commands.
- Revoke all existing sessions when a user is disabled.
- Store a separate account audit event.
- Expose disabled-user details in HTTP responses.
- Add organization, team, or verified-email policy.

## Decision

When `CreateLoginSession` finds an existing provider account, it joins through
to the local `users` row. If `disabled_at` is non-null, it returns
`session.ErrUserDisabled` before updating profile metadata or inserting token,
refresh, or access-token rows.

The GitHub callback maps `session.ErrUserDisabled` to:

```text
403 Forbidden
```

The response body remains the standard bounded `http.Error` body for that
status. It must not say whether the user exists, is disabled, has a matching
GitHub account, or has active sessions.

## Operability and Observability

This change makes manual or future operator writes to `users.disabled_at`
effective for new login sessions. Existing sessions are still governed by
refresh and access-token validation behavior. User-wide session revocation
remains a later account-protection feature.

## Stability and Compatibility

New users and enabled existing users keep the same login behavior.

Disabled existing users now fail GitHub callback before local credential
cookies are set. This tightens the documented local-user contract without
changing route names, token format, cookie names, or provider behavior.

## Alternatives Considered

### Let login create a session, then reject refresh

- benefits: smallest code change
- drawbacks: creates credentials for a locally disabled account
- decision: reject

### Delete disabled account links

- benefits: makes future login look like first login
- drawbacks: loses durable identity linkage and does not express local account
  state clearly
- decision: reject

### Revoke all sessions during login rejection

- benefits: stronger containment
- drawbacks: broadens this slice into user-wide session policy
- decision: defer to a later account-protection design

## Implementation Notes

- Add `session.ErrUserDisabled` as a stable storage-to-auth classification.
- Have SQLite login-session creation join `oauth_accounts` to `users` and
  reject disabled existing users before profile updates.
- Map the sentinel to a safe `403` callback response.
- Add storage coverage for no second session rows and HTTP coverage for no
  credential cookies on a disabled-user callback.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Local disabled-user state is enforced at all credential-creation and
  validation points currently implemented.
- A disabled account cannot regain local credentials just by completing GitHub
  OAuth.
- The failure remains generic and secret-safe.

### Negative

- There is still no supported operator command for disabling users or revoking
  all sessions for a disabled user.

## Design Drift

Revisit this design if:

- user-disable or user-enable operator commands are added
- disabled users should trigger immediate family or user-wide revocation
- account-protection policy adds audit events or notification behavior
