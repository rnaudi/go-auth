+++
title = "Access Token Format"
weight = 7
status = "draft"
authors = ["arnau.diaz"]
labels = ["auth", "tokens", "access-token", "sessions", "mvp"]
discussion = ""
+++

# Spec: Access Token Format

## Summary

`go-auth` should issue short-lived first-party access tokens after a successful
GitHub OAuth + PKCE login. For the MVP, the preferred access-token format is an
opaque, high-entropy bearer token backed by a database token-session record and
validated through a `go-auth` boundary. HTTP introspection and signed
self-contained tokens remain future options, but they require stronger service
authentication, key-rotation, claim, revocation, and service-validation
contracts before implementation.

## Status and Discussion

Draft. This spec defines the access-token format for the first GitHub OAuth +
PKCE slice.

- Authors: arnau.diaz
- Discussion: none yet
- Labels: auth, tokens, access-token, sessions, mvp

## Context

The MVP creates local user identity and first-party token sessions after GitHub
proves the browser user's identity. First-party services need a credential they
can present to authorize requests, and `go-auth` needs a format that supports
safe revocation, short TTLs, clear validation rules, and standard-library-first
implementation.

Access tokens are bearer credentials. Anyone who obtains one can act as the
holder until the token expires or is revoked. The format must therefore avoid
accidental logging, avoid embedding unnecessary user data, and keep validation
behavior easy to test without real secrets or external providers.

## Standard and Current Condition

Standard condition:

- access tokens are short-lived bearer credentials issued only after a valid
  local token session exists
- first-party services can validate access tokens through a documented boundary
- revocation can invalidate a token session before natural expiry
- token values, signing keys, refresh tokens, and provider tokens never appear
  in logs, errors, tests, fixtures, or docs
- tests use standard-library tools and synthetic values only

Current condition:

- a Go module, `GET /healthz`, and GitHub login/callback routes exist
- SQLite is the accepted database engine
- callback creates opaque access-token values and stores access-token hashes
- the auth service exposes in-process opaque access-token validation
- no HTTP introspection endpoint, signing key contract, or downstream
  validation package exists
- `docs/spec/02-github-oauth-pkce-mvp.md` requires local access and refresh
  token issuance but does not choose the access-token format
- project guidance requires standard-library-first production code and
  standard-library-only tests by default

## Determination

Use opaque database-backed access tokens for the MVP.

An issued access token is an unstructured high-entropy bearer value. `go-auth`
stores only a hash of the token value with a token ID, session ID, user ID,
expiry, issue time, revocation state, and safe metadata needed for audit and
validation. First-party services validate the token by calling a `go-auth`
introspection endpoint or an equivalent local service boundary owned by
`go-auth`.

Signed self-contained tokens are deferred. They may be added later when
first-party services need offline validation, but that feature must include an
approved claim contract, key identifiers, key rotation windows, revocation
limitations, and tests for signature and claim validation.

## Goals

- Choose an MVP access-token format.
- Preserve immediate revocation for active sessions.
- Keep token validation centralized and easy to reason about.
- Avoid JWT, JWKS, OpenID Connect, or OAuth-provider compatibility promises in
  the MVP.
- Keep implementation compatible with Go standard-library cryptographic,
  encoding, HTTP, and testing packages.
- Make future signed-token requirements explicit enough to avoid accidental
  token-format drift.

## Non-goals

- Implement OpenID Connect ID tokens.
- Implement OAuth 2.0 provider behavior.
- Publish JWKS, discovery metadata, or third-party client contracts.
- Support third-party service validation.
- Store plaintext access tokens.
- Add external token, assertion, mocking, or cryptographic dependencies without
  an approved ADR.
- Specify the database engine or migration workflow.

## Users and Stakeholders

- Browser users who sign in with GitHub and receive first-party credentials.
- First-party services that need to authenticate requests.
- Operators who revoke sessions and investigate token misuse.
- Maintainers who implement and test token issuance and validation.
- Security reviewers who need explicit handling for bearer tokens, keys, logs,
  expiry, and revocation.

## Token Model

The MVP token model has three identifiers:

- access token value: plaintext bearer secret returned to the client and never
  stored, logged, or used as a stable identifier
- token ID: non-secret identifier for the access token record, suitable for
  audit correlation after validation
- session ID: non-secret identifier for the login session and refresh-token
  family

The database stores the access token hash and safe metadata:

- token ID
- session ID
- user ID
- access token hash
- issued time
- expiry time
- revoked time, when revoked
- last validated time, if useful for operations
- optional client or service metadata that is safe to store

The database must not store plaintext access token values.

## Options Considered

| Option | Benefits | Costs / Risks | Determination |
| --- | --- | --- | --- |
| Opaque DB-backed token | Simple standard-library implementation, immediate revocation, minimal data exposure, centralized validation | Requires `go-auth` to be reachable for validation, adds database lookup per validation or cache window | Chosen for MVP |
| Signed self-contained token | Services can validate locally, lower validation latency, no lookup on every request | Revocation is hard before expiry, key rotation is required, claim contract becomes a compatibility promise, easy to drift into JWT/OIDC assumptions | Defer |

## Opaque Token Behavior

### Issuance

After successful GitHub OAuth callback and local session creation, `go-auth`
issues an access token and a refresh token.

The access token value must be generated from high-entropy randomness using Go
standard-library cryptographic randomness. The value should include enough
entropy that hashing the token with standard-library cryptographic primitives is
safe for lookup and comparison.

`go-auth` returns the plaintext access token only in the successful token
response or chosen delivery channel. After that response, only the hash remains
server-side.

### TTL

Access tokens must be short-lived. The MVP default is 15 minutes, and the
maximum allowed configured TTL is 1 hour.

The implementation must enforce:

- configured access-token TTL is positive
- configured access-token TTL has a maximum bound
- expiry is checked during service validation and future introspection
- expired tokens are rejected without echoing token values

### Revocation

Revocation operates at the token-session boundary unless a narrower token-only
revocation is explicitly added later.

When a token session is revoked:

- existing access tokens for the session are rejected
- refresh-token rotation for the session is rejected
- validation returns inactive status
- logs and errors identify the safe token ID or session ID only after a token
  has been validated or matched by hash

Revocation must not require waiting for access-token expiry.

### Validation Boundary

First-party services validate opaque tokens through a `go-auth` validation
boundary. The MVP implements an in-process auth service boundary and defers
HTTP introspection until service-to-`go-auth` authentication is specified.

The MVP validation result should expose only safe validation facts:

- active: whether the token is valid, unexpired, and not revoked
- subject user ID, when active
- token ID, when active
- session ID, when active
- expiry time, when active
- scopes or permissions, only if a later spec adds them

Inactive responses must not reveal whether the token was malformed, unknown,
expired, or revoked unless an operator-only surface explicitly needs that
distinction.

The service-to-`go-auth` authentication mechanism for HTTP introspection is not
defined here. It must be specified before an HTTP endpoint is implemented.

### Service Validation

First-party services must treat access tokens as bearer credentials and must
not parse opaque token values. They validate by:

1. extracting the bearer token from the approved request location
2. sending it to a `go-auth` validation boundary over an approved first-party
   channel
3. accepting the request only when validation returns active status and the
   expected user/session facts
4. logging only safe request and token metadata, never the bearer value

Services may cache active introspection results only within a bounded window
shorter than the access-token TTL. Any cache behavior must account for the fact
that cached validation can delay revocation.

## Signed Token Alternative

Signed self-contained tokens are not part of the MVP determination, but this
section records the minimum contract needed before they are accepted.

### Required Claims

A signed access token must contain the smallest useful set of claims:

- issuer: configured `go-auth` issuer
- subject: local user ID
- audience: intended first-party service or service group
- expiry time
- issued-at time
- not-before time, if needed
- token ID
- session ID

Optional claims require a spec update. Do not embed GitHub provider tokens,
email addresses, display names, private URLs, profile data, refresh-token
values, or authorization data that is not required by services.

### Validation

A service validating signed tokens must verify:

- signature
- supported algorithm
- key ID
- issuer
- audience
- expiry
- not-before, when present
- token ID and session ID shape
- revocation state, if revocation before expiry is required

If signed tokens are used without online revocation checks, the spec must accept
that revocation can be delayed until expiry. That tradeoff is not acceptable
for the MVP without further approval.

### Key Rotation

Signed tokens require a key-rotation contract before implementation:

- active signing key ID
- validation set containing current and previous keys
- maximum validation window for old keys
- startup validation that key material and key IDs are present by name only
- operator process for adding a new key, switching the signer, and retiring old
  keys
- tests proving old tokens validate during the rotation window and fail after
  retirement

Signing keys are runtime secrets. They must never be printed, persisted in
docs, committed as fixtures, or included in test output.

### Standard-Library Constraints

JWT and JWS support are not in the Go standard library as complete protocol
implementations. If the project chooses signed tokens, it must either:

- implement a small project-owned format using standard-library cryptographic
  primitives and a narrow compatibility contract, or
- approve an ADR for a dependency after explaining why the standard-library
  approach is insufficient

Do not introduce a JWT library, JOSE library, PASETO library, or assertion
framework as an incidental implementation detail.

## Safe Logging and Errors

Access-token values are protected data.

`go-auth` and first-party services must not log:

- `Authorization` header values
- access token values
- refresh token values
- GitHub provider token values
- signing keys
- request or response bodies for token endpoints

Safe log fields may include:

- token ID, only after validation or hash match
- session ID, only after validation or hash match
- user ID, when the request is authenticated
- outcome category such as active, inactive, expired, revoked, malformed, or
  unauthorized
- request ID and service name

Client-facing errors must not echo supplied token values or distinguish unknown
token values from malformed secret material in a way that helps token probing.

## Test Expectations

Implementation and future refactors must keep standard-library-only tests for:

- access-token issuance produces a non-empty bearer value and stores only its
  hash
- validation accepts an active unexpired token
- validation rejects unknown, malformed, expired, and revoked tokens
- revocation invalidates access tokens before TTL expiry
- refresh rotation does not require storing plaintext access tokens
- TTL minimum and maximum bounds are enforced
- token values and fake secrets do not appear in errors, responses, or logs
- inactive validation results do not leak token existence
- service validation uses an explicit boundary rather than parsing opaque token
  values

If signed tokens are later approved, add tests for:

- required claim validation
- issuer and audience mismatch
- expiry and not-before handling with an injected clock
- unsupported algorithm or key ID
- key rotation validation window
- rejection after old key retirement
- no signing key or bearer value appears in logs or failure messages

Tests must use synthetic values, injected clocks, deterministic readers where
useful, `net/http/httptest` for HTTP boundaries, and direct got/want assertions.
They must not call GitHub or any external network.

## Acceptance Criteria

- The MVP access-token format is documented as opaque and database-backed.
- The spec names token ID and session ID separately from the bearer token value.
- The spec requires plaintext access tokens to be returned once and never stored.
- Revocation behavior is defined for active token sessions.
- First-party service validation is defined through introspection or an
  equivalent `go-auth` boundary.
- Access-token TTL behavior has a 15-minute default and 1-hour maximum bound.
- Safe logging and error constraints cover bearer values, refresh tokens,
  provider tokens, and signing keys.
- Signed-token prerequisites are documented before any JWT, JWS, PASETO, JWKS,
  or local validation feature is implemented.
- Test expectations cover validation, revocation, expiry, redaction, and
  standard-library-only constraints.

## Follow-up Measurement

Before implementation approval, check that the token implementation plan can
answer:

- what database record represents an access token and session
- which endpoint or package validates access tokens for first-party services
- what the default and maximum access-token TTLs are
- how revocation is observed by services
- which tests prove token values are not logged or stored

After implementation, review failed auth logs and tests for leaked bearer values
or overly specific inactive-token responses.

## Open Questions

- What authenticates first-party services to a future HTTP introspection
  endpoint?
- Can first-party services cache introspection results, and what maximum cache
  duration is acceptable for revocation?
- Should token IDs be externally visible in future HTTP introspection responses,
  or limited to operator/audit surfaces?
- Should revocation apply only to a token session, or should individual access
  token revocation be supported?
- What scopes or permissions, if any, belong in MVP token validation responses?
- What future API-client delivery mode should expose access tokens outside the
  browser cookie flow?

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/spec/03-product-direction.md`
- `docs/security.md`
- `docs/testing.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
