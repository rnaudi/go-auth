---
id: 0016
title: First-Party Access Token Validation Endpoint
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "tokens", "http", "services"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0016: First-Party Access Token Validation Endpoint

## Status

Accepted and implemented.

## Summary

Adds a small HTTP endpoint that lets trusted first-party services validate
opaque `go-auth` access tokens. The endpoint is not an OAuth authorization
server endpoint and does not implement RFC 7662 token introspection. It is a
project-owned validation boundary for credentials issued by this service.

## Context

Spec 07 chooses opaque database-backed access tokens. Design 0004 implemented
the in-process validation boundary and deferred HTTP validation until
service-to-`go-auth` authentication was specified.

The next useful slice is to make that validation boundary reachable from
first-party services without expanding into OAuth provider behavior, OIDC, JWKS,
third-party clients, or general API-client credentials.

## Mental Model

There are two bearer credentials in this flow:

- a user access token, issued by `go-auth` after login or refresh
- a service token, configured out-of-band and used by trusted first-party
  services to call the validation endpoint

The service token authenticates the caller. The user access token is the object
being validated. These credentials must never be confused, logged, echoed, or
stored in plaintext.

Key invariants:

- the endpoint is `POST /access-token/validate`
- the endpoint is registered only when a service-token hash is configured
- callers authenticate with `Authorization: Bearer <service-token>`
- request bodies carry the user access token as JSON
- active responses include only safe local metadata
- inactive responses are generic and do not reveal token existence
- every response from the endpoint sets `Cache-Control: no-store`
- no bearer value appears in responses, errors, logs, docs examples, or test
  output

## Goals / Non-goals

### Goals

- Specify the service-to-`go-auth` authentication mechanism for the first HTTP
  validation endpoint.
- Expose the existing opaque-token validation boundary over HTTP.
- Keep the endpoint first-party and project-owned, not OAuth-standard.
- Preserve immediate revocation visibility through the SQLite-backed
  validation path.
- Cover behavior with standard-library `httptest` integration tests.

### Non-goals

- OAuth 2.0 RFC 7662 compatibility.
- `/oauth2/introspect`, discovery metadata, JWKS, or OIDC provider behavior.
- Third-party client registration or delegated client authentication.
- Browser use of this endpoint.
- Per-service scopes, audiences, or permissions.
- Client-side validation packages or signed-token support.
- Service-token generation, storage, rotation, or secret-manager integration.

## Decision

Add the endpoint:

```text
POST /access-token/validate
Authorization: Bearer <service-token>
Content-Type: application/json

{"access_token":"<go-auth-access-token>"}
```

The service token is supplied to the server through `GO_AUTH_SERVICE_TOKEN`.
The command layer hashes the configured value and passes only the hash to the
HTTP server. If the variable is not set, the endpoint is not registered.

Authentication failures return `401`. Non-JSON requests return `415`. Oversized
request bodies return `413`. Invalid JSON returns `400`. Storage or unexpected
validation failures return `500`. These error responses are generic.

An active token returns:

```json
{
  "active": true,
  "user_id": "usr_example",
  "session_id": "ses_example",
  "access_token_id": "atk_example",
  "expires_at": "2026-04-29T15:00:00Z"
}
```

An inactive, malformed, unknown, expired, revoked, disabled-user, or
revoked-session token returns:

```json
{"active":false}
```

The endpoint deliberately does not echo token values. It also does not expose
inactive-token reason codes.

## Operability and Observability

Deployments that need first-party HTTP validation set:

```text
GO_AUTH_SERVICE_TOKEN=<high-entropy-runtime-secret>
```

The value is a runtime secret. It should come from the deployment's secret
mechanism and should rotate through deployment orchestration until a later
service-token rotation design exists.

The endpoint sets `Cache-Control: no-store` because requests and active
responses are credential-adjacent. Downstream services may add an application
cache later only under a separate cache-window decision that accounts for
revocation delay.

No new database tables are required. Validation continues to update
`access_tokens.last_validated_at` through the existing storage method.

## Stability and Compatibility

This adds one first-party HTTP endpoint and one optional runtime secret. It
does not change browser login, callback, refresh, logout, cookie delivery,
token format, storage schema, cleanup, or operator commands.

The endpoint path is not an OAuth compatibility promise. If the project later
adds RFC 7662 compatibility, that should be a separate spec with its own
authentication, response, and interoperability tests.

## Alternatives Considered

### OAuth `/oauth2/introspect`

- benefits: familiar name for OAuth systems
- drawbacks: implies authorization-server compatibility and third-party client
  semantics that `go-auth` explicitly does not implement
- decision: reject

### Unauthenticated Validation Endpoint

- benefits: easiest for services
- drawbacks: creates a token oracle for probing bearer values
- decision: reject

### Reuse Browser Cookies or CSRF

- benefits: no new runtime secret
- drawbacks: service-to-service validation is not a browser session mutation
  and should not depend on browser cookies
- decision: reject

### Require the Endpoint for All Deployments

- benefits: one runtime mode
- drawbacks: forces an extra secret on deployments that do not yet have
  first-party service callers
- decision: reject; configure the endpoint explicitly

## Implementation Notes

- Add optional `GO_AUTH_SERVICE_TOKEN` loading in `internal/config`.
- Store and pass only `secret.Hash(serviceToken)`.
- Add `httpserver.Config.ServiceTokenHash`.
- Register `POST /access-token/validate` only when auth and service-token hash
  are configured.
- Authenticate before reading or validating the user access token.
- Require `Content-Type: application/json`.
- Use `json.Decoder` with an explicit maximum body size.
- Return active metadata only from `auth.Service.ValidateAccessToken`.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- First-party services can validate opaque tokens over HTTP.
- The endpoint reuses the existing revocation-aware validation path.
- The project avoids OAuth provider endpoint semantics.
- The service token has a narrow and explicit purpose.

### Negative

- Deployments that enable the endpoint must distribute and rotate another
  runtime secret.
- The first version has no per-service identity, audience, scope, or quota.
- HTTP validation adds a network hop for first-party services.

## Design Drift

Revisit this design if:

- first-party services need distinct identities or per-service scopes
- service-token rotation needs overlap windows or multiple valid tokens
- validation latency requires signed tokens or client-side caching
- the project adds OAuth authorization-server compatibility
- validation responses need permissions, organizations, or provider metadata

## References

- `docs/spec/07-access-token-format.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/designs/0004-access-token-validation-boundary.md`
- `docs/designs/0005-reusable-package-boundaries.md`
- `docs/security.md`
- `docs/testing.md`
