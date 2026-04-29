# Project Architecture

`go-auth` is an early Go authentication product for signing users in through
upstream OAuth providers.

Current state: the first GitHub OAuth slice exists. It has a command layer,
runtime auth configuration, HTTP server wiring, `GET /healthz`, `GET /readyz`,
GitHub login and callback routes, first-party access-token validation, SQLite
schema migrations, encrypted PKCE verifier storage, local user/account upsert,
and browser credential cookie issuance. Refresh-token rotation, replay
revocation, and browser logout are implemented with CSRF proof and
present-Origin checks. Opaque access-token validation exists as an in-process
auth service boundary and as a first-party HTTP endpoint when service bearer
authentication is configured.

## System Context

The current architecture serves the first upstream OAuth login slice: GitHub
login creates a local user session. It is not an OAuth authorization server or
OpenID Connect provider.

Primary intended users are:

- browser users signing in with GitHub
- first-party services that trust credentials issued by `go-auth`
- developers and agents validating auth behavior in a checkout
- maintainers deciding which auth features should become durable product
  contracts
- security reviewers who need explicit reasoning for auth decisions

External systems and runtime boundaries include:

- the local operating system and process environment
- HTTP clients
- GitHub OAuth endpoints
- downstream services that validate `go-auth` credentials
- a future secret manager
- SQLite persistence
- future upstream OAuth provider integrations

## High-Level Architecture

The implementation should stay small and explicit. Current and candidate
boundaries:

- command layer: process startup and dependency wiring
- config layer: runtime environment loading and validation
- secret primitive layer: high-entropy URL-safe secret generation and lookup
  hashing
- GitHub provider client layer: authorization URL construction, code exchange,
  and user fetch
- session layer: local token-session DTOs, token issuance, token names, and
  refresh/logout classifications
- auth layer: OAuth flow state, PKCE mechanics, orchestration across request
  state, provider calls, session state, storage, and HTTP responses
- HTTP layer: routing, request parsing, status codes, and JSON responses
- storage layer: users, GitHub account links, OAuth flows, and token sessions

The command, config, HTTP, auth, GitHub provider, and SQLite storage boundaries
exist today for the GitHub login, callback, refresh, logout, and in-process
access-token validation paths.

## HTTP Surface

Implemented:

- `GET /healthz`
- `GET /readyz`
- `GET /login/github`
- `GET /login/github/callback`
- `POST /access-token/validate`
- `POST /session/refresh`
- `DELETE /session`

These are browser login, local session, and first-party validation endpoints.
They are not OAuth authorization-server endpoints.

## Request / Data Flow

Implemented health check flow:

1. client calls `GET /healthz`
2. the HTTP handler returns `200 OK`
3. the response body is `ok`
4. the handler does not inspect or disclose provider, database, token, or secret
   state

Implemented readiness check flow:

1. client calls `GET /readyz`
2. the HTTP handler verifies auth wiring and SQLite reachability
3. the response is `200 ready` or `503 not ready`
4. the handler does not disclose provider, database, token, secret, or SQL
   details

Implemented GitHub login flow:

1. client starts GitHub login
2. `go-auth` stores a durable OAuth flow with encrypted PKCE verifier material
3. `go-auth` redirects to GitHub with `state` and S256 `code_challenge`
4. callback validates and consumes the flow once
5. `go-auth` exchanges the authorization code with GitHub using the verifier
6. `go-auth` fetches GitHub identity
7. SQLite stores or updates the local user and GitHub account link
8. SQLite rejects disabled local users before new token-session rows are
   created
9. SQLite stores token-session and access-token hashes
10. the response sets HTTP-only access and refresh cookies and a readable CSRF
   cookie

Implemented token-session flow:

1. refresh requests present the refresh cookie, echo the CSRF cookie through
   `X-CSRF-Token`, and pass the configured public-origin check when `Origin` is
   present
2. SQLite verifies the current refresh-token hash and CSRF hash in one storage
   transition
3. successful refresh marks the previous generation used, stores the next
   refresh-token hash, increments the generation, and stores a new access-token
   hash
4. replay of a rotated refresh token revokes the affected token family
5. logout requests pass the same present-Origin and CSRF checks, mark the
   current token family revoked, and clear browser cookies

Implemented access-token validation flow:

1. an internal caller presents an opaque access token to the auth service
2. malformed token values return an inactive result without a storage lookup
3. SQLite validates the access-token hash against access-token, token-session,
   and user state
4. active results include safe user, token, session, and expiry metadata
5. inactive results do not reveal whether the token was unknown, expired,
   revoked, attached to a revoked session, or attached to a disabled user

Implemented first-party HTTP validation flow:

1. a trusted first-party service calls `POST /access-token/validate`
2. the service authenticates with `Authorization: Bearer <service-token>`
3. the request body carries the user access token as JSON
4. `go-auth` validates the token through the same auth service boundary
5. active responses include safe local user, session, token, and expiry
   metadata
6. inactive responses return only `active: false`

## Major Components

### Command Layer

Implemented responsibility: process startup, dependency wiring, the default
HTTP server command, and local storage operator commands such as
`go-auth schema-version`, `go-auth cleanup`, `go-auth events`,
`go-auth revoke-user-sessions`, `go-auth disable-user`, and
`go-auth enable-user`.

### Config Layer

Implemented responsibility: load and validate runtime address, SQLite path,
public origin, GitHub OAuth configuration, encryption key material, optional
service-token material, and cookie security mode without printing raw secret
values. Insecure cookie mode is accepted only for plain HTTP localhost or
loopback development origins. Storage-only commands load only the SQLite path
they need.

### Auth Layer

Implemented responsibility: orchestrate GitHub login and callback
behavior, provider calls, local session creation, refresh-token rotation, CSRF
proof and Origin checking, replay handling, logout, cookie delivery, and
in-process opaque access-token validation. The auth constructor also rejects
insecure cookie mode for non-local public origins so direct package wiring keeps
the same safety invariant as command configuration.

The auth layer should not own reusable resource clients or token-session
primitives. Provider HTTP calls, high-entropy secret generation, and
token-session DTOs belong in smaller packages with explicit APIs.
For the GitHub-only MVP, PKCE and OAuth flow records are not standalone
packages; they are small mechanics of the auth flow. Extract them only when a
second provider or caller makes them a real reusable API.

### Primitive and Provider Packages

Implemented responsibility: expose reusable internal APIs for GitHub provider
calls, high-entropy secret handling, and token-session state.

These packages are intentionally under `internal/`. They are not external
module contracts, but within this repository they are component APIs and should
be reviewed as package boundaries.

### HTTP Layer

Implemented responsibility: endpoint routing for `GET /healthz`,
`GET /readyz`, `GET /login/github`, `GET /login/github/callback`,
`POST /access-token/validate`, `POST /session/refresh`, and
`DELETE /session`, including status codes and safe error responses.

## Data Model

SQLite is the accepted persistence engine. The current schema creates:

- local users
- GitHub OAuth accounts
- OAuth flow state
- token sessions
- access and refresh token metadata
- safe session lifecycle events

Any password, additional upstream provider, OIDC provider, operator account
lifecycle beyond local disablement, enablement, and session revocation, or
general audit model beyond the MVP needs a spec and likely an ADR before
implementation.

## Operational Concerns

Security constraints are central:

- provider secrets, OAuth codes, PKCE verifiers, state values, bearer tokens,
  password material, and protected user data must never be printed, persisted,
  logged, or committed
- runtime secrets should be supplied through approved environment or secret
  manager mechanisms
- health and readiness checks must not disclose secret state
- failure behavior must be safe and testable

Operators can run `go-auth schema-version` with only `GO_AUTH_DATABASE_PATH`.
The command runs known migrations and prints the current schema version as a
single safe aggregate value.

Operators can run `go-auth cleanup` with only `GO_AUTH_DATABASE_PATH`. Cleanup
applies fixed MVP retention windows once, prints aggregate deletion counts, and
does not expose row data.

Operators can run `go-auth events` with the same storage-only configuration to
read bounded safe session lifecycle events as newline-delimited JSON.

Operators can run `go-auth revoke-user-sessions -user-id USER_ID` with the same
storage-only configuration to mark every non-revoked token session for one
local user as `operator_revoke` and revoke associated access-token rows.

Operators can run `go-auth disable-user -user-id USER_ID` with the same
storage-only configuration to set `users.disabled_at`, mark every non-revoked
token session as `operator_revoke`, and revoke associated access-token rows.

Operators can run `go-auth enable-user -user-id USER_ID` with the same
storage-only configuration to clear `users.disabled_at` without reviving old
revoked token sessions or access tokens.

## Build and Runtime Boundaries

The deployable unit is the `go-auth` command:

```bash
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

The build uses `github.com/mattn/go-sqlite3`, so cgo and a C compiler are
required.

## References

- `docs/spec/01-introduction.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/03-product-direction.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/designs/0005-reusable-package-boundaries.md`
- `docs/security.md`
- `docs/development.md`
