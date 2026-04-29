---
id: 0002
title: SQLite Persistence
status: accepted
authors: ["arnau.diaz"]
tags: ["database", "sqlite", "persistence", "migrations", "cgo"]
created: 2026-04-28
accepted: 2026-04-28
implemented: 2026-04-28
superseded-by:
---

# Design 0002: SQLite Persistence

## Status

Accepted.

The project will use SQLite for the first persistence implementation, through
`github.com/mattn/go-sqlite3`.

## Summary

Use SQLite through Go's `database/sql` package for the GitHub OAuth + PKCE MVP.
Because the Go standard library does not include a SQLite driver, use
`github.com/mattn/go-sqlite3` as the first approved production dependency. Keep
migrations project-owned and boring: ordered SQL migrations applied through a
small Go migration runner.

## Context

Spec 02 requires durable server-side state for OAuth flows, local users, GitHub
account links, token sessions, and opaque access tokens. Spec 05 left the
database engine open.

The project quality bar starts with the standard library. For SQLite, the
standard library gives us `database/sql`, transactions, context-aware calls,
and connection pooling, but no SQLite driver. A dependency is therefore
required if SQLite is the engine.

SQLite is a good MVP fit because it gives local durability, transactions,
simple development setup, and integration tests that do not require an external
database service.

## Mental Model

SQLite is the process-local durable state boundary. `go-auth` owns the schema,
migration order, and transaction semantics. Domain code should depend on small
storage methods, not on ad hoc SQL scattered through HTTP handlers.

The database file is protected data. It contains user identity metadata,
activity timestamps, bearer-derived hashes, OAuth flow hashes, and
bearer-adjacent verifier material.

## Goals / Non-goals

### Goals

- Choose SQLite as the MVP database engine.
- Choose one SQLite driver and record why it is allowed.
- Keep migrations in the repository and test them with the standard library.
- Support local and CI integration tests with temporary SQLite databases.
- Preserve transaction semantics needed for single-use OAuth flows and
  refresh-token rotation.

### Non-goals

- Choose a production deployment topology.
- Add PostgreSQL support.
- Add an external migration tool.
- Add ORM, query builder, fixture framework, or testcontainer dependency.
- Store plaintext access tokens, refresh tokens, OAuth state, or provider
  tokens.

## Decision

Use SQLite as the first database engine.

Use Go's `database/sql` package with the `github.com/mattn/go-sqlite3` driver.

Reasons:

- `database/sql` keeps the application boundary standard-library shaped.
- `github.com/mattn/go-sqlite3` is mature, widely used, and directly wraps
  SQLite.
- SQLite lets the normal integration suite use temporary files instead of a
  separate database service.
- The driver is a real dependency, but it is limited to the persistence
  boundary and replaces no standard-library functionality because no
  standard-library SQLite driver exists.

Tradeoffs:

- `github.com/mattn/go-sqlite3` requires cgo and a C compiler.
- Builds and cross-compilation must account for cgo.
- The repository does not track `sqlite3-binding.c`, the large bundled SQLite
  amalgamation file. Builds must use `-tags libsqlite3` and link against the
  system SQLite library.

Use project-owned SQL migrations:

- a `schema_migrations` table records applied versions
- migrations are ordered in code
- migrations run in transactions
- no external migration binary is required

Vendor Go dependencies with `go mod vendor`. Normal checks should use
`-mod=vendor -tags libsqlite3` so CI and local builds use the checked-in Go
dependency tree and system SQLite.

## Operability and Observability

The service should not log database rows or raw SQL parameter values for auth
tables. Migration failures may include the safe migration version and name, but
not row contents, token hashes, provider responses, or secret material.

SQLite database files and backups must be treated as protected data.

The first implementation should enable:

- foreign key enforcement
- a bounded busy timeout
- write-ahead logging for file-backed databases where supported

## Stability and Compatibility

The schema becomes an operational contract once migrations are applied to a
database file. Destructive schema changes require a follow-up design or an
explicit migration plan.

The storage package is internal. Its Go API is not a public compatibility
promise.

## Spec Impact

This design resolves the database-engine open question in:

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/07-access-token-format.md`
- `docs/designs/0001-github-oauth-pkce-mvp-plan.md`

Those specs should continue to describe behavior and invariants. Engine-specific
SQL and migration mechanics belong here and in code.

## Alternatives Considered

### PostgreSQL

- benefits: strong production default, mature operational story, concurrent
  writers, familiar server-side permissions
- drawbacks: requires an external service for local and CI integration tests;
  needs a Go driver dependency anyway; adds deployment decisions before the MVP
  needs them
- decision: defer

### `modernc.org/sqlite`

- benefits: cgo-free SQLite driver; easier cross-compilation and simpler CI
  toolchain
- drawbacks: less conventional for SQLite-backed Go services; larger generated
  dependency surface; not the user's preferred maturity tradeoff
- decision: reject for the first implementation

### In-memory storage

- benefits: easiest tests and no dependency
- drawbacks: fails the MVP durability requirement; cannot prove restart,
  replay, or revocation behavior
- decision: reject

### Custom file storage

- benefits: no external dependency
- drawbacks: recreates transaction, locking, indexing, and migration behavior
  poorly; high risk for auth state
- decision: reject

## Implementation Plan

- **Phase 1: Storage substrate** - add the SQLite driver, an internal storage
  package, connection setup, migration runner, and schema tests.
- **Phase 2: MVP schema** - create tables for users, OAuth accounts, OAuth
  flows, token sessions, and access tokens.
- **Phase 3: Domain storage methods** - add focused methods only as auth
  behavior is implemented.
- **Phase 4: Concurrency tests** - prove single-use OAuth flow consumption and
  refresh-token single-winner rotation against SQLite transactions.

## Consequences

### Positive

- Local and CI integration tests can use temporary files.
- No external database service is needed for the MVP.
- The persistence boundary stays explicit and small.
- SQLite transactions can enforce the single-use behavior the auth specs need.
- The driver choice favors maturity and ecosystem familiarity.

### Negative

- The project now has a production dependency.
- The repository now vendors that dependency.
- The build now requires cgo, a C compiler, and system SQLite headers/library.
- SQLite write concurrency is limited and must be respected.
- Future server deployment may outgrow SQLite and require a new design.
- The driver must be reviewed during upgrades.

## Open Questions

- What database path environment variable should the service use when auth
  persistence is wired into startup?
- Which retention windows should cleanup use for consumed flows, expired
  sessions, and access-token rows?
- Should the first production deployment back up SQLite with file snapshots,
  application-level exports, or a platform-specific backup mechanism?

## Design Drift

This design no longer fits if:

- the service needs multi-writer horizontal scaling
- operators require central database permissions and observability
- CI or releases cannot support cgo reliably
- auth behavior requires database features SQLite cannot enforce cleanly

## Future Work

- PostgreSQL design if deployment needs outgrow SQLite.
- Backup and restore runbook.
- Cleanup command or background cleanup policy.
- Operator-facing migration status command.

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/07-access-token-format.md`
- `docs/notes/2026-04-27-stdlib-quality-bar.md`
- SQLite documentation: `https://sqlite.org/docs.html`
- `github.com/mattn/go-sqlite3` package documentation:
  `https://pkg.go.dev/github.com/mattn/go-sqlite3`
