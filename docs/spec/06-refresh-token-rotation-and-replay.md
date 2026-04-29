+++
title = "Refresh Token Rotation and Replay Handling"
weight = 6
status = "draft"
authors = ["arnau.diaz"]
labels = ["auth", "oauth", "refresh-tokens", "sessions", "security", "mvp"]
discussion = ""
+++

# Spec: Refresh Token Rotation and Replay Handling

## Summary

`go-auth` must issue refresh tokens that are single-use, stored only as hashes,
rotated on every successful refresh, and tied to a durable token family. Reuse
of an old refresh token is suspicious because it can mean credential theft or a
racing client. The MVP should handle that reuse by rejecting the request,
revoking the affected token family, and recording a safe suspicious event that
does not expose token material.

This spec narrows the refresh-token behavior required by
`docs/spec/02-github-oauth-pkce-mvp.md`.

## Status and Discussion

Draft. This spec is the implementation contract for refresh token lifecycle,
replay handling, logout, revocation, and tests in the GitHub OAuth + PKCE MVP.

- Authors: arnau.diaz
- Discussion: none yet
- Labels: auth, oauth, refresh-tokens, sessions, security, mvp

## Context

The GitHub OAuth + PKCE MVP creates local user identity and first-party token
sessions after a successful GitHub login. The access token is short-lived. The
refresh token is the long-lived bearer credential that lets a client continue a
session without repeating GitHub OAuth.

Refresh tokens therefore need stronger server-side control than access tokens:

- plaintext refresh token values must not be stored
- a stolen refresh token must not remain useful after the legitimate client
  refreshes
- replay of a rotated token must become visible
- logout and revocation must stop future refreshes
- failure responses and logs must not help an attacker distinguish useful token
  state

The first GitHub OAuth slice now exists, so this spec should be read as the
refresh-token contract that implementation and tests must preserve.

## Standard and Current Condition

Standard condition:

- each successful login creates one token session and one refresh-token family
- each family has a stable server-side session ID
- refresh token values are generated with cryptographically secure randomness
- refresh token values are shown to the client only once
- the database stores refresh token hashes, never plaintext refresh tokens
- every successful refresh consumes the current token and creates the next token
  in the same family
- expired, revoked, malformed, unknown, or already-used refresh tokens are
  rejected
- replay of an already-rotated refresh token revokes the family and forces
  reauthentication
- logout revokes the current token family for the current session
- logs, errors, events, docs, and tests never include refresh token plaintext

Current condition:

- `docs/spec/02-github-oauth-pkce-mvp.md` requires hashed refresh tokens,
  rotation, and replay handling
- SQLite-backed refresh-token rotation and replay revocation are implemented
- browser logout revokes the current token family and clears cookies
- refresh-token replay records a safe `refresh_token_replay` session event
  without token material
- safe replay events can be read locally with `go-auth events`
- lifecycle cleanup is implemented through `go-auth cleanup` with the fixed MVP
  retention windows from
  `docs/designs/0006-session-lifecycle-cleanup-and-events.md`
- implementation guidance requires standard-library-first Go and
  standard-library-only tests by default

## Goals

- Define the refresh token lifecycle for the GitHub OAuth + PKCE MVP.
- Require rotation on every successful refresh.
- Define token family, token session, generation, expiry, and revocation rules.
- Define replay detection and the response to replay.
- Distinguish revoking a family from revoking a broader user session set.
- Define logout behavior for the current session.
- Define safe suspicious events, errors, and logging.
- Define concurrency and race behavior for refresh requests.
- Define standard-library crypto and test constraints.
- Provide acceptance criteria for implementation and future refactors.

## Non-goals

- Password reset, password login, or password storage.
- OAuth authorization-server behavior.
- OpenID Connect provider behavior.
- Third-party client registration.
- Device authorization flow.
- Multi-provider token exchange.
- Account recovery, notification, or step-up policy beyond local disable and
  revoke operator commands.
- Exact database engine, migration syntax, or SQL statements.
- Exact access-token format.
- Exact cookie-vs-JSON delivery decision, except where refresh-token behavior
  depends on secure handling.

## Users and Stakeholders

- Browser users who expect login sessions to continue without repeated GitHub
  OAuth prompts.
- First-party services that trust `go-auth` access tokens.
- Operators who need safe signals for suspicious refresh-token behavior.
- Maintainers and security reviewers who need the token lifecycle to remain
  explicit as code evolves.
- Future implementers who need testable behavior instead of inventing security
  policy during implementation.

## Domain Model

### Token Session

A token session is the durable server-side record created after successful
GitHub OAuth login. It represents one authenticated client session for one local
user.

A token session has:

- `session_id`: stable server-side identifier for the session and token family
- `user_id`: local user identity
- `created_at`
- `last_used_at`
- `expires_at`
- `revoked_at`
- `revocation_reason`

The `session_id` may appear in safe logs and events only if it is not itself a
bearer credential. It must not be sufficient to refresh or authenticate a
request without the refresh token plaintext.

### Refresh Token Family

A refresh token family is the sequence of refresh tokens derived from one login
session. For the MVP, one token session has one refresh token family.

The family has:

- stable `session_id` or equivalent family identifier
- current generation number
- current refresh token hash
- family expiry
- revocation state

Revoking the family stops all future refresh attempts for that session.

### Refresh Token

A refresh token is a bearer credential used only to obtain a new access token
and next refresh token.

A refresh token has:

- high-entropy plaintext value returned to the client once
- server-side hash of the plaintext value
- generation number within its family
- `issued_at`
- `expires_at`
- `used_at`
- `rotated_at` or replacement metadata
- `revoked_at`

Plaintext refresh token values are never stored. A refresh token hash is not a
password hash because the plaintext value is random and high-entropy, but it is
still protected data and must not be logged or exposed.

### Access Token

An access token is a short-lived bearer credential issued alongside a refresh
token. This spec only requires that refresh produces a new valid access token
for the same user and session. The exact access-token format belongs to a
separate token-format decision.

## Lifecycle

### Generation After Login

After a successful GitHub OAuth callback, `go-auth` creates one token session
for the local user.

The service then:

- generates a new refresh token using cryptographically secure random bytes
- hashes the refresh token before storage
- stores the hash, session ID, generation `1`, issue time, last-used time, and
  expiry
- returns the refresh token plaintext to the client through the browser cookie
  delivery mode specified in `docs/spec/04-session-and-token-delivery.md`
- issues an access token for the same user and session

The plaintext refresh token exists only at the process boundary long enough to
deliver it to the client. It must not be written to logs, events, metrics,
panic messages, test fixtures, or docs.

### Hashing and Lookup

Refresh token lookup uses the hash of the supplied plaintext token.

The hashing scheme must use standard-library cryptographic primitives unless an
approved ADR chooses a different primitive. The token plaintext must have enough
entropy that fast hashing is acceptable for lookup. Implementations must avoid
schemes that rely on human-memorable secret strength.

The lookup path must not expose whether a rejected token was unknown, expired,
revoked, or already used. Those distinctions may be recorded internally as safe
event classes.

### Successful Refresh

`POST /session/refresh` accepts the current refresh token through the
refresh cookie specified in `docs/spec/04-session-and-token-delivery.md`.

On success, `go-auth` must atomically:

- identify the token family by the supplied token hash
- verify that the family is active
- verify that the supplied token is the current unused generation
- verify that the token and family are not expired
- mark the supplied generation as used or rotated
- generate and store the next refresh token hash
- increment the generation number
- update `last_used_at`
- issue a new access token for the same user and session
- return the next refresh token plaintext to the client

The old refresh token becomes invalid immediately after the refresh succeeds.
There is no grace period for replay in the MVP.

### Expiry

Refresh-token families have an absolute expiry. Refreshing a token does not
extend the family beyond that absolute expiry unless a later spec explicitly
adds sliding-session behavior.

Each individual refresh token also has an expiry no later than the family
expiry. A refresh request after either expiry is rejected and does not rotate
the token.

Exact durations are not fixed in this spec. The concrete MVP TTLs are recorded
in `docs/designs/0003-oauth-runtime-decisions.md`. Boundary behavior must be
tested with an injected clock rather than wall-clock sleeps.

### Logout

Logout revokes the current token session's refresh-token family.

After logout:

- the current refresh token is no longer usable
- older tokens in the same family remain unusable
- future refresh attempts for the family are rejected
- selected delivery-mode state, such as cookies, is cleared when applicable
- the response does not include token values or token-state details

Logout is idempotent. Repeating logout for an already-revoked session returns a
safe success response when the request is otherwise authenticated enough to
identify the session.

### Revoking a Family

Revoking a family stops refresh for one token session. It is the default action
for logout and refresh-token replay.

Family revocation must record:

- session ID
- user ID when known
- revocation reason
- time

Allowed reason classes include:

- `logout`
- `explicit_revoke`
- `refresh_replay`
- `expired`
- `operator_revoke`

Reason classes are safe labels. They must not contain raw request data or token
material.

### Revoking More Than One Session

The MVP does not automatically revoke all sessions for a user when one refresh
token is replayed. Replay revokes the affected family and emits a suspicious
event. A future account-protection spec may define step-up, notification, or
broader account recovery behavior.

Operator tooling includes explicit local user-wide session revocation through
`go-auth revoke-user-sessions`, as recorded in
`docs/designs/0012-operator-user-session-revocation.md`, and local user
disablement through `go-auth disable-user`, as recorded in
`docs/designs/0013-operator-user-disable-command.md`. Local user enablement is
recorded in `docs/designs/0014-operator-user-enable-command.md` and does not
revive old revoked token sessions.

## Replay Detection

Replay means a refresh request presents a token that belonged to a family but is
not the current unused generation.

Common causes include:

- credential theft
- a client retrying with an old token after it already received the next token
- concurrent refresh attempts from the same client
- stale client state restored from backup or another browser tab

When `go-auth` detects replay, it must:

- reject the refresh request
- revoke the affected refresh-token family
- not issue a new access token
- not issue a new refresh token
- record a suspicious event with safe metadata
- return a generic authentication failure response

The replay response deliberately favors containment over preserving the session.
The user can recover by repeating the GitHub OAuth login flow.

## Concurrency and Race Handling

Refresh rotation must be atomic per token family. Two concurrent refresh
requests using the same current refresh token must not both succeed.

Required behavior:

- exactly one request may rotate a given generation successfully
- any other request using that same generation after rotation is treated as
  replay
- replay handling revokes the family, including the token just issued by the
  winning request if a true concurrent duplicate is detected after the first
  rotation commits
- database updates must rely on compare-and-set, row locking, serializable
  transactions, or an equivalent single-winner mechanism
- application-level check-then-write without an atomic storage boundary is not
  acceptable

The MVP does not add a retry grace window for near-simultaneous duplicate
requests. If this proves too harsh for real clients, a later spec can add a
bounded idempotency mechanism with explicit storage and tests.

## Errors, Logging, and Events

### Client Errors

Refresh failures return a generic authentication failure. The response must not
say whether the token was unknown, expired, revoked, replayed, malformed, or
valid for a different session.

The response body must not echo request bodies, cookies, bearer values, token
hashes, authorization headers, or refresh token plaintext.

### Logs

Logs may include:

- operation name
- safe error class
- session ID when it is not a bearer credential
- user ID after identity is known
- provider name
- request correlation ID when available

Logs must not include:

- refresh token plaintext
- refresh token hashes
- access tokens
- GitHub provider tokens
- OAuth authorization codes
- PKCE verifiers
- plaintext OAuth state
- cookie headers
- authorization headers

### Suspicious Events

Replay creates a suspicious event. The event must be safe to store, inspect, and
commit as a synthetic fixture.

The event may contain:

- event type `refresh_token_replay`
- session ID or family ID when non-secret
- user ID when known
- provider name
- generation number or generation relation, such as `older_than_current`
- event time
- request correlation ID
- coarse client metadata if already collected safely

The event must not contain token plaintext, token hashes, request bodies,
authorization headers, cookie headers, provider tokens, or protected user data
outside the approved user/session identifiers.

## Standard-Library Constraints

Implementation must start with the Go standard library for token generation,
hashing, time, HTTP handling, encoding, and tests.

Expected standard-library boundaries include:

- `crypto/rand` or equivalent standard secure randomness for token generation
- standard cryptographic hashing or MAC primitives for refresh token lookup
- `crypto/subtle` where constant-time comparison is needed
- `time` through an injectable clock boundary for expiry tests
- `net/http` and `net/http/httptest` for HTTP behavior
- `testing` with direct got/want assertions

No production dependency or external test framework should be added for refresh
token rotation without an approved ADR explaining why the standard library is
insufficient.

## Testing Strategy

Future tests should use synthetic token values only and should not reach real
GitHub or any external network.

Required behavior tests:

- login success creates one active token session and first refresh generation
- refresh with the current token rotates to the next generation and returns a
  new access token
- the previous refresh token is rejected after rotation
- replay of a rotated token revokes the family
- refresh after replay revocation fails for the replacement token too
- expired refresh tokens fail without rotation
- expired families fail without rotation
- logout prevents future refresh for the family
- repeated logout is safe and does not expose token state
- unknown, malformed, expired, revoked, and replayed tokens produce safe client
  errors
- errors and logs do not contain supplied token values
- concurrent refresh attempts have a single winner and replay handling revokes
  the family

Test boundaries:

- use deterministic random readers only inside tests where token generation
  needs predictable output
- use an injected clock for expiry and boundary tests
- use storage fakes only when they preserve the same atomic single-winner
  contract as the real storage boundary
- use whole-value or direct got/want assertions where readable
- do not use assertion libraries, mocking frameworks, snapshots, or real
  secrets

## Acceptance Criteria

- A successful GitHub OAuth callback creates a token session with one active
  refresh-token family.
- Refresh token plaintext is generated with secure randomness and returned to
  the client only once.
- Refresh token plaintext is never stored.
- Stored refresh token lookup uses a cryptographic hash or MAC of the token
  value.
- Every successful refresh rotates the refresh token and issues a new access
  token.
- The previous refresh token is invalid immediately after rotation.
- Unknown, malformed, expired, revoked, and replayed refresh tokens are rejected
  with generic safe errors.
- Reuse of an already-rotated refresh token revokes the affected family.
- Replay does not issue a new access token or refresh token.
- Replay records a suspicious event without token material.
- Logout revokes the current token session's refresh-token family.
- Family revocation prevents all future refreshes for that session.
- Replay of one family does not automatically revoke all user sessions in the
  MVP.
- Concurrent refresh attempts for the same generation have exactly one storage
  winner.
- A losing concurrent refresh is treated as replay and revokes the family.
- Client responses, logs, events, tests, and docs do not include refresh token
  plaintext, refresh token hashes, access tokens, provider tokens, PKCE
  verifiers, or OAuth authorization codes.
- Tests use the Go standard library by default and do not use real credentials,
  real provider calls, wall-clock sleeps, or external assertion frameworks.

## Open Questions

- Should safe suspicious events include coarse IP address or user-agent
  metadata, and what retention rules apply if they do?
- Should a later browser-focused spec add a short idempotency window for
  duplicate refresh requests from the same client?

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/guide.md`
- `docs/security.md`
- `docs/testing.md`
- `docs/documentation.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
