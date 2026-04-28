# Go Style

This document is the Go style guide for `go-auth`.

Use it with `docs/development.md`, `docs/testing.md`, and the relevant spec or
ADR for the change.

## Tooling

The Go module exists. Before committing Go changes, run the real format, test,
vet, and build commands in `docs/development.md`.

The quality bar is captured in
`docs/notes/2026-04-27-stdlib-quality-bar.md`: write `go-auth` as if we were
designing OAuth-related code for the Go standard library.

Use modern Go features available to the module's declared Go version. Prefer
current standard-library APIs when they make lifecycle, cancellation, iteration,
or comparisons clearer without adding cleverness. For example, tests should use
`testing.T.Context()` for test-owned context values, and long-running processes
should derive work from an explicit root context such as `signal.NotifyContext`.

## Package Boundaries

- Treat a package as a reusable API boundary and a file as an editing
  convenience. Do not split files unless the resulting package API has a clear
  responsibility and contract.
- Avoid anemic packages. A package with only constants, sentinel errors, a DTO,
  or one or two helpers usually has not earned the boundary.
- Apply the concrete-abstraction test: if every caller is concrete and no code
  is genuinely generic over the abstraction, keep the concrete code local.
- Prefer package shapes like `vrnvu/go-sql`: packages named after durable
  components with real behavior (`client`, `query`, `workerpool`, `metrics`),
  with small mechanics kept local to the package that uses them.
- Keep the command entry point thin. It should load config, wire dependencies,
  start the HTTP server, and exit.
- Keep environment loading and validation separate from auth logic.
- Keep token claims, signing, validation, and expiry behavior separate from HTTP
  handling.
- Keep HTTP routing, JSON parsing, status codes, and authorization in an HTTP
  boundary.
- Keep resource access behind small interfaces when tests need control over
  local state, such as environment and clock access.
- Before adding or reshaping a package, check the analogous Go standard
  library source when one exists. Use `net/http` for HTTP boundaries,
  `database/sql` for storage boundaries, `testing` and `httptest` for tests,
  `context` and `os/signal` for lifecycle, and `crypto/*` plus
  `encoding/base64` for token primitives.

HTTP handlers should not contain token-format business logic. Token logic
should remain testable without opening a listener or spawning a subprocess.

## Naming

- Use Go mixed caps: `tokenID`, `HTTPServer`, `URL`.
- Use short, lowercase package names.
- Avoid `util`, `common`, `helper`, and broad shared packages.
- Keep receiver names short and consistent.
- Avoid repeating the package name in exported symbols when the package already
  provides the context.
- Prefer domain names that preserve auth meaning: `signingKey`, `adminToken`,
  `claims`, `subject`, `audience`, `expiresAt`.

## Ownership and Values

- Prefer `string`, `[]byte`, and value structs at clear domain boundaries.
- Copy secret-bearing byte slices when storing them on long-lived structs.
- Pass `context.Context` at boundaries that may later gain IO, persistence, or
  cancellation.
- Do not introduce broad option structs until repeated call sites justify them.
- Prefer straightforward code over clever generic abstractions.

## Error Handling

- Return `error` for fallible operations.
- Handle errors immediately and keep the success path clear.
- Error strings should start lowercase and not end with punctuation.
- Wrap errors when the caller can use the added context.
- Use sentinel errors only when callers need stable classification with
  `errors.Is`.
- Do not panic in production paths except for impossible internal invariants,
  and the message must explain the invariant.
- User-facing errors should be actionable and safe to print.
- Config errors should identify the safe environment-variable name, not dump raw
  values.

## Secret Safety

The central security rule applies to Go code:

```text
never print, persist, log, or commit secret values
```

- Do not include signing keys, admin tokens, bearer tokens, request bodies, or
  protected data in errors.
- Do not log auth request or response bodies without an ADR for safe logging.
- Do not add `String` or debug-style methods to secret-bearing types unless the
  output is redacted.
- Tests that use fake secret values must assert those values do not appear in
  errors or rendered responses when secret handling is under test.
- Compare bearer tokens with constant-time comparison over fixed-length hashes.

## Types and APIs

- Use explicit domain types when they make invalid states harder to represent.
- Keep structs small and purpose-specific.
- Prefer closed status values or small enums where the set is stable.
- Keep interfaces at resource edges: environment, filesystem, network,
  process, clock, random source, and storage.
- Accept interfaces at consumers, return concrete types from constructors.
- Keep public APIs minimal until there is a documented external contract.

## Comments and Documentation

- Comments should explain intent, invariants, or non-obvious constraints.
- Avoid comments that restate the code.
- Exported symbols that become part of a package contract should have Go doc
  comments.
- Every TODO needs a Beads issue ID or should not be committed.
- Follow `docs/documentation.md` for prose and code-comment style.

## Dependencies

The current implementation uses the Go standard library plus
`github.com/mattn/go-sqlite3` for SQLite persistence. That dependency is
approved by `docs/designs/0002-sqlite-persistence.md` because the Go standard
library does not include a SQLite driver.

Dependencies are vendored. Use `-mod=vendor -tags libsqlite3` for normal
checks and review vendor changes as part of dependency changes. The large
`go-sqlite3` SQLite amalgamation file is intentionally ignored; builds link
against the system SQLite library.

Add dependencies only when they remove meaningful complexity or risk:

- prefer dependencies already used by the project
- consider maintenance, license, transitive dependency load, and vulnerability
  history
- check whether the standard library is enough
- security-sensitive dependency decisions should usually have an ADR

## Review Checklist

- Does the change preserve the spec or ADR contract?
- Is the command layer still thin?
- Are resource boundaries testable?
- Are required failures represented as errors, not panics?
- Are secret values impossible to leak through errors, logs, JSON responses, or
  tests?
- Does the approved Go quality gate pass without suppressions?
