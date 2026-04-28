---
id: 0005
title: Reusable Go Package Boundaries
status: accepted
authors: ["arnau.diaz"]
tags: ["go", "architecture", "packages", "style"]
created: 2026-04-28
accepted: 2026-04-28
implemented: 2026-04-28
superseded-by:
---

# Design 0005: Reusable Go Package Boundaries

## Status

Accepted.

## Summary

Use Go packages as the project modularity boundary. Do not split large files
only to reduce line count; split code when the new package exposes a small,
reusable API with a clear contract and lower coupling.

## Context

The first OAuth implementation proved the product behavior, but it concentrated
too many concerns in `internal/auth`: HTTP handlers, GitHub provider calls,
PKCE, high-entropy secret generation, token-session state, cookie names, and
storage DTOs. That shape is easy to grow quickly and hard to review later.

The project quality bar says the implementation should feel like Go standard
library code. That implies small packages with documented contracts and few
dependencies, not framework-shaped abstractions or mechanical file splits.

Relevant external guidance:

- Go style emphasizes clarity, simplicity, least mechanism, and small
  interfaces.
- rust-analyzer treats component API expansion and new component dependencies
  as higher-risk changes than internal edits.
- TigerBeetle emphasizes tight scopes, clear mental models, explicit
  invariants, and functions that stay small enough to reason about.

## Mental Model

A package is a reusable module. A file is an editing convenience.

Each package should answer one question:

```text
what can a caller do with this API without knowing its implementation?
```

The package boundary is successful when:

- exported names describe a stable domain concept
- callers do not need to know storage tables, HTTP handlers, or provider JSON
- invariants are enforced or documented near the type that carries them
- tests can exercise the package without building the whole service
- dependencies point inward toward primitives, not sideways through a broad
  orchestration package

`internal/auth` remains useful, but only as orchestration: it coordinates the
OAuth flow, provider client, token-session primitives, storage, and HTTP
responses. It should not own all lower-level concepts.

## Goals / Non-goals

### Goals

- Make reusable package APIs for provider, PKCE, secret, and token-session
  concepts.
- Keep the command and HTTP routing layers thin.
- Keep SQLite as the durable implementation, not as the owner of auth domain
  types.
- Make package dependencies readable from imports alone.
- Preserve the existing GitHub OAuth, refresh, revoke, and access-token
  validation behavior.

### Non-goals

- Do not add a generic OAuth framework.
- Do not add another provider.
- Do not introduce new production dependencies.
- Do not split packages merely because a file is long.
- Do not create public module APIs outside `internal/` yet.

## Decision

Introduce reusable internal package boundaries:

| Package | Responsibility |
| --- | --- |
| `internal/secret` | High-entropy URL-safe secret generation and fixed-size lookup hashing. |
| `internal/oauth` | Durable OAuth flow state, provider identifiers, state generation, and OAuth flow sentinel errors. |
| `internal/oauth/pkce` | PKCE verifier generation and S256 challenge calculation. |
| `internal/oauth/github` | GitHub OAuth authorization URL construction, code exchange, and user fetch. |
| `internal/session` | Browser token names, token-session DTOs, refresh/revoke sentinels, token issuance, and local session IDs. |
| `internal/auth` | Orchestration across HTTP request state, provider calls, token-session state, and storage. |
| `internal/httpserver` | HTTP route registration and service-level handlers. |
| `internal/storage/sqlite` | SQLite implementation of durable OAuth and token-session storage contracts. |

The storage layer should depend on `internal/oauth` and `internal/session`
domain types rather than depending on `internal/auth`. This keeps `auth` from
becoming the root package for every concept.

Before implementing a feature, check the relevant Go standard library source
when an analogous package exists. For this codebase, useful references include:

- `net/http` for handlers, routing, cookies, and server lifecycle
- `database/sql` for context-aware storage boundaries
- `testing` and `net/http/httptest` for tests
- `context` and `os/signal` for process and request lifecycles
- `crypto/*` and `encoding/base64` for token and PKCE primitives

## Operability and Observability

This design does not change runtime behavior. It should make future behavior
easier to review by localizing:

- provider network failures in the provider client package
- token-session state transitions in session/storage contracts
- HTTP status-code mapping in auth/httpserver
- secret generation and hashing in one primitive package

## Stability and Compatibility

All new packages are under `internal/`, so they are not external Go module
contracts. Within the repository, treat exported symbols in these packages as
component APIs: changes should be intentional and reviewed as API changes.

No database migration is required for this design. Existing cookie names,
token prefixes, and SQLite data remain compatible.

## Alternatives Considered

### Split `auth.go` Into More Files

- benefits: faster navigation, smaller diffs
- drawbacks: does not reduce coupling, does not create reusable APIs, and can
  hide that one package still owns too many concepts

Rejected as insufficient by itself.

### Keep One Broad `auth` Package

- benefits: minimal movement, fewer imports
- drawbacks: makes every new auth concept depend on the orchestration package;
  storage imports handler-level concepts; tests lock into private details

Rejected because it does not scale to more auth behavior.

### Create a Generic OAuth Framework

- benefits: may support future providers
- drawbacks: premature abstraction; GitHub is the only provider in the MVP;
  OAuth details should stay explicit

Rejected until a second provider forces shared abstractions.

## Implementation Plan

- **Phase 1: Document Boundaries** - record the reusable-package rule and
  update architecture/style docs.
- **Phase 2: Extract Primitive APIs** - move secrets, PKCE, GitHub provider,
  OAuth flow, and token-session concepts into focused packages.
- **Phase 3: Repoint Storage Contracts** - make SQLite depend on OAuth/session
  domain packages instead of broad auth orchestration.
- **Phase 4: Tighten Tests** - update integration tests to exercise the same
  behavior through the new package boundaries.

## Consequences

### Positive

- The package graph better explains the system.
- Future provider, token, and storage changes have smaller review surfaces.
- Storage no longer depends on HTTP/auth orchestration concepts.
- Tests can target reusable behavior without reaching into a broad auth file.

### Negative

- More packages exist under `internal/`.
- Some names move, so tests and call sites need a mechanical update.
- The first refactor must be kept behavior-preserving to avoid mixing design
  cleanup with product changes.

## Open Questions

- Should a future HTTP introspection endpoint live under `internal/session` or
  remain an `internal/auth` orchestration concern?
- Should provider-independent identity types grow out of `internal/session`
  after a second provider exists?

## Design Drift

This design is drifting if:

- `internal/auth` grows new provider-specific client logic
- storage imports `internal/auth`
- package APIs expose raw implementation tables or handler details
- new packages exist only to move code, not to create a reusable API

## Future Work

- Add a second-provider design before introducing provider-independent OAuth
  abstractions.
- Add HTTP introspection only after service authentication is specified.

## References

- `docs/architecture.md`
- `docs/go.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `https://google.github.io/styleguide/go/`
- `https://github.com/golang/go/tree/master/src`
- `https://github.com/rust-lang/rust-analyzer/blob/master/docs/book/src/contributing/style.md`
- `https://github.com/tigerbeetle/tigerbeetle/blob/main/docs/TIGER_STYLE.md`
