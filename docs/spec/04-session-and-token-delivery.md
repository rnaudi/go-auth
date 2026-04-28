+++
title = "Session and Token Delivery"
weight = 4
status = "draft"
authors = ["arnau.diaz"]
labels = ["auth", "session", "tokens", "cookies", "csrf", "mvp"]
discussion = ""
+++

# Spec: Session and Token Delivery

## Summary

The GitHub OAuth + PKCE MVP should deliver first-party session credentials to
browser clients with secure, HTTP-only cookies. JSON bearer-token responses are
not part of the browser login flow and should be deferred until `go-auth`
specifies a separate API-client or CLI flow.

This choice keeps the first milestone focused on the browser OAuth workflow
that GitHub login naturally creates. It reduces token exposure to JavaScript,
makes refresh behavior server-controlled, and forces the service to define CSRF,
cookie scope, logout, and local-development behavior before code exists.

## Status and Discussion

Draft. This spec narrows the token delivery mode left open by
`docs/spec/02-github-oauth-pkce-mvp.md`.

- Authors: arnau.diaz
- Discussion: none yet
- Labels: auth, session, tokens, cookies, csrf, mvp

## Context

The first milestone creates local users and token sessions after GitHub OAuth
login. It must decide how the browser receives and presents local credentials.
The delivery mode changes the security model:

- JSON token responses make credentials available to JavaScript and to any
  storage mechanism the frontend chooses.
- HTTP-only cookies keep token values away from JavaScript but make CSRF part
  of the HTTP contract because browsers attach cookies automatically.
- A hybrid model can serve browsers and API clients, but it creates two
  credential handling contracts in the first implementation slice.

The MVP is a browser GitHub OAuth flow. API clients and CLIs are real future
users, but they need a different login and token acquisition contract than a
browser redirect callback.

## Standard and Current Condition

Standard condition:

- a browser user signs in with GitHub
- the OAuth callback creates a local token session
- `go-auth` sets cookie-carried session credentials without exposing token
  values to JavaScript
- refresh rotates the refresh token and replaces cookies
- logout revokes the current token session and clears cookies
- CSRF protections cover cookie-authenticated state changes
- XSS consequences are reduced by keeping token values out of browser script
  storage
- JSON responses never include access or refresh token values in the browser
  MVP
- invalid requests fail without echoing supplied token, state, or verifier
  values

Current condition:

- the repo has a Go service with GitHub OAuth start and callback routes
- the callback issues HTTP-only access and refresh cookies and a readable CSRF
  cookie
- refresh and revoke endpoints are not implemented yet
- `docs/spec/02-github-oauth-pkce-mvp.md` identifies browser token delivery as
  part of the MVP contract
- `docs/security.md` requires bearer credentials and refresh tokens to stay out
  of logs, errors, tests, and committed fixtures

## Determination

Use secure HTTP-only cookies for browser session and token delivery in the
GitHub OAuth + PKCE MVP.

The MVP should set two credential cookies after a successful OAuth callback:

- an access-token cookie containing the short-lived local access credential
- a refresh-token cookie containing the longer-lived refresh credential

Both cookies are bearer credentials. They must be HTTP-only, path-scoped,
host-only by default, and omitted from logs and error responses. The refresh
token is still stored server-side only as a hash.

The OAuth callback and refresh endpoint may return JSON metadata such as session
status, expiry timestamps, safe user identity, or redirect instructions. They
must not return access-token or refresh-token values in JSON for the browser
MVP.

## Goals

- Choose one delivery mode for the first browser OAuth implementation.
- Keep token values unavailable to JavaScript by default.
- Define CSRF behavior for cookie-authenticated endpoints.
- Define cookie attributes, scope, local-development behavior, refresh, logout,
  revoke, and error behavior.
- Keep the future API-client path open without shipping an underspecified
  hybrid contract.
- Make the expected tests possible with only the Go standard library.

## Non-goals

- JSON bearer-token delivery for browser clients.
- CLI login, device authorization, personal access tokens, or machine clients.
- OAuth provider behavior, token introspection, OpenID Connect, or JWKS.
- A frontend storage strategy for bearer tokens.
- Cross-domain SSO across unrelated registrable domains.
- Production deployment topology or reverse-proxy configuration.

## Users and Stakeholders

- Browser users signing in with GitHub.
- Browser applications hosted on the same site as `go-auth` or behind the same
  first-party boundary.
- First-party backend services that trust `go-auth` session credentials.
- Future API-client and CLI users, whose needs must not be accidentally
  precluded.
- Maintainers and security reviewers responsible for token safety, CSRF
  behavior, and local-development ergonomics.

## Options Considered

| Option | Benefits | Costs / Risks | Determination |
| --- | --- | --- | --- |
| Secure HTTP-only cookies | Keeps tokens out of JavaScript; aligns with browser OAuth callback; supports server-controlled refresh and logout | Requires CSRF protections; requires careful SameSite, path, domain, and local-dev behavior | Chosen for the MVP |
| JSON token responses | Simple for API clients and CLIs; explicit bearer-token contract; no cookie CSRF | Browser clients must store bearer credentials; XSS can steal tokens; callback may expose tokens to scripts or extensions | Deferred |
| Hybrid cookies + JSON | Can serve browsers and API clients with tailored delivery | Doubles the security contract; risks accidental JSON token exposure to browser flows; increases testing and documentation surface | Deferred until API-client flow is specified |

## Browser and API Client Boundary

The browser OAuth flow is cookie-based only.

Browser clients:

- start login with `GET /oauth/github/start`
- complete login through `GET /oauth/github/callback`
- receive credential cookies from `go-auth`
- call refresh and revoke endpoints with cookies
- do not read, store, or forward token values in JavaScript

API clients and CLIs:

- are not supported by the GitHub OAuth browser callback in the MVP
- must not depend on scraping cookies or parsing browser callback responses
- need a future spec that defines client authentication, token response shape,
  refresh behavior, and revocation behavior

The service may return safe JSON session metadata to browser clients, but the
presence of `Accept: application/json` must not cause token values to appear in
responses from the browser OAuth endpoints.

## Cookie Contract

The MVP should use host-only cookies by default. It should not set a `Domain`
attribute unless a future deployment spec explicitly approves a shared
subdomain boundary.

Recommended cookies:

| Cookie | Purpose | Path | Lifetime | JavaScript access |
| --- | --- | --- | --- | --- |
| `go_auth_access` | Short-lived local access credential | `/` or the protected application path | access-token TTL | `HttpOnly` |
| `go_auth_refresh` | Refresh credential for the current token session | `/oauth/token/refresh` and `/oauth/token/revoke` if practical; otherwise `/oauth/token` | refresh-token TTL | `HttpOnly` |
| `go_auth_csrf` | CSRF value for state-changing browser requests | `/` | session or refresh-token TTL | readable by JavaScript |

Required attributes for credential cookies in production:

- `HttpOnly`
- `Secure`
- `SameSite=Lax`
- explicit `Path`
- no `Domain` by default
- bounded `Max-Age` or `Expires`

The access cookie should have the shortest practical lifetime. The refresh
cookie should have a longer but bounded lifetime and should rotate on refresh.

The CSRF cookie is not a bearer credential. It may be readable by JavaScript so
browser code can echo it in a request header. It must still be random,
same-site scoped, and safe to rotate.

## SameSite Behavior

Use `SameSite=Lax` for credential cookies in the MVP.

Rationale:

- GitHub redirects the browser back to `go-auth` with a top-level `GET`, which
  works with `Lax`.
- Same-site application requests include cookies without requiring cross-site
  behavior.
- Cross-site subresource and form-style requests receive stronger default
  protection than `SameSite=None`.

The MVP should not use `SameSite=None` because it requires a broader third-party
cookie and embedded-client story. The MVP should not require `SameSite=Strict`
because it can create surprising behavior around externally initiated login
completion and post-login navigation.

## CSRF Behavior

Cookie-authenticated state-changing endpoints require CSRF protection.

Covered endpoints:

- `POST /oauth/token/refresh`
- `POST /oauth/token/revoke`
- any future cookie-authenticated unsafe method

The MVP should require both:

- a valid `Origin` header matching the configured public origin for unsafe
  browser requests when the header is present
- a CSRF header whose value matches server-side session state or a signed or
  hash-bound CSRF cookie

The exact CSRF construction belongs in implementation design, but the externally
visible contract is:

- missing CSRF proof is rejected
- mismatched CSRF proof is rejected
- rejected requests do not rotate refresh tokens
- rejected requests do not reveal whether a supplied bearer credential was
  otherwise valid
- safe `GET` endpoints do not mutate token-session state except for the OAuth
  callback consuming the one-time OAuth flow after state validation

OAuth `state` remains separate from CSRF. The callback must validate OAuth
`state` and PKCE before creating a session. CSRF tokens protect later
cookie-authenticated browser actions.

## XSS Behavior

HTTP-only cookies do not prevent XSS, but they reduce the direct credential
theft path.

The MVP contract is:

- access and refresh token values are never made available to JavaScript
- token values are not placed in URLs, fragments, local storage, session
  storage, browser-readable cookies, rendered HTML, or JSON response bodies
- safe user and session metadata may be returned only after the session is
  validated
- errors do not include supplied tokens, OAuth codes, state values, PKCE
  verifiers, provider tokens, or refresh-token hashes

If a future frontend needs a browser-readable access token, that is a separate
security decision and must not be introduced as a convenience change.

## Refresh Behavior

`POST /oauth/token/refresh` uses the refresh cookie and CSRF proof.

On success:

- validate the current refresh token by hashing the supplied value and looking
  up the token session
- reject expired, revoked, consumed, or reused refresh tokens
- rotate the refresh token
- issue a new short-lived access token
- set replacement access and refresh cookies
- invalidate the prior refresh token value
- return only safe metadata such as expiry timestamps or user/session IDs

On failure:

- do not rotate tokens
- do not reveal whether the refresh token, token session, or user account was
  the failing part
- clear credential cookies when the failure means the browser should stop
  retrying, such as expired, revoked, or reused refresh token

Refresh-token reuse should revoke the affected token family or session unless a
future spec chooses a narrower incident response.

## Logout and Revoke Behavior

`POST /oauth/token/revoke` revokes the current browser token session. It uses
credential cookies and CSRF proof.

On success:

- revoke the current token session or refresh-token family
- expire the access and refresh cookies using the same names, paths, and domain
  scope used when setting them
- return a generic success response without token values

Logout should be idempotent from the user's perspective. A request with missing
or already-cleared cookies may return success if no authenticated state remains
to revoke. A request with invalid but present credentials may return an
unauthorized response, but it must still clear the browser cookies.

The MVP does not revoke the user's GitHub authorization grant. Disconnecting
the GitHub OAuth account is a separate account-linking behavior.

## Error Behavior

Token delivery errors should be predictable and secret-safe.

Required behavior:

- malformed requests return `400 Bad Request`
- missing or invalid authentication returns `401 Unauthorized`
- authenticated requests that fail CSRF checks return `403 Forbidden`
- unsupported methods return `405 Method Not Allowed`
- provider or storage failures return a bounded `5xx` response
- responses do not echo tokens, OAuth codes, state values, PKCE values, provider
  credentials, hashes, cookie values, or raw request bodies

The service may use stable machine-readable error codes, but those codes must
not distinguish secrets so precisely that they become an oracle for token
validity.

## Local Development

Local development must not require real production secrets or external
production infrastructure.

Cookie behavior:

- production and TLS local development should set `Secure`
- plain `http://localhost` development may omit `Secure` because browsers do
  not reliably store `Secure` cookies over plain HTTP
- plain HTTP cookie mode must be explicitly local-only and must not be the
  production default
- local cookies should remain host-only and path-scoped
- local test values must be synthetic and must not include real bearer tokens,
  signing keys, GitHub tokens, or protected user data

The service should make insecure local cookie mode obvious in configuration and
startup validation without printing secret values.

## Testing Contract

The MVP should be testable with only the Go standard library.

Use:

- `testing` for unit and handler tests
- `net/http/httptest` for HTTP behavior
- deterministic clocks or explicit times for expiry behavior
- deterministic random readers only inside tests that need stable token-shape
  assertions

Test coverage should include:

- OAuth callback sets credential cookies with required attributes
- callback responses do not include token values in JSON or HTML
- refresh requires a valid refresh cookie and CSRF proof
- refresh rotates the refresh token and replaces cookies
- refresh rejects missing, expired, revoked, consumed, or reused refresh tokens
- revoke clears cookies and revokes the current session
- unsafe methods reject missing or mismatched CSRF proof
- local HTTP mode omits `Secure` only when explicitly configured for localhost
- error responses do not contain supplied token, cookie, OAuth, PKCE, or
  provider secret values

Tests must not use real GitHub network calls, real credentials, production
logs, private URLs, or committed bearer-token fixtures.

## Constraints

- Follow the standard-library-first quality bar.
- Treat access tokens and refresh tokens as bearer credentials.
- Store refresh token values hashed, never plaintext.
- Do not log request or response bodies for token endpoints.
- Do not introduce JSON token delivery for browsers without a follow-up spec.
- Do not set broad cookie domains by default.
- Keep cookie names and paths stable enough that logout can reliably clear
  them.

## Consequences

Positive consequences:

- browser token theft through ordinary JavaScript storage is avoided
- refresh and revocation stay server-controlled
- the MVP has one credential delivery contract to implement and test
- API-client support remains possible without inheriting browser compromises

Costs:

- every cookie-authenticated unsafe endpoint needs CSRF handling
- cross-origin frontend deployments are out of scope until specified
- CLI and API clients must wait for a separate token acquisition flow
- local development needs explicit handling for `Secure` cookies and localhost

## Acceptance Criteria

- The OAuth callback sets HTTP-only access and refresh cookies after successful
  GitHub login.
- Production credential cookies use `Secure`, `SameSite=Lax`, explicit `Path`,
  bounded lifetime, and no `Domain` by default.
- Browser OAuth and refresh responses do not include access-token or
  refresh-token values in JSON, HTML, URLs, or redirects.
- Refresh uses the refresh cookie, requires CSRF proof, rotates refresh tokens,
  and replaces credential cookies.
- Revoke uses CSRF proof, revokes the current token session, and clears
  credential cookies.
- CSRF failures do not rotate or revoke valid sessions.
- Error responses are stable, bounded, and do not echo secret or bearer values.
- Local plain-HTTP cookie mode is explicitly restricted to localhost
  development.
- Handler tests use `net/http/httptest` and standard-library assertions.
- Tests cover cookie attributes, CSRF rejection, refresh rotation, revoke
  behavior, local-dev cookie behavior, and secret redaction.

## Open Questions

- What are the final cookie names, and should they include a `__Host-` prefix
  when production path and domain rules allow it?
- Should the access cookie be scoped to `/` or to a narrower protected
  application path?
- Should the refresh cookie path be `/oauth/token/refresh` only, or shared with
  `/oauth/token/revoke` for current-session revocation?
- What is the exact CSRF construction: server-side session binding, signed
  double-submit value, or another standard-library implementation?
- What are the initial access-token and refresh-token TTLs?
- Does the MVP need a later user-wide session revocation policy beyond the
  token-family replay response in
  `docs/spec/06-refresh-token-rotation-and-replay.md`?
- What future flow should serve CLI and API clients: device authorization,
  one-time browser code exchange, client credentials for services, or another
  explicit model?
- Will the first deployment require cross-subdomain browser applications, and
  if so what is the approved first-party domain boundary?

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/03-product-direction.md`
- `docs/security.md`
- `docs/testing.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
