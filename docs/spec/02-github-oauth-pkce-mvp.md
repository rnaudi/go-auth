+++
title = "GitHub OAuth PKCE MVP"
weight = 2
status = "draft"
authors = ["arnau.diaz"]
labels = ["auth", "oauth", "pkce", "github", "mvp"]
discussion = ""
+++

# Spec: GitHub OAuth PKCE MVP

## Summary

`go-auth` should begin with one vertical slice of its long-term product
direction: browser identity intake through GitHub and local session issuance.

The MVP lets a browser user sign in with GitHub using OAuth 2.0 Authorization
Code flow with PKCE. After GitHub proves the user's identity, `go-auth`
creates or updates local user records, creates a local token session, and
issues first-party access and refresh tokens for services that trust
`go-auth`.

This is not an OAuth authorization server, not an OpenID Connect provider, and
not a password-auth system. GitHub is the upstream OAuth provider. `go-auth`
owns only local identity records, account linkage, session state, and
first-party token issuance.

## Status

Draft.

This RFD-style spec defines the first product slice and the behavior current
and future implementations must preserve. It supersedes the earlier
service-token-only direction for the first slice. The current implementation
state is recorded below in "Standard and Current Condition".

- Authors: arnau.diaz
- Discussion: none yet
- Labels: auth, oauth, pkce, github, mvp

## Determinations

### Keep the Upstream-Provider Boundary

This MVP is the first upstream OAuth login provider described in
`docs/spec/03-product-direction.md`.

The public HTTP surface should use login and session language because the
service receives upstream GitHub login and creates local sessions. It must not
expose `/oauth2/auth`, `/oauth2/token`, `/oauth2/revoke`,
`/oauth2/introspect`, OIDC discovery, JWKS, or similar authorization-server
endpoints as part of this work. First-party token validation uses the
project-owned `POST /access-token/validate` endpoint instead.

This keeps the first slice useful without pretending `go-auth` is an OAuth or
OIDC provider.

### Build the GitHub OAuth Client First

The MVP supports one login provider: GitHub.

The GitHub integration should be concrete. Do not introduce a provider
abstraction until a second provider creates real duplication. The first
slice should make the GitHub protocol steps readable from local context.

### Require Authorization Code Flow with PKCE

Every login attempt uses OAuth 2.0 Authorization Code flow with PKCE.

For each login start, `go-auth` generates:

- a high-entropy `state`
- a high-entropy PKCE `code_verifier`
- an S256 `code_challenge`

For each callback, `go-auth` validates `state`, finds the matching unexpired
flow record, and sends the matching `code_verifier` when exchanging the
authorization code with GitHub.

### Issue Local Token Sessions

GitHub proves the user's provider identity. GitHub tokens are not the
credentials consumed by first-party services.

After a successful GitHub callback, `go-auth` issues:

- an access token: short-lived bearer credential for first-party services
- a refresh token: longer-lived bearer credential used only to obtain a new
  access token
- a token session ID: stable server-side identifier for session lookup,
  revocation, audit, and refresh rotation

### Store Refresh Tokens Hashed

Refresh token plaintext is shown to the client only once. The database stores a
hash of the token, never the token value.

The refresh token must contain enough random entropy that a standard-library
cryptographic hash is acceptable for lookup. If implementation later needs a
different primitive, that decision belongs in an ADR before implementation
changes land.

### Keep the MVP Outside OIDC Provider Scope

The MVP does not implement OpenID Connect discovery, JWKS, ID tokens, dynamic
client registration, third-party relying-party behavior, or OAuth authorization
server behavior.

GitHub's OAuth web flow does not give `go-auth` an ID token. If `go-auth`
later mints `id_token` values or exposes OIDC provider metadata, that is a
separate provider commitment and needs a follow-up spec and ADR.

For this MVP, "token session ID" means a local session identifier, not an OIDC
ID token.

### Require Durable Server-Side State

The MVP requires a database. OAuth flows and refresh-token sessions need
durable state for expiry, replay defense, revocation, and account linkage.

SQLite is the first database engine, as recorded in
`docs/designs/0002-sqlite-persistence.md`.

### Prefer Standard-Library-First Implementation

The implementation should follow the standard-library quality bar:

- minimal production dependencies
- explicit protocol steps
- predictable errors
- no framework-shaped OAuth abstraction in the first provider
- reusable package APIs for the provider HTTP client, secret handling, and
  token-session primitives
- PKCE and OAuth state mechanics kept close to the GitHub auth flow until a
  second caller proves they need a package
- tests written with the Go standard library by default

## Context

The project needs a useful authentication slice before it grows token
formats, password auth, admin operations, provider abstractions, or API-client
flows. GitHub OAuth is a narrow first slice because it delegates primary
identity proofing to a real provider while forcing `go-auth` to define its
local security boundary.

The hard parts for the MVP are local:

- redirect flow correctness
- state and PKCE handling
- local user and provider-account linkage
- token-session creation
- access and refresh token issuance
- refresh-token hashing and rotation
- safe failure behavior

The spec follows the useful parts of Oxide RFDs: make determinations explicit,
describe standard and current condition, specify flows, call out database
implications, and leave unresolved choices visible.

## Standard and Current Condition

Standard condition:

- a browser user can start GitHub login from `go-auth`
- `go-auth` redirects the user to GitHub with `state` and S256 PKCE challenge
- GitHub redirects back to a configured callback with `code` and `state`
- `go-auth` verifies the callback against a durable OAuth flow record
- `go-auth` exchanges the authorization code with the matching PKCE verifier
- `go-auth` fetches the GitHub user identity using the provider access token
- `go-auth` upserts a local user and linked GitHub OAuth account
- `go-auth` creates a local token session
- the browser client receives short-lived access and refresh credentials using
  secure HTTP-only cookies
- refresh token values are stored hashed, not plaintext
- token values, provider credentials, OAuth codes, state values, and PKCE
  verifiers do not appear in logs, errors, tests, fixtures, or docs

Current condition:

- the repo has an initial GitHub login and callback implementation
- a Go module, `GET /healthz`, and SQLite persistence exist
- the callback creates local user/account rows, token-session rows, and
  credential cookies
- SQLite is the accepted database engine
- refresh-token rotation, replay revocation, and current-session logout are
  implemented
- opaque access-token validation is implemented through the auth service
  boundary
- quality guidance requires standard-library-first Go and
  standard-library-only tests by default

## Goals

- Implement GitHub OAuth login with Authorization Code flow and PKCE.
- Persist local user identity and GitHub account linkage.
- Persist in-progress OAuth flow state safely.
- Issue first-party access and refresh tokens after successful login.
- Store refresh tokens hashed.
- Support refresh-token rotation.
- Provide a logout path for the current token session.
- Keep provider credentials and issued token values out of logs and errors.
- Keep implementation standard-library-first and tests standard-library-only by
  default.

## Non-Goals

- Password login.
- User registration independent of GitHub.
- Multiple upstream OAuth providers.
- OAuth authorization server behavior.
- OpenID Connect provider behavior.
- OAuth-standard authorization, token, revocation, introspection, discovery, or
  JWKS endpoints.
- RFC 7662 token introspection compatibility.
- OIDC ID tokens.
- JWT/JWKS/discovery endpoints, unless a future token-format decision requires
  one explicitly.
- Dynamic client registration.
- Long-lived GitHub token storage beyond what the MVP explicitly needs.
- Production deployment topology.
- Secret management beyond reading configured runtime secrets safely.

## Users and Stakeholders

- Browser users signing in with GitHub.
- First-party services that trust `go-auth` access tokens.
- Maintainers responsible for auth correctness and operational safety.
- Security reviewers who need durable reasoning about token and provider
  handling.
- Future implementers who need enough spec detail to write code without
  inventing protocol behavior during implementation.

## Core Domain Model

- User: local person identity known to `go-auth`.
- OAuth account: link between a local user and a GitHub account.
- OAuth flow: in-progress login attempt containing state, PKCE verifier
  material, redirect target, expiry, and consumed status.
- Token session: server-side record for a login session and refresh-token
  family.
- Access token: short-lived bearer credential issued by `go-auth`.
- Refresh token: bearer credential used to rotate and mint new access tokens.
- Token session ID: stable server-side identifier for session lookup,
  revocation, audit, and refresh rotation.
- Provider access token: GitHub token used by `go-auth` to fetch user identity.

## HTTP Surface

This section names the expected endpoints and behavior. Exact request and
response encoding can change during implementation design, but the behavior
must remain covered.

These endpoints are browser login and local session endpoints. GitHub OAuth
provider URLs are outbound calls made by the GitHub client; they are not
`go-auth` public endpoints.

### Start GitHub Login

```text
GET /login/github?redirect_uri=<relative-or-allowed-url>
```

Behavior:

- validate the optional post-login redirect target
- reject open redirects
- create an OAuth flow record
- generate `state`, PKCE `code_verifier`, and S256 `code_challenge`
- store only lookup-safe flow material
- redirect to GitHub's authorization endpoint

The GitHub authorization URL includes:

- `client_id`
- `redirect_uri`
- `scope`
- `state`
- `code_challenge`
- `code_challenge_method=S256`

The MVP should request the narrowest GitHub scopes needed to identify the user.

### GitHub Callback

```text
GET /login/github/callback?code=<code>&state=<state>
```

Behavior:

- reject missing `code` or `state`
- validate `state` against an unexpired OAuth flow record
- reject missing, expired, consumed, or mismatched flow records
- exchange the authorization code and matching PKCE verifier with GitHub
- validate the GitHub token response enough to use the provider access token
- fetch GitHub user identity
- upsert the local user and GitHub OAuth account
- create a token session
- issue a first-party access token and refresh token
- mark the OAuth flow consumed
- redirect to the approved post-login target after setting browser credential
  cookies

Callback failures must return a generic login failure and must not echo the
authorization code, plaintext state, PKCE verifier, provider token, access
token, or refresh token.

### Refresh

```text
POST /session/refresh
```

Behavior:

- accept the current refresh token through the refresh cookie
- hash the presented refresh token for lookup
- reject missing, expired, revoked, or already-rotated tokens
- rotate the refresh token
- issue a new access token
- update token-session metadata
- replace the browser credential cookies

Refresh must not extend disabled users or revoked sessions.

### Delete Current Session

```text
DELETE /session
```

Behavior:

- authenticate the current token session
- revoke the current session or refresh-token family
- clear cookies when cookie delivery is selected
- return success without exposing token values

### Health

```text
GET /healthz
```

Behavior:

- report process liveness
- do not disclose secret, provider, database, or token state

### Readiness

```text
GET /readyz
```

Behavior:

- report whether the service is ready to receive traffic
- check local auth wiring and SQLite reachability
- do not call GitHub
- do not disclose secret, provider, database, SQL, row, or token state

## Flows

### Login Flow

1. Browser requests `/login/github`.
2. `go-auth` validates the post-login redirect target.
3. `go-auth` creates an OAuth flow with short expiry.
4. `go-auth` redirects the browser to GitHub with `state` and PKCE challenge.
5. GitHub authenticates the user and redirects to the configured callback.
6. `go-auth` validates `state` and loads the matching OAuth flow.
7. `go-auth` exchanges `code` and `code_verifier` with GitHub.
8. `go-auth` fetches GitHub user identity.
9. `go-auth` upserts the local user and GitHub OAuth account.
10. `go-auth` creates a token session.
11. `go-auth` issues a short-lived access token and refresh token.
12. `go-auth` marks the OAuth flow consumed.
13. Browser receives credential cookies and lands on the approved redirect
    target.

### Refresh Flow

1. Client presents a refresh token.
2. `go-auth` hashes the token and looks up the token session.
3. `go-auth` rejects expired, revoked, missing, or already-rotated tokens.
4. `go-auth` rotates the refresh token.
5. `go-auth` issues a new access token.
6. `go-auth` records last-use and rotation metadata.
7. Client receives replacement credentials through secure HTTP-only cookies.

### Logout Flow

1. Client requests deletion of the current session.
2. `go-auth` authenticates the token session.
3. `go-auth` marks the session or refresh-token family revoked.
4. Future refresh attempts for that session fail.
5. `go-auth` clears cookies when cookie delivery is selected.

### Failure Flow

OAuth and token failures return safe, generic errors. The service may log an
error class, operation name, provider name, local user ID after identity is
established, and non-secret session identifier. It must not log or return
bearer values or OAuth proof material.

## Token Delivery Mode

Browser token delivery is cookie-first for the MVP, as specified in
`docs/spec/04-session-and-token-delivery.md`.

The OAuth callback sets secure HTTP-only credential cookies for browser clients.
Browser OAuth and refresh responses must not include access-token or
refresh-token values in JSON, HTML, URLs, or redirects. JSON token responses,
CLI login, and API-client credential delivery are deferred to a later explicit
spec.

## Persistent State

The MVP requires durable state for local users, linked GitHub accounts,
in-progress OAuth flows, and token sessions.

The behavioral requirements are:

- local users are stable identities owned by `go-auth`
- GitHub account links use GitHub's stable numeric user ID as the provider key
- OAuth flow state is short-lived and single-use
- plaintext OAuth state values are not stored
- PKCE verifier material is protected while it is needed for the callback
- refresh token plaintext is never stored
- refresh-token rotation makes replay visible
- replayed refresh tokens revoke the affected token family
- disabled users cannot create new login sessions or refresh existing sessions
- revoked sessions cannot refresh

The detailed storage model, migration mechanics, cleanup behavior, and database
engine belong in the persistence spec and implementation designs, not this
MVP spec.

## GitHub Identity Mapping

Use GitHub's stable numeric user ID as the provider account key.

The local user display name and email are profile metadata, not stable identity
keys. GitHub login names can change and must not be the durable account
identifier.

The MVP should fetch only the identity data needed to create a local user and
account link. If email is required, the spec or ADR must say whether `go-auth`
requires verified email and whether it calls GitHub's emails endpoint.

## Security

### Runtime Secrets

GitHub client secret values and any token signing or session secret material
are runtime secrets. They may be read from configuration, but they must never
be committed, logged, returned in errors, or stored in tests.

The spec may name environment variables, but not values.

### Redirect URI Boundaries

The OAuth callback redirect URI must be configured explicitly.

Post-login redirect targets must be relative paths or match an allowlist. Open
redirects are auth vulnerabilities and are not allowed.

### State and PKCE

State and PKCE values must be generated with cryptographically secure random
bytes.

State validates the browser round trip and protects against callback confusion.
PKCE binds the authorization code exchange to the login flow that started it.

State is single-use. OAuth flow records expire quickly.

### Provider Tokens

The provider access token is used to fetch GitHub identity for the login flow.
The MVP should not store long-lived GitHub tokens unless a later decision says
why storage is required.

Provider tokens are bearer credentials. They must not be logged, exposed to
clients, committed as fixtures, or treated as first-party access tokens.

### Local Tokens

Access tokens are short-lived bearer credentials. Refresh tokens are
longer-lived bearer credentials that rotate.

Invalid token, OAuth, or refresh requests must not echo supplied secret values.
Refresh token values are stored hashed, never plaintext.

### Logging and Errors

Logs and errors may include:

- high-level operation names
- safe provider name
- local user ID after identity is established
- token session ID when it is not itself a bearer secret
- error class

Logs and errors must not include:

- OAuth authorization codes
- GitHub access tokens
- client secrets
- access tokens
- refresh tokens
- PKCE verifiers
- plaintext state values

## Testing Strategy

Tests use Go standard-library test packages by default. Persistence tests may
exercise the approved SQLite driver.

The implementation must be testable without real GitHub credentials, real
GitHub network calls, real bearer tokens, production data, or external test
frameworks.

Behavioral coverage must include:

- GitHub login and callback behavior
- state and PKCE validation
- redirect-target rejection
- GitHub identity mapping by numeric user ID
- local user and account linkage
- token-session creation
- refresh-token rotation and replay handling
- logout behavior
- cookie delivery behavior
- safe errors that do not include token, OAuth, PKCE, or provider values

Detailed validation mechanics belong in implementation design.

## Acceptance Criteria

- Login start creates a short-lived OAuth flow and redirects to GitHub with
  `state` and S256 PKCE challenge.
- Login start rejects unsafe post-login redirect targets.
- Callback rejects missing, expired, consumed, or mismatched state.
- Callback exchanges the authorization code using the matching PKCE verifier.
- Callback fetches GitHub user identity using the provider access token.
- Callback upserts local user and GitHub OAuth account by GitHub numeric user
  ID.
- Successful callback creates a local token session.
- Successful callback issues an access token and refresh token using the chosen
  delivery mode.
- Refresh rotates the refresh token and issues a new access token.
- Reuse of a rotated refresh token is rejected and handled as suspicious.
- Logout prevents future refresh for that token session.
- Provider secrets and bearer token values are absent from logs, errors, tests,
  fixtures, and docs.
- The implementation does not add OAuth authorization-server or OIDC provider
  endpoints or behavior.

## Options Considered

| Option | Benefits | Costs / Risks | Determination |
| --- | --- | --- | --- |
| GitHub OAuth + PKCE first | Useful MVP, real identity provider, exercises DB/session design | Requires DB and provider fixtures | Preferred |
| Service-token issuer first | Smallest implementation | Does not validate login or user model needs | Superseded by this slice |
| Password auth first | No external provider dependency | Requires password lifecycle, reset, abuse, and storage design | Reject for MVP |
| Full OIDC provider first | Standards-oriented from day one | Large compatibility and security surface | Reject for MVP |

## Open Questions

- Should the MVP require GitHub verified email?
- Should the MVP restrict login by GitHub organization or team?
- What should the post-login success and failure redirects be?

## References

- Oxide RFD 169, Console Authentication and Session Management:
  `https://rfd.shared.oxide.computer/rfd/0169`
- Oxide RFD 192, Omicron Database Design:
  `https://rfd.shared.oxide.computer/rfd/0192`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/designs/0005-reusable-package-boundaries.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/spec/07-access-token-format.md`
- `docs/security.md`
- `docs/testing.md`
