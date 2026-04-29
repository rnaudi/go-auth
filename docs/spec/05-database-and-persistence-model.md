+++
title = "Database and Persistence Model"
weight = 5
status = "draft"
authors = ["arnau.diaz"]
labels = ["auth", "database", "persistence", "oauth", "sessions", "mvp"]
+++

# Spec: Database and Persistence Model

## Summary

`go-auth` needs durable state for the GitHub OAuth + PKCE MVP. The database
model should make local users, linked GitHub accounts, in-progress OAuth flows,
and token sessions explicit while keeping bearer credentials and provider
secrets out of plaintext storage.

This spec defines the conceptual persistence contract. SQLite is the first
chosen engine; engine-specific SQL belongs in
`docs/designs/0002-sqlite-persistence.md` and implementation code.

## Status and Discussion

Draft. This spec expands the database model introduced in
`docs/spec/02-github-oauth-pkce-mvp.md`.

- Authors: arnau.diaz
- Discussion: none yet
- Labels: auth, database, persistence, oauth, sessions, mvp

## Context

The MVP is a GitHub OAuth client and first-party token-session issuer. It must
remember enough server-side state to complete OAuth callbacks, bind GitHub
identity to local users, rotate refresh tokens, and revoke sessions.

The persistence model is security-sensitive because it stores bearer-adjacent
state:

- OAuth state and PKCE verifier material for in-progress login attempts
- GitHub account identifiers and selected profile metadata
- refresh-token hashes and token-session lifecycle metadata
- timestamps that can reveal login and session activity

The model should be small, explicit, and durable enough to implement with a
standard-library-first Go service. Database-specific choices belong in
`docs/designs/0002-sqlite-persistence.md` and follow-up implementation designs.

## Standard and Current Condition

Standard condition:

- local users are persisted independently from provider profile metadata
- GitHub account links are unique by GitHub's stable numeric user ID
- OAuth flows are short-lived, single-use, and safe to clean up
- refresh tokens are stored hashed, never plaintext
- refresh-token rotation is transactional and detects replay
- session revocation prevents future refresh
- storage constraints enforce the core identity and token invariants
- tests cover persistence behavior without real GitHub, real secrets, or
  external networks

Current condition:

- the repository has an initial GitHub login and callback implementation
- a Go module, `GET /healthz`, and OAuth callback storage methods exist
- SQLite with `github.com/mattn/go-sqlite3` is the accepted database engine
- auth storage methods create OAuth flows, consume them once, upsert local
  GitHub identity, and create token sessions
- disabled local users are rejected before new token-session rows are created
  during login
- `docs/spec/02-github-oauth-pkce-mvp.md` names the needed tables at a high
  level, but does not define the full persistence contract

## Determinations

### Database Is Required for the MVP

The MVP requires durable server-side state. In-memory state is not acceptable
for the OAuth callback, refresh-token rotation, logout, or operator restart
case.

### Use SQLite First

SQLite is the first database engine for the MVP, as recorded in
`docs/designs/0002-sqlite-persistence.md`.

The SQLite design owns engine-specific SQL, migrations, locking, local
development, dependency, and test-shape decisions. This spec remains the
conceptual persistence contract.

### Persistence Stores Protocol State, Not Provider Tokens

The MVP persistence model stores local identity, OAuth flow state, and local
session state. It should not store GitHub access tokens after the callback
identity fetch unless a later spec adds a concrete provider-token use case.

### Plaintext Bearer Values Are Not Stored

Refresh token plaintext, access token plaintext, OAuth authorization codes,
plaintext state values, PKCE verifiers, GitHub access tokens, client secrets,
and signing keys must not be stored in the database.

Refresh tokens are stored as hashes. OAuth flow lookup values are stored as
hashes or otherwise protected so a database read does not reveal callback
bearer values.

## Goals

- Define the conceptual database model for the GitHub OAuth + PKCE MVP.
- Name required tables, relationships, constraints, and indexes.
- Define expiry, cleanup, and transaction expectations.
- Preserve security and privacy constraints for token and identity data.
- Link the conceptual model to the accepted SQLite decision.
- Define a persistence-focused test strategy for implementation and future
  refactors.

## Non-goals

- Engine-specific SQL schema.
- Migration file format or migration tool selection.
- Production deployment topology.
- Password storage.
- Multi-provider account model beyond a concrete GitHub account link.
- Long-lived GitHub provider-token storage.
- Analytics, billing, authorization policy, or organization membership models.
- Audit logging as a separate immutable event system.

## Users and Stakeholders

- Browser users signing in with GitHub.
- First-party services that trust `go-auth` token sessions.
- Operators who need predictable migrations, cleanup, and revocation behavior.
- Maintainers implementing and reviewing auth persistence.
- Security reviewers evaluating token storage and identity linkage.

## Conceptual Model

The MVP has five primary persistent entities:

- `users`: local person identity known to `go-auth`
- `oauth_accounts`: provider account links, initially GitHub only
- `oauth_flows`: in-progress OAuth authorization attempts
- `token_sessions`: server-side refresh-token session state
- `refresh_tokens`: refresh-token generation history for replay detection

The model may include audit-ish metadata on these rows, such as creation,
update, use, expiry, and revocation timestamps. It should not start with a
separate audit-event table unless an operator workflow needs immutable event
history.

## Proposed Tables

### `users`

`users` represents local identity. It is the stable identity anchor for
sessions and provider account links.

Fields:

- `id`: stable local user ID generated by `go-auth`
- `display_name`: display name selected from provider metadata when available
- `primary_email`: email selected from provider metadata when available
- `created_at`: row creation time
- `updated_at`: last local profile update time
- `disabled_at`: nullable timestamp that prevents new sessions when set

Constraints:

- `id` is the primary key
- `created_at` is required
- `updated_at` is required
- `disabled_at` is nullable
- `primary_email` is nullable unless a later spec requires verified email

Indexes:

- primary-key index on `id`
- optional index on `disabled_at` only if disabled-user queries need it

Rules:

- Email and display name are metadata, not identity keys.
- Disabling a user prevents new login sessions and revokes non-revoked token
  sessions plus associated access tokens through `go-auth disable-user`.
- Enabling a user clears `disabled_at` through `go-auth enable-user` but does
  not un-revoke old token sessions or access tokens.
- A user may have one GitHub account in the MVP. The model should not depend on
  that remaining true forever.

### `oauth_accounts`

`oauth_accounts` links a local user to a provider account. The MVP supports
only GitHub, but the table names the provider so identity rules remain explicit.

Fields:

- `id`: stable account-link ID
- `user_id`: local user ID
- `provider`: provider name, initially `github`
- `provider_user_id`: GitHub numeric user ID as a string or numeric value
- `provider_login`: GitHub login name at last sync
- `provider_email`: GitHub email at last sync, when available
- `created_at`: row creation time
- `updated_at`: last account metadata update time

Constraints:

- `id` is the primary key
- `user_id` references `users.id`
- `provider` is required
- `provider_user_id` is required
- `(provider, provider_user_id)` is unique
- `(provider, user_id)` may be unique for the MVP if one GitHub account per
  local user is required

Indexes:

- primary-key index on `id`
- unique index on `(provider, provider_user_id)`
- index on `user_id` for user-to-account lookup

Rules:

- GitHub's stable numeric user ID is the durable provider identity key.
- GitHub login and email can change and must not be used as identity keys.
- Account-link creation and user creation happen in one transaction during the
  callback.

### `oauth_flows`

`oauth_flows` stores in-progress OAuth login attempts between the start route
and callback route.

Fields:

- `id`: stable flow ID
- `provider`: provider name, initially `github`
- `state_hash`: lookup hash for the OAuth `state`
- `code_verifier_secret`: protected verifier material needed for the token
  exchange
- `redirect_target`: validated post-login redirect target
- `created_at`: flow creation time
- `expires_at`: flow expiry time
- `consumed_at`: nullable timestamp set after successful callback consumption

Constraints:

- `id` is the primary key
- `provider` is required
- `state_hash` is required and unique
- `code_verifier_secret` is required until the flow is consumed or expired
- `redirect_target` is required after validation
- `expires_at` is required
- `consumed_at` is nullable

Indexes:

- primary-key index on `id`
- unique index on `state_hash`
- index on `expires_at` for cleanup
- optional composite index on `(provider, state_hash)` if lookup always scopes
  by provider

Rules:

- Flow records are short-lived and single-use.
- Callback handling rejects missing, expired, consumed, or mismatched flow
  records.
- The callback transaction marks the flow consumed exactly once.
- Cleanup deletes expired or consumed flow rows after they are no longer useful
  for replay detection.
- Plaintext state values are never stored.
- PKCE verifier material is bearer-adjacent. If it must be recoverable for the
  GitHub token exchange, store it with an approved protection mechanism and
  remove it during cleanup.

### `token_sessions`

`token_sessions` stores refresh-token session state. Access tokens are opaque
and database-backed for the MVP as specified in
`docs/spec/07-access-token-format.md`.

Fields:

- `id`: stable token-session ID
- `user_id`: local user ID
- `current_refresh_token_hash`: hash of the only currently valid refresh token
- `refresh_generation`: monotonic generation number for rotation
- `csrf_token_hash`: hash of the browser CSRF proof value for token endpoints
- `created_at`: session creation time
- `last_used_at`: nullable timestamp for last successful refresh
- `expires_at`: session expiry time
- `rotated_at`: nullable timestamp for last rotation
- `revoked_at`: nullable timestamp set on logout, replay response, or operator
  revocation
- `revocation_reason`: safe reason code, nullable

Constraints:

- `id` is the primary key
- `user_id` references `users.id`
- `current_refresh_token_hash` is required while the session is active
- `csrf_token_hash` is required while token endpoints use browser cookies
- `expires_at` is required
- `refresh_generation` is required
- active sessions have `revoked_at` unset and `expires_at` in the future

Indexes:

- primary-key index on `id`
- unique index on `current_refresh_token_hash`
- index on `user_id` for user-session lookup and revocation
- index on `expires_at` for cleanup
- optional index on `revoked_at` if operator queries need revoked-session scans

Rules:

- Refresh token plaintext is shown once to the client and never stored.
- Refresh-token lookup uses the hash of the presented refresh token.
- Refresh rotation updates `current_refresh_token_hash`,
  `refresh_generation`, `last_used_at`, and `rotated_at` in one transaction.
- A presented token that matches no active current hash is rejected without
  exposing whether it was unknown, expired, revoked, rotated, or malformed.
- Reuse of a known rotated refresh token is suspicious and revokes the affected
  token family, as specified in
  `docs/spec/06-refresh-token-rotation-and-replay.md`.

### `refresh_tokens`

`refresh_tokens` stores refresh-token generation history for one token session.
It exists so the service can distinguish an unknown refresh token from reuse of
a token that once belonged to the family without storing plaintext tokens.

Fields:

- `session_id`: token-session ID
- `generation`: refresh-token generation number
- `token_hash`: hash of the refresh token value for that generation
- `issued_at`: generation creation time
- `expires_at`: generation expiry time, no later than the token-session expiry
- `used_at`: nullable timestamp set when the generation is rotated away

Constraints:

- `session_id` references `token_sessions.id`
- `generation` is required and monotonic within a session
- `(session_id, generation)` is unique
- `token_hash` is required and unique
- plaintext refresh token values are never stored

Rules:

- Login creates generation 1.
- A successful refresh marks the current generation used and inserts the next
  generation in the same transaction that updates `token_sessions`.
- Replay handling uses the generation history to identify and revoke the
  affected family without exposing token existence to the client.

## Transactions

The implementation must use transactions for state changes that cross rows or
depend on single-use semantics.

Required transaction boundaries:

- OAuth callback: consume the OAuth flow, upsert the local user, upsert the
  GitHub account link, and create the token session atomically.
- Refresh: validate the active session and rotate the refresh-token hash
  atomically.
- Logout or revoke: mark the active session revoked atomically.
- Disabled-user handling: prevent new session creation when the user is
  disabled in the same transaction that would create the session.

Concurrency expectations:

- Two callbacks with the same state cannot both consume the same flow.
- Two refresh requests with the same refresh token cannot both succeed.
- Upsert by `(provider, provider_user_id)` cannot create duplicate local
  account links.

The engine-specific locking mechanism is open. The selected engine must support
the required single-use and rotation behavior without relying on process-local
locks.

## Expiry and Cleanup

The database should keep expiry visible in the model and cleanup boring.

Expiry rules:

- OAuth flows have short TTLs measured in minutes.
- Token sessions have bounded TTLs measured in days or weeks, to be determined
  by the token-session spec.
- Disabled or revoked sessions cannot be refreshed even before `expires_at`.

Cleanup rules:

- Expired unconsumed OAuth flows may be deleted after 1 hour.
- Consumed OAuth flows may be deleted 1 hour after `consumed_at`.
- Expired or revoked access tokens may be deleted after 24 hours.
- Expired or revoked token sessions may be deleted after 30 days. Deleting a
  token session may cascade to its refresh-token and access-token rows.
- Session lifecycle events may be deleted after 90 days.
- Cleanup runs through the one-shot `go-auth cleanup` command so operators can
  schedule it externally.
- Safe session lifecycle events are readable through the bounded local
  `go-auth events` command.
- User-wide session revocation runs through the local
  `go-auth revoke-user-sessions` command and stores the safe
  `operator_revoke` reason.
- User disablement runs through the local `go-auth disable-user` command, sets
  `users.disabled_at`, and stores `operator_revoke` on newly revoked sessions.
- User enablement runs through the local `go-auth enable-user` command, clears
  `users.disabled_at`, and leaves old revocation state unchanged.
- Cleanup must not log token hashes, plaintext tokens, state values, or PKCE
  verifier material.

The accepted cleanup and replay-event decision is recorded in
`docs/designs/0006-session-lifecycle-cleanup-and-events.md`.

## SQLite Implementation Decision Points

The SQLite implementation should evaluate:

- transaction and isolation support for single-use OAuth flows
- concurrent refresh-token rotation behavior
- migration workflow and rollback expectations
- local development setup
- CI setup without external services when possible
- production deployment target and backup shape
- backup and restore story
- operational visibility for stuck migrations and cleanup failures
- dependency impact on the standard-library-first quality bar

PostgreSQL remains a future option if deployment needs outgrow SQLite.

## Migrations

Schema changes must be versioned and reviewable. The MVP uses project-owned SQL
migrations, as recorded in `docs/designs/0002-sqlite-persistence.md`.

Migration requirements:

- schema version is visible to operators and tests through
  `go-auth schema-version` and the SQLite storage API
- migrations run deterministically in CI
- migrations are idempotent only when the selected tool requires it
- destructive migrations require an explicit data-retention and rollback plan
- token, OAuth, and user-data columns are never dumped into logs during
  migration failures

The first implementation should stay small and avoid premature generalization.
Adding provider-token storage, a general audit-event model, organization
membership, or authorization policy requires a later spec or ADR.

## Security and Privacy Constraints

Stored data classifications:

- local user IDs and session IDs: internal identifiers
- GitHub numeric IDs and login names: provider identity metadata
- email addresses: protected user data
- timestamps for login, refresh, revocation, and expiry: sensitive activity
  metadata
- refresh-token hashes: protected credential-derived data
- OAuth state hashes and PKCE verifier material: bearer-adjacent protocol data

Rules:

- Do not store plaintext refresh tokens.
- Do not store plaintext access tokens.
- Do not store GitHub access tokens unless a later spec adds a specific use
  case.
- Do not store GitHub client secrets, token-signing keys, or password material.
- Do not log database rows that contain token hashes, OAuth hashes, verifier
  material, email addresses, or provider response bodies.
- Do not include real tokens, real GitHub accounts, production data, or private
  URLs in fixtures.
- Return generic errors for invalid, expired, revoked, or replayed credentials.
- Use synthetic values in docs and tests.
- Treat database backups and exports as protected data because they include
  credential-derived hashes and user activity metadata.

## Testing Strategy

Tests should use the Go standard library by default and avoid real external
services.

Persistence tests should cover:

- migrations create the expected schema for the selected engine
- user and GitHub account upsert by stable GitHub numeric ID
- duplicate `(provider, provider_user_id)` cannot create two account links
- OAuth flow lookup rejects missing, expired, consumed, and mismatched state
- OAuth flow consumption is single-use under concurrent callback attempts
- refresh-token hashes are stored instead of plaintext tokens
- refresh-token rotation changes the stored hash and generation in one
  transaction
- concurrent refresh attempts with the same token allow at most one success
- revoked and expired sessions cannot refresh
- cleanup removes eligible expired rows without removing active sessions
- replay events are recorded without token material
- errors and logs do not contain plaintext token, state, authorization code, or
  PKCE verifier values

Test constraints:

- use temporary databases or isolated test schemas
- use `httptest` for provider behavior when persistence is exercised through
  HTTP flows
- use injected clocks for expiry behavior
- use synthetic token and GitHub identity values
- do not reach the real GitHub network
- do not require real secrets or machine-local production state

## Acceptance Criteria

- The implementation creates the MVP entities: `users`, `oauth_accounts`,
  `oauth_flows`, `token_sessions`, `refresh_tokens`, `access_tokens`, and
  `session_events`.
- Storage constraints prevent duplicate GitHub account links.
- OAuth flow rows are short-lived and single-use.
- Token-session rows support hashed refresh-token lookup, rotation, expiry, and
  revocation.
- Callback and refresh state changes have clear transaction boundaries.
- Cleanup behavior is specified and implemented through `go-auth cleanup`.
- SQLite is used as the first database engine.
- The migration approach is explicit in design and implementation.
- Security constraints prohibit plaintext bearer values, provider secrets, and
  real protected data in storage, logs, docs, and tests.

## Open Questions

- Should user email be required, optional, or verified through a GitHub emails
  endpoint?
- Should one local user be allowed to link more than one GitHub account later?

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/documentation.md`
- `docs/security.md`
- `docs/testing.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
