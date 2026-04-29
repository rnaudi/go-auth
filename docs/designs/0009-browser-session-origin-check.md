---
id: 0009
title: Browser Session Origin Check
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "http", "csrf", "cookies", "browser-session"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0009: Browser Session Origin Check

## Status

Accepted and implemented.

## Summary

Enforces the Origin part of the browser-session CSRF contract for
cookie-authenticated session mutations. `POST /session/refresh` and
`DELETE /session` reject requests whose `Origin` header is present and does not
match the configured public origin.

## Context

`docs/spec/04-session-and-token-delivery.md` requires two defenses for
cookie-authenticated unsafe requests:

- a matching `Origin` header when the browser sends one
- a CSRF header matching the session CSRF cookie

The implementation already checked the CSRF cookie/header proof. It did not yet
check `Origin`. Because credential cookies are sent automatically by browsers,
that left the implementation behind the documented browser-session contract.

## Mental Model

The CSRF cookie/header proof proves that same-site browser code can read the
non-secret CSRF value and echo it. The Origin check rejects cross-site unsafe
requests before any token rotation, replay handling, or logout mutation reaches
storage.

Key invariants:

- no failed Origin check mutates token-session state
- no failed Origin check reveals whether the refresh token is otherwise valid
- missing `Origin` remains allowed because some non-browser clients and older
  browser paths omit it
- matching is exact after normalizing the configured public origin
- safe `GET` routes do not use this check

## Goals / Non-goals

### Goals

- Enforce the documented Origin rule for browser session mutations.
- Keep the check local to the auth HTTP boundary.
- Preserve current local development behavior for requests without `Origin`.
- Return a generic `403 Forbidden` for mismatches.
- Cover the behavior with `httptest` integration tests.

### Non-goals

- Fetch or validate provider state.
- Add CORS support.
- Add referer fallback logic.
- Add a configurable list of allowed origins.
- Change cookie names, paths, SameSite values, or token formats.
- Add JSON error bodies or detailed CSRF diagnostics.

## Decision

For cookie-authenticated unsafe session routes:

```text
POST   /session/refresh
DELETE /session
```

if `Origin` is present, normalize it with the same public-origin rules used at
startup and require it to match the service's configured public origin exactly.

Responses:

- matching Origin: continue to the existing CSRF proof and storage behavior
- missing Origin: continue to the existing CSRF proof and storage behavior
- malformed or mismatched Origin: return `403 Forbidden`

The response body remains the standard `http.Error` text for the status code.
It must not include the received origin, cookie values, CSRF value, refresh
token, session ID, database details, or provider details.

## Operability and Observability

Deployments should configure `GO_AUTH_PUBLIC_ORIGIN` to the canonical browser
origin that users reach. Reverse proxies must preserve or set request headers so
the browser sees that same origin during login and session mutations.

The first implementation does not log failed Origin checks. Future structured
audit events may record safe aggregate facts, but this change only enforces the
request contract.

## Stability and Compatibility

Requests without `Origin` keep working. This preserves local scripts, tests,
and non-browser tools that call session endpoints with explicit cookies and
CSRF proof.

Requests with a cross-site or malformed `Origin` now fail with `403 Forbidden`.
That is a tightening of the documented security contract, not a route or token
format change.

## Alternatives Considered

### Require Origin on every unsafe request

- benefits: stricter browser-origin contract
- drawbacks: breaks older clients and local tools that omit Origin while still
  sending explicit CSRF proof
- decision: reject for the MVP; enforce only when present

### Use Referer fallback

- benefits: can cover some requests without Origin
- drawbacks: Referer contains more URL data, is often stripped, and adds
  disclosure and parsing surface
- decision: reject

### Add an allowlist

- benefits: supports more deployment shapes
- drawbacks: broadens configuration before a deployment-topology spec exists
- decision: reject for now; exact public-origin match is the MVP rule

## Implementation Notes

- Add an auth-service helper that validates `Origin` against the already
  normalized public origin.
- Call it before storage mutations in refresh and logout.
- Keep missing Origin valid.
- Add integration coverage for mismatched Origin on refresh and logout and for
  matching Origin on refresh.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- The implementation matches the browser-session CSRF spec.
- Cross-site unsafe requests with credential cookies are rejected before state
  mutation.
- The behavior remains testable with standard-library `httptest`.

### Negative

- Misconfigured public origin values will surface as `403 Forbidden` on browser
  session mutations.
- Multi-origin deployments need a future spec rather than ad hoc config.

## Design Drift

Revisit this design if:

- `go-auth` supports multiple public browser origins
- API-client token delivery needs non-browser session mutation routes
- CORS is added
- structured audit events start recording safe CSRF failure metadata
