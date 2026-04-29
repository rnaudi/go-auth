---
id: 0003
title: OAuth Runtime Decisions
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "oauth", "cookies", "tokens", "csrf"]
created: 2026-04-28
accepted: 2026-04-28
implemented: 2026-04-28
superseded-by:
---

# Design 0003: OAuth Runtime Decisions

## Status

Accepted.

This design resolves the blocking decisions from
`docs/designs/0001-github-oauth-pkce-mvp-plan.md` for the first GitHub OAuth
implementation.

## Decision

Use these runtime defaults and contracts for the MVP:

- OAuth flow TTL: 10 minutes.
- Access token TTL: 15 minutes by default, maximum 1 hour.
- Refresh-token family TTL: 30 days.
- PKCE verifier protection: store the verifier encrypted with AES-GCM using
  runtime key material from `GO_AUTH_ENCRYPTION_KEY`.
- Credential cookies:
  - `go_auth_access`, path `/`, `HttpOnly`, `SameSite=Lax`
  - `go_auth_refresh`, path `/session`, `HttpOnly`, `SameSite=Lax`
  - `go_auth_csrf`, path `/`, readable by browser code, `SameSite=Lax`
- Cookie `Secure` defaults to enabled and can be disabled only through explicit
  local plain-HTTP configuration for `localhost` or loopback origins.
- Refresh and logout CSRF: require the `go_auth_csrf` cookie value to be echoed
  in `X-CSRF-Token`, and verify it against the token-session hash.
- Access-token validation: issue opaque database-backed access tokens and use
  an in-process validation boundary for the MVP. Project-owned HTTP validation
  is covered by Design 0016; OAuth-standard introspection remains deferred.

## Rationale

The TTLs keep bearer exposure short without making a local MVP impractical.

The PKCE verifier must be recoverable for the provider token exchange, so a
plain hash is not enough. AES-GCM keeps the database from storing plaintext
verifier material while staying inside the Go standard library.

The cookie contract follows `docs/spec/04-session-and-token-delivery.md`.
Credential cookies are HTTP-only. The CSRF cookie is deliberately readable so
browser code can echo it in a header without exposing the bearer credentials.
Its path is `/` so application code outside `/session` can read it; the
refresh bearer cookie remains path-scoped to the token endpoints.

Deferring OAuth-standard introspection keeps the first implementation focused on
the browser OAuth flow while preserving the opaque database-backed token format
chosen in `docs/spec/07-access-token-format.md`.

## Consequences

- Service startup needs explicit auth configuration before login/session routes
  can be used.
- Tests need synthetic encryption key material.
- Refresh and logout implementation must add the CSRF header check before
  rotating or revoking sessions.
- First-party services outside the `go-auth` process need a future HTTP
  introspection or package distribution contract.

## References

- `docs/designs/0001-github-oauth-pkce-mvp-plan.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/spec/07-access-token-format.md`
- `docs/designs/0004-access-token-validation-boundary.md`
