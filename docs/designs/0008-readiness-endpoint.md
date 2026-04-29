---
id: 0008
title: Readiness Endpoint
status: accepted
authors: ["arnau.diaz"]
tags: ["http", "operability", "readiness", "configuration", "sqlite"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0008: Readiness Endpoint

## Status

Accepted and implemented.

## Summary

Adds `GET /readyz` as a secret-safe readiness endpoint. `GET /healthz` remains
the process liveness check. `GET /readyz` should report whether the service is
wired with its required runtime dependencies and can reach SQLite, without
returning configuration values, provider details, token state, database rows, or
secret-derived material.

## Context

The current HTTP surface has `GET /healthz`, which intentionally reports only
process liveness:

```text
GET /healthz -> 200 ok
```

That is the right liveness behavior. It should stay cheap and should not depend
on GitHub, SQLite, token state, or configured secrets.

Deployment and local operators also need a readiness signal. A process can be
alive while not being able to serve login or session requests safely. Examples:

- the HTTP server exists but auth wiring was omitted in a test or bad startup
  path
- the SQLite connection cannot be reached after startup
- future dependency wiring adds a required component that should prevent
  traffic before requests reach login or refresh handlers

Readiness must not become a configuration dump. The central security rule still
applies: never print, persist, log, or commit secret values.

## Mental Model

Liveness answers: "should the process be restarted?"

Readiness answers: "should traffic be sent here now?"

Readiness is a coarse gate, not a diagnostic report. Detailed diagnostics belong
in logs, local commands, or future authenticated operator surfaces.

Key invariants:

- `GET /healthz` remains independent of auth, storage, and provider state
- `GET /readyz` is unauthenticated but reveals only coarse status
- readiness does not call GitHub or any external identity provider
- readiness does not expose environment variable values, secret presence
  details, database paths, SQL errors, token state, user data, or provider data
- readiness checks are fast and bounded by the request context

## Goals / Non-goals

### Goals

- Add a readiness endpoint for deployments and smoke checks.
- Preserve `GET /healthz` as the liveness endpoint.
- Check that the HTTP server has required auth wiring.
- Check local SQLite reachability through the existing storage boundary.
- Keep response bodies small, stable, and secret-safe.
- Test readiness with standard-library `httptest`.

### Non-goals

- GitHub network checks.
- OAuth app credential validation against GitHub.
- Migrations or cleanup work inside readiness requests.
- Detailed JSON diagnostics.
- Operator authentication or authorization.
- Metrics, tracing, dashboards, or alerting policy.
- Returning database paths, provider URLs, env var values, secret presence,
  table counts, row data, SQL errors, or token state.

## Decision

Add the endpoint:

```text
GET /readyz
```

Response contract:

```text
200 OK
ready
```

when ready, and:

```text
503 Service Unavailable
not ready
```

when not ready.

Both responses should use:

```text
Content-Type: text/plain; charset=utf-8
```

The response body should not include component names or error details. The
status code is the contract.

Initial readiness checks:

- auth service is wired into the HTTP server
- SQLite storage can answer a local readiness check, initially a bounded
  database ping through the `database/sql` connection

Do not call GitHub. Do not re-run migrations. Server startup already loads and
validates required runtime configuration and runs migrations before serving.
Readiness should verify current local dependency reachability, not repeat
startup.

Implementation shape:

- add a small readiness function to the HTTP server config, for example
  `Ready func(context.Context) error`
- command wiring passes a storage-backed readiness function
- `httpserver.New(Config{})` stays valid for tests; `GET /healthz` still works
  without auth or readiness wiring
- `GET /readyz` returns not ready when auth or readiness wiring is missing

## Operability and Observability

Local smoke check:

```bash
curl -i http://localhost:8080/readyz
```

Deployment systems can use `GET /healthz` for liveness and `GET /readyz` for
readiness. A failing readiness check should remove the instance from traffic
without necessarily restarting it.

Errors should be logged only at the caller that decides logging policy. The
first handler should not print per-request readiness errors by default because
unauthenticated probes can become noisy.

## Stability and Compatibility

This adds one unauthenticated HTTP endpoint. It does not change existing
browser login, callback, refresh, logout, health, token, cookie, storage, or
operator command behavior.

The endpoint body is intentionally plain text. If future operators need
structured diagnostics, add a new authenticated operator surface or a separate
design for safe JSON.

## Alternatives Considered

### Reuse `/healthz`

- benefits: no new endpoint
- drawbacks: mixes liveness and readiness; can cause restarts for dependency
  problems that should only remove traffic
- decision: reject

### JSON Readiness Details

- benefits: easier for humans to inspect component state
- drawbacks: creates a disclosure and compatibility surface before an operator
  auth model exists
- decision: reject for the first readiness endpoint

### GitHub Provider Probe

- benefits: detects upstream OAuth outage before login
- drawbacks: adds external network dependency, latency, rate-limit, and
  credential-disclosure risk to readiness
- decision: reject

### Startup-Only Readiness

- benefits: simplest request path
- drawbacks: cannot detect SQLite reachability changes after startup
- decision: reject; check local storage reachability on each readiness request

## Implementation Notes

- **Phase 1: Storage readiness** - add a small SQLite readiness method that
  pings the existing connection with the request context.
- **Phase 2: HTTP endpoint** - add `GET /readyz`, route it through the HTTP
  server config, and wire it from `cmd/go-auth`.
- **Phase 3: Tests and docs** - add `httptest` coverage for ready and not-ready
  behavior, update README/development/spec/architecture references, and keep
  the normal Go gate passing.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- Deployments can distinguish process liveness from request readiness.
- Readiness stays local and cheap.
- The endpoint does not disclose secrets or operational internals.
- Future dependency wiring has a clear place to add coarse readiness checks.

### Negative

- Adds one unauthenticated HTTP endpoint.
- Plain text status is less diagnostic than JSON.
- SQLite readiness can fail transiently under local database pressure.

## Open Questions

- Should the storage readiness check remain a simple ping, or should a later
  authenticated operator surface expose migration diagnostics separately from
  `go-auth schema-version`?
- Should future deployment docs recommend separate liveness and readiness probe
  intervals?

## Design Drift

This design no longer fits if:

- `go-auth` replaces status-only readiness with authenticated operator HTTP
  diagnostics without a new operator-auth design
- readiness needs to expose detailed component state to users
- the service moves away from SQLite without an equivalent local dependency
  check
- deployments require provider-network readiness checks

## Future Work

- Authenticated operator diagnostics.
- Migration-status command or endpoint.
- Deployment-specific probe examples.
- Metrics for readiness failures after a metrics design exists.

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/03-product-direction.md`
- `docs/architecture.md`
- `docs/development.md`
- `docs/security.md`
- `docs/testing.md`
