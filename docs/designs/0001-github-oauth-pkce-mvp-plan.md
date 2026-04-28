---
id: 0001
title: GitHub OAuth PKCE MVP Implementation Plan
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "oauth", "pkce", "github", "testing"]
created: 2026-04-28
accepted: 2026-04-28
implemented:
superseded-by:
---

# Design 0001: GitHub OAuth PKCE MVP Implementation Plan

## Status

Accepted.

This design is an implementation plan for
`docs/spec/02-github-oauth-pkce-mvp.md`.

## Summary

Implement the GitHub OAuth + PKCE MVP as one browser-oriented auth service
slice. The main correctness proof should be HTTP-level integration tests using
`net/http/httptest`, a local fake GitHub provider, synthetic credentials, and
real SQLite storage semantics.

## Context

The first milestone makes `go-auth` an OAuth client and local session issuer.
The product behavior is described across these specs:

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/spec/07-access-token-format.md`

The repository has an initial GitHub OAuth start and callback implementation.
A Go module, `go-auth` command, `GET /healthz`, OAuth routes, SQLite
persistence, and HTTP integration tests now exist. Refresh, revoke, and
access-token validation remain to be implemented. Future auth implementation
must follow the standard-library quality bar: direct Go, minimal dependencies,
standard-library tests, and explicit auth protocol steps.

GitHub's OAuth App web flow documents PKCE parameters for OAuth Apps, including
S256 `code_challenge` values and `code_verifier` token exchange parameters. The
MVP can therefore test the provider protocol shape locally without contacting
GitHub in normal tests.

This design owns implementation mechanics that should not be repeated in the
RFD-style spec: phase order, test harness shape, fake-provider behavior,
storage contract tests, and unresolved technical choices that must be approved
before code lands.

## Mental Model

The MVP is a state machine over three boundaries:

- browser HTTP requests and cookie state
- GitHub OAuth provider requests
- durable local storage

Most defects that matter cross at least one of those boundaries. The main tests
should therefore drive the service like a browser would and observe HTTP
responses, provider requests, cookies, and persisted session state.

The fake GitHub provider is not a mock of internal behavior. It is a local HTTP
server that speaks the small subset of GitHub OAuth needed by the MVP:

- authorization redirects with `code` and `state`
- token exchange with `code_verifier`
- user identity response keyed by GitHub numeric user ID

Small unit tests still belong around pure, security-sensitive atoms when they
are clearer than reaching them through HTTP.

Key invariants:

- normal tests do not reach the real GitHub network
- tests use synthetic tokens, identities, secrets, and provider responses
- bearer values, OAuth codes, state values, PKCE verifiers, and provider tokens
  do not appear in responses, logs, errors, fixtures, or docs
- OAuth flows are single-use
- refresh-token rotation has one winner
- replay revokes the affected token family
- browser credentials are delivered through secure HTTP-only cookies

## Goals / Non-goals

### Goals

- Define the implementation order for spec 02.
- Make HTTP-level integration tests the primary correctness boundary.
- Keep normal local and CI tests deterministic, secret-free, and network-free.
- Preserve standard-library-only test style.
- Identify decisions that must be approved before code lands.
- Keep future API-client and OIDC-provider behavior out of the MVP.

### Non-goals

- Add product code in this design.
- Choose the database engine in this design.
- Add JSON token delivery for browser login.
- Add live GitHub tests to the normal test command.
- Add external assertion, mocking, snapshot, or test framework dependencies.
- Add OAuth provider, OpenID Connect provider, JWKS, or ID token behavior.

## Decision

Use an integration-first testing strategy for the implementation of spec 02.

The normal test suite should be `go test ./...` once the module exists. It must
not require real GitHub credentials, real provider calls, external networks, or
machine-local production state.

The main suite should exercise the real HTTP handlers with `httptest`:

```text
browser client -> go-auth httptest server -> fake GitHub httptest server -> storage
```

The fake GitHub server should record and validate provider-facing requests:

- authorization request includes `client_id`, `redirect_uri`, `state`,
  `code_challenge`, and `code_challenge_method=S256`
- token exchange includes the callback `code` and matching `code_verifier`
- user identity fetch uses the fake provider access token

The service should be configurable so tests can point GitHub authorization,
token, and user endpoints at the fake provider without changing product logic.

Storage tests should be contract tests. They should prove auth semantics, not
only row creation:

- OAuth flow lookup and consumption are single-use
- user and GitHub account upsert is unique by GitHub numeric ID
- refresh-token plaintext is never stored
- refresh-token rotation updates hash and generation atomically
- concurrent refresh attempts have one winner
- replay revokes the affected token family

Small unit tests should be limited to pure logic that remains clearer outside
the HTTP flow:

- PKCE challenge generation
- redirect-target validation
- cookie attribute construction
- token hashing and comparison
- TTL and config validation

An optional live GitHub smoke check may exist later, but it must be explicit,
manual or opt-in, secret-safe, and excluded from `go test ./...`.

## Operability and Observability

The implementation should expose `GET /healthz` for process liveness without
revealing provider, database, token, or secret state.

Logs and events may include safe operation names, provider name, request
correlation ID, local user ID after authentication, token ID after validation,
session ID after validation, and safe error classes.

Logs and events must not include:

- OAuth authorization codes
- GitHub access tokens
- access tokens
- refresh tokens
- refresh-token hashes
- client secrets
- PKCE verifiers
- plaintext OAuth state values
- cookie headers
- authorization headers
- request or response bodies for token endpoints

Live GitHub smoke testing, if added, should be an operator runbook or explicit
command. It should validate only that the configured GitHub OAuth app can
complete a login and return safe metadata. It should not print tokens or rely on
private account data.

## Stability and Compatibility

The stable MVP contracts are the HTTP endpoints, cookie behavior, OAuth flow
semantics, token-session lifecycle, and secret-safety guarantees described in
the specs.

The package structure is not a public compatibility promise. Internal packages
may change as long as the approved HTTP behavior, storage invariants, and tests
remain intact.

The database schema becomes operationally significant once migrations exist.
SQLite and the migration approach are recorded in
`docs/designs/0002-sqlite-persistence.md`.

## Spec Impact

`docs/spec/02-github-oauth-pkce-mvp.md` should stay focused on product and
behavior:

- what user workflow the MVP supports
- what `go-auth` owns versus what GitHub owns
- which endpoints exist and what they mean
- which token-session and security invariants must hold
- which behavior is explicitly out of scope

This design should carry the implementation-specific detail:

- normal test command and test harness shape
- fake GitHub provider expectations
- storage contract tests
- implementation phase order
- live GitHub smoke-test policy
- blocking technical decisions before code lands

## Alternatives Considered

### Unit-test-heavy implementation

- benefits: fast feedback and narrow failures
- drawbacks: risks proving helpers instead of auth behavior; weaker coverage
  of cookies, redirects, provider exchange, persistence, and secret redaction
- decision: reject as the primary strategy

### Real GitHub in normal integration tests

- benefits: highest provider fidelity
- drawbacks: requires real secrets and accounts; depends on external network;
  creates flaky CI; risks leaking provider data
- decision: reject for normal local and CI tests

### Mock GitHub client interface

- benefits: easy to script success and failures
- drawbacks: can drift from HTTP request shape; hides PKCE and provider
  contract details
- decision: use a fake HTTP provider instead

### Browser JSON token delivery tests

- benefits: easy response assertions for access and refresh token values
- drawbacks: contradicts the cookie-first browser contract and increases token
  exposure surface
- decision: reject for the browser MVP

## Implementation Plan

- **Phase 0: Approve blocking decisions** - choose access-token TTL,
  refresh-token family TTL, PKCE verifier protection, CSRF construction, cookie
  names and paths, and any introspection authentication needed for the MVP.
- **Phase 1: Establish the Go skeleton** - create the module, define
  development commands, add config loading, add a thin command entry point, and
  expose `GET /healthz`.
- **Phase 2: Build the OAuth start and callback path** - implement GitHub start
  redirect, durable OAuth flow creation, callback validation, fake-provider
  token exchange, GitHub identity fetch, user/account upsert, and credential
  cookie issuance.
- **Phase 3: Build token-session lifecycle** - implement refresh-token hashing,
  rotation, replay handling, revoke/logout, cookie replacement, cookie clearing,
  and secret-safe failures.
- **Phase 4: Build access-token validation boundary** - implement opaque access
  token storage and validation through the approved first-party boundary.
- **Phase 5: Add operator-facing polish** - add cleanup behavior, redaction
  tests, startup validation, and an optional live GitHub smoke runbook.

Each implementation phase should land with its HTTP-level integration tests.
Do not defer the fake-GitHub harness or redaction assertions to the end.

## Blocking Decisions

These decisions are resolved in `docs/designs/0003-oauth-runtime-decisions.md`:

- PKCE verifier protection between login start and callback
- default and maximum access-token TTL
- refresh-token family TTL
- CSRF construction for refresh and revoke
- credential cookie names, paths, and local-development `Secure` behavior
- first-party access-token validation boundary and whether introspection is in
  the first implementation slice

SQLite and project-owned migrations are recorded in
`docs/designs/0002-sqlite-persistence.md`. Persistence tests still need to
prove the same single-use and rotation semantics that production will rely on.

## Testing Plan

The first full-flow test should prove the browser login path:

1. call `GET /oauth/github/start`
2. assert the redirect points at the fake GitHub authorization endpoint
3. assert the redirect contains `state`, S256 `code_challenge`, and safe
   redirect parameters
4. simulate GitHub callback with the issued `code` and `state`
5. assert `go-auth` exchanges the code with the matching `code_verifier`
6. assert `go-auth` fetches synthetic GitHub user identity
7. assert local user, OAuth account, token session, access token, and refresh
   token records exist through safe observation
8. assert the response sets HTTP-only credential cookies
9. assert token values are absent from response body, redirect URLs, logs, and
   errors

The refresh/revoke flow should be tested through HTTP:

1. start from a logged-in test session
2. call `POST /oauth/token/refresh` with refresh cookie and CSRF proof
3. assert refresh token and access token cookies are replaced
4. replay the previous refresh token
5. assert replay is rejected and the affected token family is revoked
6. call `POST /oauth/token/revoke`
7. assert cookies are cleared and future refresh fails safely

Persistence tests should use the selected engine or an isolated test database
that preserves the same transaction semantics. In-memory fakes may supplement
handler tests only when they preserve the real storage contract being tested.

## Consequences

### Positive

- The main tests exercise the behavior users and services depend on.
- Fake provider tests preserve protocol visibility without real GitHub secrets.
- Redaction and cookie behavior become part of the default suite.
- Unit tests stay useful without becoming the main proof of auth correctness.

### Negative

- The first implementation needs a real test harness early.
- Database engine choice blocks durable persistence tests.
- HTTP integration tests require careful setup to keep failures readable.
- Concurrency tests depend on the selected storage transaction behavior.

## Open Questions

- What are the default and maximum access-token TTLs?
- What is the refresh-token family TTL?
- How should PKCE verifier material be protected between start and callback?
- What exact CSRF construction should protect refresh and revoke?
- What final cookie names and paths should the service use?
- Does spec 02 need access-token introspection in the first implementation
  slice, and if so how are first-party services authenticated?
- Should the live GitHub smoke check be a runbook only, or an opt-in Go test
  guarded by environment variables?

## Design Drift

This design no longer fits if:

- the MVP stops being browser-first
- token delivery changes from HTTP-only cookies to JSON responses
- the project becomes an OAuth or OpenID Connect provider
- first-party services require offline validation of signed access tokens
- normal tests need real GitHub credentials or external networks
- storage cannot provide the single-use and single-winner semantics required by
  OAuth flows and refresh-token rotation

## Future Work

- API-client or CLI token acquisition.
- Device authorization flow.
- Signed access tokens and key rotation.
- OpenID Connect provider behavior.
- GitHub organization or team restrictions.
- User-wide session revocation and account-protection policy.
- Browser frontend acceptance tests, if a frontend is added.

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/spec/07-access-token-format.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/testing.md`
- `docs/security.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
- GitHub OAuth App authorization docs:
  `https://docs.github.com/apps/building-oauth-apps/authorizing-oauth-apps`
