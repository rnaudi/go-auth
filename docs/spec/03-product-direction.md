+++
title = "Product Direction"
weight = 3
status = "draft"
authors = ["arnau.diaz"]
labels = ["product", "go", "auth", "oauth", "pkce", "github"]
discussion = ""
+++

# Spec: Product Direction

## Summary

`go-auth` is a small Go authentication product for signing users in through
upstream OAuth providers.

The first provider is GitHub. The first implementation slice answers one
question:

```text
Can this service turn a GitHub login into local first-party credentials safely?
```

The long-term direction is to support more upstream login providers while
keeping local users, account links, sessions, refresh rotation, and token
validation explicit and testable.

## Status and Discussion

Draft. The first useful slice, GitHub OAuth with PKCE, is defined in
`docs/spec/02-github-oauth-pkce-mvp.md`.

This document defines product direction and candidate features. Convert accepted
slices into Beads issues before implementation.

- Authors: arnau.diaz
- Discussion: none yet
- Labels: product, go, auth, oauth, pkce, github

## Determination

`go-auth` should become a small Go auth service that turns upstream OAuth
logins into local sessions.

The product should grow in this order:

- implement GitHub OAuth login well
- create and maintain local user identity and provider-account links
- issue, validate, refresh, rotate, and logout local sessions
- add a second upstream OAuth provider when GitHub is solid
- extract only the provider abstraction that the second provider proves useful
- add token formats, API-client flows, or account lifecycle features only after
  focused specs

It should not grow into a secret manager, user directory, hosted identity
platform, OAuth authorization server, or OpenID Connect provider without
dedicated specs and ADRs.

## Spec Model

Specs should start from the long-term provider-login direction, then narrow
into implementation slices:

- product direction describes upstream-provider login and local sessions
- milestone specs define one externally visible slice of behavior
- design docs explain implementation mechanics for an accepted slice
- code follows accepted specs and design docs, not the other way around

An MVP spec may be narrow, but it should still preserve the future path to more
upstream providers. Route names, token formats, storage schema, and package APIs
should not accidentally promise OAuth authorization-server behavior.

## Context

Auth systems often accumulate risky behavior through incremental feature asks:

- token formats become compatibility promises accidentally
- secrets appear in configs, logs, or tests
- user data arrives before storage and audit boundaries are designed
- password logic is added without lifecycle decisions
- upstream OAuth-provider and OAuth-server terminology get mixed together

`go-auth` should keep these boundaries explicit and source-controlled.

## Product Principles

- Safe by default: never print, persist, log, or commit secret values or bearer
  tokens.
- Explicit over inferred: OAuth flow behavior, token behavior, runtime
  configuration, and database state are documented and tested.
- Small slices first: ship one GitHub OAuth + PKCE browser session flow before
  adding provider abstraction or more login providers.
- Standard-library first: add dependencies only when they clearly reduce risk.
- Operable before broad: startup validation, health, TTL bounds, and failure
  behavior matter before feature count.
- Compatibility is a promise: OAuth authorization-server behavior, OIDC
  provider behavior, JWT, and persistence choices require explicit specs before
  implementation.

## Goals

- Provide a small HTTP service for GitHub OAuth login and local token session
  issuance.
- Preserve the path to additional upstream OAuth login providers.
- Keep OAuth and token behavior easy to test without real GitHub network calls.
- Keep public HTTP routes aligned with login and session behavior.
- Make runtime secret names and handling rules discoverable from the repo.
- Preserve a path to production hardening without locking into premature
  provider or storage choices.
- Give coding agents a reliable source-controlled context for safe auth work.

## Non-goals

- Managing, fetching, generating, storing, or rotating secret values in the
  first slice.
- Becoming a general user directory.
- Implementing password auth before account lifecycle, storage, and recovery are
  specified.
- Exposing OAuth authorization-server endpoints from browser-session work.
- Claiming OAuth authorization-server or OIDC provider conformance without
  conformance-oriented specs and tests.
- Uploading local environment or token state to a hosted service.

## Users and Stakeholders

- Browser users signing in with GitHub.
- First-party services that need locally issued credentials.
- Developers testing local GitHub OAuth flows with fixtures.
- Maintainers who own auth behavior and operational safety.
- Platform engineers who own secrets, deployment, and rotation.
- Security reviewers who need durable reasoning for auth decisions.

## Core Domain Model

- Runtime config: environment-backed settings and secret names.
- OAuth flow: state and PKCE data for an in-progress GitHub login.
- User: local identity record.
- OAuth account: link between a local user and GitHub account.
- Access token: short-lived bearer credential issued by `go-auth`.
- Refresh token: longer-lived bearer credential stored hashed and rotated.
- Token ID: server-side token-session identifier.

## Current First Slice

The first slice exposes browser login and local session endpoints:

- `GET /login/github`
- `GET /login/github/callback`
- `POST /session/refresh`
- `DELETE /session`
- `GET /healthz`
- `GET /readyz`

These are not OAuth authorization-server endpoints. The GitHub OAuth endpoints
are outbound provider URLs owned by the GitHub client layer.

The first slice also includes:

- database-backed OAuth flow and token-session state
- refresh-token replay events and storage cleanup
- bounded local inspection of safe session events
- local user-wide session revocation for operators
- local user disablement for operators
- local user enablement for operators
- secret-safe readiness checks
- standard-library-first implementation and standard-library-only tests by
  default

## Near-Term Candidates

- second upstream OAuth provider spec
- API-client token delivery mode after the browser cookie MVP
- key identifiers and rotation windows if access tokens are signed
- additional structured audit events without token values
- JSON schema or OpenAPI documentation for API-client surfaces
- public Go validation package for downstream services
- configurable issuer value and claim validation if access tokens are signed

## Later Candidates

- asymmetric signing keys
- JWT or PASETO token support
- OAuth 2.0 token introspection compatibility mode for first-party services
- user account model
- password auth with explicit hashing, reset, lockout, and audit policy
- OAuth authorization-server and OIDC provider behavior
- deployment examples for one concrete runtime platform

## Options Considered

| Option | Benefits | Costs / Risks | Determination |
| --- | --- | --- | --- |
| GitHub OAuth + PKCE first | Useful MVP, real provider, exercises DB/session design | Requires provider fixtures and token-session design | Chosen first slice |
| Internal service-token issuer first | Small, standard-library only, easy to test | Avoids user login and DB questions we need to answer | Superseded |
| JWT first | Familiar ecosystem, many clients | Pulls in compatibility and dependency decisions immediately | Defer until concrete need |
| User/password auth first | More visibly "auth product" | Requires storage, hashing, recovery, rate limit, audit, and abuse decisions | Rejected for first slice |
| OAuth authorization-server / OIDC provider first | Standards-based direction | Large conformance and security surface | Rejected for first slice |

## Candidate Feature Slices

These are feature ideas, not approved implementation work. Turn accepted slices
into Beads issues before coding.

### 1. Second OAuth Provider Spec

Specify the next upstream OAuth provider after GitHub.

Value:

- tests whether provider-specific code has real reusable shape
- keeps provider abstraction driven by a second concrete integration
- preserves the current HTTP and session contract while adding login choice

### 2. API-Client Token Delivery Mode

Choose a credential delivery model for CLI and API clients after the browser
cookie MVP.

Value:

- avoids mixing browser OAuth and API-client concerns in one contract
- shapes the HTTP surface
- prevents JSON token delivery from leaking into browser flows by convenience

### 3. Key Rotation

Add key IDs and a validation window for old keys.

Value:

- safer production rotation
- clearer incident response path
- future asymmetric key support

### 4. Public Validation Package

Expose a small Go package for validating tokens in downstream services.

Value:

- avoids mandatory network introspection in local systems
- keeps validation semantics centralized
- creates a stable API boundary that can be versioned

### 5. Audit Events

Emit structured audit events for token issue and introspection outcomes without
including token values.

Value:

- production observability
- incident response support
- early security review surface

### 6. Token Standard Decision

Decide whether the product should support JWT, PASETO, both, or neither.

Value:

- makes compatibility explicit
- avoids accidental token-format promises
- drives dependency review

### 7. User Accounts

Specify and implement a user account model only after persistence and security
requirements are agreed.

Value:

- moves beyond GitHub-only identity toward richer local account behavior
- requires careful design before implementation

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/spec/07-access-token-format.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
- `docs/security.md`
