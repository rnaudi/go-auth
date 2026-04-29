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
only to reduce line count, and do not promote a couple of helpers or data
transfer structs into standalone packages. Split code when the new package
exposes a real reusable API with a clear contract and lower coupling.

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
- `vrnvu/go-sql` uses packages for durable components such as `client`,
  `query`, `workerpool`, and `metrics`; small mechanics stay inside the package
  that uses them.
- matklad's "Concrete Abstraction" frames a useful smell: if all uses are
  concrete, the abstraction probably has not earned its cost.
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
- the package removes meaningful coupling rather than hiding it behind another
  import

A package boundary is unsuccessful when the package only contains constants,
sentinel errors, a DTO, or one or two helpers. Those are usually package-local
implementation details until a second real caller or resource boundary exists.
Likewise, do not create a provider-neutral package while every use is still
GitHub-specific and concrete.

`internal/auth` remains useful as the browser-auth API. It coordinates OAuth
flow state, provider client calls, token-session primitives, storage, and HTTP
responses. It may own GitHub-only OAuth flow DTOs and PKCE mechanics while the
MVP has one provider. It should not own independent resource clients or
token-session primitives that are reused across packages.

## Goals / Non-goals

### Goals

- Make reusable package APIs for provider HTTP calls, secret handling, and
  token-session concepts.
- Keep the command and HTTP routing layers thin.
- Keep SQLite as the durable implementation, not as the owner of auth domain
  types.
- Make package dependencies readable from imports alone.
- Preserve the existing GitHub OAuth, refresh, logout, and access-token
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
| `internal/session` | Browser token names, token-session DTOs, refresh/logout sentinels, token issuance, and local session IDs. |
| `internal/auth` | Browser auth API, OAuth flow state, PKCE mechanics, storage contract, and orchestration across provider calls and token-session state. |
| `internal/auth/github` | GitHub OAuth authorization URL construction, code exchange, and user fetch. |
| `internal/httpserver` | HTTP route registration and service-level handlers. |
| `internal/storage/sqlite` | SQLite implementation of durable OAuth and token-session storage contracts. |

The storage layer may depend on `internal/auth` for the `auth.Store` contract
and OAuth flow records because those types are part of the browser-auth API,
not a standalone OAuth library. Do not create `internal/oauth` or
`internal/pkce` just to avoid that import.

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
- PKCE and OAuth state mechanics inside the auth flow that uses them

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

### Extract Anemic OAuth Helper Packages

- benefits: fewer lines in `internal/auth`, storage avoids importing auth
- drawbacks: creates Java-style package proliferation; packages such as
  `internal/oauth` and `internal/oauth/pkce` are not meaningful reusable APIs
  when they only hold DTOs, sentinels, constants, or PKCE helpers

Rejected. Keep these details in `internal/auth` until reuse proves a package.

## Implementation Plan

- **Phase 1: Document Boundaries** - record the reusable-package rule and
  update architecture/style docs.
- **Phase 2: Extract Real APIs** - move secrets, GitHub provider HTTP calls,
  and token-session concepts into focused packages.
- **Phase 3: Keep Small Mechanics Local** - keep GitHub-only OAuth flow state
  and PKCE helpers in `internal/auth` until they become a real API.
- **Phase 4: Repoint Storage Contracts** - make SQLite implement the auth
  storage contract using `auth` and `session` domain types.
- **Phase 5: Tighten Tests** - update integration tests to exercise the same
  behavior through the new package boundaries.

## Consequences

### Positive

- The package graph better explains the system.
- Future provider, token, and storage changes have smaller review surfaces.
- Storage imports the auth contract instead of an anemic OAuth DTO package.
- Tests can target reusable behavior without reaching into a broad auth file.

### Negative

- More packages exist under `internal/`.
- Some names move, so tests and call sites need a mechanical update.
- The first refactor must be kept behavior-preserving to avoid mixing design
  cleanup with product changes.
- Some small helpers remain in larger files or packages because that is clearer
  than extracting a package too early.

## Open Questions

- Should a future OAuth-compatible introspection endpoint become a separate
  HTTP boundary, or should `go-auth` continue exposing only project-owned
  validation endpoints?
- Should provider-independent identity types grow out of `internal/session`
  after a second provider exists?

## Design Drift

This design is drifting if:

- `internal/auth` grows new provider-specific HTTP client logic
- package APIs expose raw implementation tables or handler details
- new packages exist only to move code, not to create a reusable API
- `internal/oauth`, `internal/pkce`, or similar packages appear before a second
  provider or second caller proves the boundary

## Future Work

- Add a second-provider design before introducing provider-independent OAuth
  abstractions.
- Add OAuth-compatible introspection only if a future spec accepts
  authorization-server compatibility.

## References

- `docs/architecture.md`
- `docs/go.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `https://google.github.io/styleguide/go/`
- `https://github.com/golang/go/tree/master/src`
- `https://github.com/vrnvu/go-sql`
- `https://matklad.github.io/2020/08/15/concrete-abstraction.html`
- `https://github.com/rust-lang/rust-analyzer/blob/master/docs/book/src/contributing/style.md`
- `https://github.com/tigerbeetle/tigerbeetle/blob/main/docs/TIGER_STYLE.md`
