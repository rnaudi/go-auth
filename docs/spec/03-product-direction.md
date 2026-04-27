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

`go-auth` is a small Go authentication product. Its first job is to provide a
clear, local, testable GitHub OAuth login boundary:

```text
Can this service turn a GitHub login into local first-party credentials safely?
```

The product should expand through narrow slices that preserve explicit secret
handling, tested failure modes, and operable HTTP behavior. It should not become
an identity platform by accident.

## Status and Discussion

Draft. The first useful slice, GitHub OAuth with PKCE, is proposed in
`docs/spec/02-github-oauth-pkce-mvp.md`.

This document defines product direction and candidate features. Convert accepted
slices into Beads issues before implementation.

- Authors: arnau.diaz
- Discussion: none yet
- Labels: product, go, auth, oauth, pkce, github

## Determination

`go-auth` should become a small Go auth service and library foundation. Its core
job is to make authentication behavior explicit, testable, and safe to operate
before adding broad auth-platform features.

The product should expand through command or API families that preserve that
contract:

- delegate login to GitHub
- create local user identity
- issue and rotate first-party credentials
- support key rotation
- add persistence only when the data model is specified
- integrate with identity standards only through explicit compatibility specs

It should not grow into a secret manager, user directory, hosted identity
platform, OAuth provider, or OpenID Connect provider without dedicated specs and
ADRs.

## Context

Auth systems often accumulate risky behavior through incremental feature asks:

- token formats become compatibility promises accidentally
- secrets appear in configs, logs, or tests
- user data arrives before storage and audit boundaries are designed
- password logic is added without lifecycle decisions
- OAuth-provider and OIDC-provider terminology is adopted before conformance is
  real

`go-auth` should keep these boundaries explicit and source-controlled.

## Product Principles

- Safe by default: never print, persist, log, or commit secret values or bearer
  tokens.
- Explicit over inferred: OAuth flow behavior, token behavior, runtime
  configuration, and database state are documented and tested.
- Small slices first: ship one GitHub OAuth + PKCE flow before provider
  abstraction or broader auth features.
- Standard-library first: add dependencies only when they clearly reduce risk.
- Operable before broad: startup validation, health, TTL bounds, and failure
  behavior matter before feature count.
- Compatibility is a promise: JWT, OIDC provider behavior, multi-provider
  support, and persistence choices require explicit specs before
  implementation.

## Goals

- Provide a small HTTP service for GitHub OAuth login and local token session
  issuance.
- Keep OAuth and token behavior easy to test without real GitHub network calls.
- Make runtime secret names and handling rules discoverable from the repo.
- Preserve a path to production hardening without locking into premature
  provider or storage choices.
- Give coding agents a reliable source-controlled context for safe auth work.

## Non-goals

- Managing, fetching, generating, storing, or rotating secret values in the
  first milestone.
- Becoming a general user directory.
- Implementing password auth before account lifecycle, storage, and recovery are
  specified.
- Claiming OAuth-provider or OIDC-provider conformance without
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

## Proposed First Slice

- `GET /oauth/github/start`
- `GET /oauth/github/callback`
- `POST /oauth/token/refresh`
- `POST /oauth/token/revoke`
- `GET /healthz`
- database-backed OAuth flow and token-session state
- standard-library-first implementation and standard-library-only tests by
  default

## Near-Term Candidates

- concrete database choice and migration plan
- API-client token delivery mode after the browser cookie MVP
- key identifiers and rotation windows if access tokens are signed
- structured audit events without token values
- JSON schema or OpenAPI documentation for API-client surfaces
- public Go validation package for downstream services
- configurable issuer value and claim validation if access tokens are signed
- readiness endpoint that reports non-secret configuration status

## Later Candidates

- persistence for revoked tokens or sessions
- asymmetric signing keys
- JWT or PASETO token support
- OAuth 2.0 token introspection compatibility mode
- user account model
- password auth with explicit hashing, reset, lockout, and audit policy
- additional OAuth providers
- OpenID Connect provider behavior
- deployment examples for one concrete runtime platform

## Options Considered

| Option | Benefits | Costs / Risks | Determination |
| --- | --- | --- | --- |
| GitHub OAuth + PKCE first | Useful MVP, real provider, exercises DB/session design | Requires provider fixtures and token-session design | Chosen draft direction |
| Internal service-token issuer first | Small, standard-library only, easy to test | Avoids user login and DB questions we need to answer | Superseded |
| JWT first | Familiar ecosystem, many clients | Pulls in compatibility and dependency decisions immediately | Defer until concrete need |
| User/password auth first | More visibly "auth product" | Requires storage, hashing, recovery, rate limit, audit, and abuse decisions | Rejected for first slice |
| OAuth/OIDC provider first | Standards-based direction | Large conformance and security surface | Rejected for first slice |

## Candidate Feature Slices

These are feature ideas, not approved implementation work. Turn accepted slices
into Beads issues before coding.

### 1. Database and Migration Decision

Choose the first database engine and migration workflow.

Value:

- makes OAuth flow and refresh-token persistence concrete
- creates a reviewable boundary before implementation
- avoids designing schema accidentally in code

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
