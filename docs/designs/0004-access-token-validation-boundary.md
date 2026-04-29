---
id: 0004
title: Access Token Validation Boundary
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "tokens", "validation"]
created: 2026-04-28
accepted: 2026-04-28
implemented: 2026-04-28
superseded-by:
---

# Design 0004: Access Token Validation Boundary

## Status

Accepted.

## Summary

Implement MVP access-token validation as an in-process `go-auth` service
boundary backed by SQLite. HTTP validation is handled separately by
`docs/designs/0016-first-party-access-token-validation-endpoint.md`.

## Context

`docs/spec/07-access-token-format.md` chooses opaque database-backed access
tokens. The spec allows validation through an introspection endpoint or an
equivalent `go-auth` boundary, but it also says the service-to-`go-auth`
authentication mechanism must be specified before an HTTP endpoint is
implemented.

The current MVP issues opaque access tokens, stores only hashes, revokes access
tokens when the token session is revoked, and includes a validation boundary
that can answer whether a presented access token is active without exposing
token existence for inactive credentials.

## Decision

For the MVP, expose validation through the auth service boundary:

```text
ValidateAccessToken(ctx, token)
```

The boundary returns an active/inactive result. Active results include only
safe metadata:

- local user ID
- access token ID
- token session ID
- access-token expiry time

Inactive results do not reveal whether the token was malformed, unknown,
expired, revoked, or attached to a revoked or disabled session. Storage errors
remain errors.

Validation checks:

- token value has the access-token prefix
- access-token hash exists
- access token is not expired
- access token is not revoked
- token session is not expired
- token session is not revoked
- user is not disabled

On successful validation, SQLite updates `access_tokens.last_validated_at`.

No HTTP validation route is added in this design. No runtime service secret is
added here. Design 0016 adds the first-party HTTP validation endpoint and its
service authentication contract.

## Rationale

The in-process boundary completes the opaque-token correctness model without
inventing service-to-service authentication prematurely. It also keeps the MVP
standard-library shaped: token values remain opaque, validation is one storage
lookup, and tests can exercise the real SQLite state transitions.

Deferring HTTP validation in this slice keeps the service from shipping an
unauthenticated token oracle or a rushed shared-secret contract. Design 0016
later adds a service-token protected project-owned endpoint; OAuth-standard
introspection remains deferred.

## Consequences

- First-party services outside the `go-auth` process use the later HTTP
  contract in Design 0016.
- The MVP can validate token state for internal callers and tests without
  parsing token values.
- Access-token validation has no cache in this slice.
- Revocation remains immediately visible to validation because it is
  database-backed.

## References

- `docs/spec/07-access-token-format.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/designs/0003-oauth-runtime-decisions.md`
- `docs/designs/0016-first-party-access-token-validation-endpoint.md`
- `docs/security.md`
- `docs/testing.md`
