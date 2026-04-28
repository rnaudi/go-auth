# Testing Style

This document defines how `go-auth` tests should be written.

The short version:

```text
tests are change detectors
```

A good test fails when behavior that matters changes. Formatting, vetting, and
CI checks are part of the same change-detection system.

The testing bias is feature-oriented and boundary-oriented: test behavior users
or callers depend on, then keep IO behind small boundaries so the fast suite can
exercise most logic without real external resources.

## Test Entry Point

Use one normal test command locally and in CI:

```bash
go test -mod=vendor -tags libsqlite3 ./...
```

Do not create environment-specific test suites for normal development. Tests
should not require real secrets, real identity providers, external networks,
production data, or machine-local state beyond temporary files and localhost
fixtures.

## Standard-Library Only

Use the Go standard library for tests by default:

- `testing`
- `net/http/httptest`
- `testing/fstest` when useful
- standard packages such as `context`, `time`, `crypto/rand`, and `net/http`

Do not add external assertion, mocking, snapshot, or test-framework libraries
without an approved ADR. The testing style should be good enough to read like
standard-library Go.

## Test Shape

Each test should:

1. arrange visible input
2. call the system under test through a public or stable package boundary
3. compare the result to an expected value or observable output

Prefer public API and stable package boundaries over unexported helpers. Tests
should validate observable behavior and workflows, not private implementation
steps. In this repository, an `internal/...` package can still expose a stable
package boundary for neighboring packages.

Prefer descriptive names:

```go
func TestValidateRejectsExpiredToken(t *testing.T)
func TestIssueTokenRequiresAdminBearer(t *testing.T)
```

Use one logical assertion per test when practical. Multiple concrete assertions
are fine when they verify one behavior, such as status code plus response body.

Use table-driven tests when the cases make branch coverage or boundary coverage
clearer. Do not force a table around a single workflow; a straight-line
integration test is often easier to read.

## Parallel and Isolated

Tests run fast because they are isolated and parallel by default.

Every top-level test must call `t.Parallel()` at the start of the body, before
setup. Subtests created with `t.Run` must also call `t.Parallel()` unless they
intentionally depend on serial ordering.

Use `t.Context()` for test-scoped operations that accept `context.Context`.
Only use `context.Background()` in tests when the test is explicitly proving
root-context behavior.

If a test cannot run in parallel, add a short comment that names the shared
resource or ordering constraint. Prefer fixing the shared state with temp dirs,
local `httptest` servers, injected clocks, deterministic readers, and per-test
stores instead of opting out.

## Assertion Pattern

Prefer direct got/want checks:

```go
if got != want {
    t.Fatalf("status mismatch: got %d want %d", got, want)
}
```

For structs, compare whole values when readable:

```go
if got != want {
    t.Fatalf("claims mismatch\ngot:  %+v\nwant: %+v", got, want)
}
```

For slices, maps, and richer values, keep comparisons explicit and readable.
If a future helper is needed, it should live close to the tests that use it and
produce clear failure messages.

Avoid assertion packages. A failed test should say what behavior changed
without requiring a custom assertion DSL.

## Black-Box Bias

Tests should behave like callers.

- Prefer testing package behavior over private helper implementation.
- Test token behavior through the approved auth package boundary.
- Test HTTP behavior through `net/http/httptest` once an HTTP boundary exists.
- Test environment loading through fake environment maps.
- Test private helpers only when they are pure, risky, and awkward to observe
  through a better boundary.
- Avoid tests that lock in incidental implementation details.
- If a private helper needs extensive direct testing, consider extracting a
  clearer package boundary.

## Whole-Value Assertions

When a function returns a value type, compare the whole expected value when it
is readable:

```go
if got != want {
    t.Fatalf("claims mismatch\ngot:  %+v\nwant: %+v", got, want)
}
```

Field-by-field assertions can miss changes when new fields are added. Rendered
JSON is an exception: assert on stable required fields and status codes, not
every byte of formatting, unless a snapshot-style contract is explicitly added.

## Visible Test Data

Keep important input values in the test body.

- Inline small JSON request bodies.
- Inline fake environment-variable names.
- Use local helper functions for repeated setup only when they make the test
  easier to read.
- Avoid shared fixtures that force readers to jump across files to understand
  behavior.

## Resource Boundaries

Use resource boundaries to decide test shape:

| Resource | Small test | Larger test |
| --- | --- | --- |
| CPU and memory only | normal package test | property or table test if needed |
| Filesystem | temp directory | integration-style test |
| Network | `httptest` server or fake client | no external network |
| Environment | fake environment map | controlled process env only when needed |
| Time | injected clock | no sleeps |
| Randomness | deterministic reader | real randomness only at startup boundary |

For `go-auth`, token signing, token validation, config parsing, TTL bounds, and
status-code mapping should stay fast unit or handler tests. HTTP behavior should
use `net/http/httptest`, never a real production listener.

Treat this table as a design signal, not a bureaucracy. If a test needs
external network, real credentials, wall-clock sleeps, or global machine state,
the product boundary probably needs another extraction.

## Fakes and Contracts

Prefer fakes over mocks.

A fake implements the same boundary as the real resource with a small in-memory
or deterministic implementation. A mock that asserts call order usually tests
wiring rather than behavior.

Current useful boundaries:

- `Environment` for runtime configuration control
- `Clock` for expiry behavior
- `io.Reader` for token ID generation
- `http.Handler` for HTTP behavior

When a fake represents a real boundary with subtle behavior, write contract
tests that exercise both the fake and the real implementation where practical.

## Secret-Safe Tests

Tests must never depend on real secret values.

- Use fake values such as `test-signing-key-...` only inside test-controlled
  environments.
- Always assert fake secret values are absent from error strings and rendered
  responses when the test exercises secret handling.
- Do not commit private URLs, production logs, real bearer tokens, real signing
  keys, customer data, or password material as fixtures.
- Redaction behavior is part of the security contract and should have focused
  tests.

## Failure Modes

For every auth behavior change, consider tests for:

- success
- missing or invalid admin bearer
- malformed JSON
- invalid config
- invalid token
- expired token
- secret redaction
- TTL bounds
- unsupported method
- bounded network failure when a future feature adds network IO

Do not over-test every combination if a smaller table proves the rule.

Prefer risk-driven coverage over coverage theater. A small number of tests that
exercise the public behavior, error boundary, and secret-safety invariant is
better than many brittle tests that mirror internal branches.

## Property Tests

Use `testing/quick` for invariants when generated inputs would find meaningful
edge cases. Keep the property small, deterministic, and tied to public behavior.
Do not add external property-testing libraries without an approved ADR.

## Anti-Patterns

- Hidden setup that changes what the test means.
- Tests that assume global environment state.
- Tests that reach external networks.
- Tests that use real credentials.
- `time.Sleep` for expiry behavior.
- Field-by-field assertions for returned value objects when whole-value
  comparison is clearer.
- Comparing token strings when the important behavior is validation.
- Mocks that verify implementation chatter instead of observable behavior.
- TODOs without Beads issue IDs.

## Review Checklist

- Would this test fail for the behavior change it claims to protect?
- Can a reader understand the input without chasing fixtures?
- Does the test avoid real secrets and private infrastructure?
- Does it use a fake at the right resource boundary?
- Does every top-level test and subtest call `t.Parallel()`, or document why it cannot?
- Is the failure message useful enough to debug quickly?

## References

- [Arnau's Testing Links](https://arnau.bearblog.dev/links/)
- [How to Test](https://matklad.github.io/2021/05/31/how-to-test.html)
- [Unit and Integration Tests](https://matklad.github.io/2022/07/04/unit-and-integration-tests.html)
- [The argument against clearing the database between tests](https://calpaterson.com/against-database-teardown.html)
- [Why Good Developers Write Bad Unit Tests](https://mtlynch.io/good-developers-bad-tests/)
- [SMURF: Beyond the Test Pyramid](https://testing.googleblog.com/2024/10/smurf-beyond-test-pyramid.html)
- [Risk-Driven Testing](https://testing.googleblog.com/2014/05/testing-on-toilet-risk-driven-testing.html)
- [Test Sizes](https://testing.googleblog.com/2010/12/test-sizes.html)
- [Testing on error handling code](https://www.usenix.org/system/files/conference/osdi14/osdi14-paper-yuan.pdf)
- [TODOs aren't for doing](https://sophiebits.com/2025/07/21/todos-arent-for-doing)
