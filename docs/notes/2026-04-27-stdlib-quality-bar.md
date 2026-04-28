# Standard-Library Quality Bar

This note captures the intended engineering bar for `go-auth`.

## Principle

Write `go-auth` as if we were designing OAuth-related code for the Go standard
library.

That does not mean `go-auth` should become part of the standard library. It
means the code should be conservative, direct, boring, reviewable, and durable
enough that a standard-library maintainer would recognize the style:

- minimal API surface
- minimal dependencies
- explicit state machines and protocol steps
- simple data structures
- predictable errors
- careful naming
- clear security boundaries
- strong tests written with the standard library

## Dependency Bar

The default dependency set is the Go standard library.

Before adding any production dependency, write down:

- which standard-library approach is insufficient
- what security or correctness risk the dependency reduces
- who maintains the dependency
- what transitive dependencies it brings
- how it affects long-term compatibility

For OAuth, PKCE, token handling, cookies, HTTP, cryptographic hashing, random
generation, encoding, and tests, start with standard-library packages.

## API Bar

APIs should look like Go:

- small interfaces at real resource boundaries
- concrete types returned by constructors
- explicit error returns
- no clever option machinery before it is clearly needed
- no framework-shaped abstractions
- no hidden global state
- no protocol behavior hidden behind magic helpers

Protocol code should make the OAuth step being performed obvious from local
context.

A package is the modularity boundary. A large file can be acceptable when one
package owns one coherent API; a small file is not automatically better if it
only hides coupling. Split code when the new package is reusable on its own,
has a clear contract, and lowers dependency pressure on the orchestration
layer.

Do not create anemic packages. A package that only exports constants, sentinel
errors, a DTO, or one or two helpers is usually worse than keeping that code in
the package that uses it. The `vrnvu/go-sql` example is a useful shape: packages
map to durable components such as `client`, `query`, `workerpool`, and
`metrics`; local mechanics stay local until they earn a package boundary.
Matklad's concrete-abstraction rule is the same warning in another form: when
all uses are concrete, a generic abstraction often adds names and indirection
without semantic compression.

For new feature work, inspect the relevant Go standard library source when an
analog exists. For example, compare HTTP work with `net/http`, storage work
with `database/sql`, tests with `testing` and `httptest`, lifecycle work with
`context` and `os/signal`, and token primitives with `crypto/*` and
`encoding/base64`.

## Testing Bar

Tests should use the standard library:

- `testing`
- `net/http/httptest`
- `testing/fstest` when useful
- standard packages such as `context`, `time`, `crypto/rand`, and `net/http`

No external assertion, mocking, snapshot, or test-framework libraries by
default.

Prefer got/want assertions:

```go
if got != want {
    t.Fatalf("status mismatch: got %d want %d", got, want)
}
```

Use helper functions for repeated setup, not for hiding the behavior under test.
Helpers should call `t.Helper()` and keep important inputs visible in the test
body.

## OAuth-Specific Bar

OAuth code should make security-sensitive values and checks explicit:

- state generation and verification
- PKCE verifier and challenge generation
- redirect URI validation
- authorization code exchange
- provider token response validation
- refresh-token hashing and rotation
- cookie or JSON token delivery decisions
- CSRF and replay protections

No real provider secrets, access tokens, refresh tokens, ID tokens, or GitHub
tokens belong in tests or docs.

## Design Consequence

The MVP spec should be written before code. If a proposed shortcut would not
survive review under this quality bar, it should not be part of the MVP.
