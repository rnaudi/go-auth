---
id: 0010
title: Local Insecure Cookie Mode
status: accepted
authors: ["arnau.diaz"]
tags: ["auth", "config", "cookies", "local-development"]
created: 2026-04-29
accepted: 2026-04-29
implemented: 2026-04-29
superseded-by:
---

# Design 0010: Local Insecure Cookie Mode

## Status

Accepted and implemented.

## Summary

Restricts `GO_AUTH_COOKIE_SECURE=false` to plain HTTP local development origins.
The service accepts insecure cookie mode only when `GO_AUTH_PUBLIC_ORIGIN` uses
`http` and the host is `localhost` or a loopback IP address.

## Context

`docs/spec/04-session-and-token-delivery.md` allows omitting the cookie
`Secure` attribute for plain `http://localhost` development because browsers do
not reliably store `Secure` cookies over plain HTTP. The same spec says this
mode must be explicitly local-only and must not be the production default.

The implementation already defaulted `GO_AUTH_COOKIE_SECURE` to `true`, but it
accepted `false` with any public origin. That made a dangerous production
configuration representable.

## Mental Model

`GO_AUTH_COOKIE_SECURE=false` is an escape hatch for local manual testing, not a
deployment mode. Startup should fail before serving traffic when the configured
public origin is not a local plain-HTTP origin.

Key invariants:

- production and TLS local development keep `Secure` cookies
- insecure cookie mode requires an explicit `GO_AUTH_COOKIE_SECURE=false`
- insecure cookie mode requires `GO_AUTH_PUBLIC_ORIGIN` to be `http`
- insecure cookie mode is limited to `localhost` and loopback IP hosts
- config errors name safe environment variables but do not echo configured
  values

## Goals / Non-goals

### Goals

- Make the local-only cookie rule executable at startup.
- Keep the default production behavior unchanged.
- Preserve plain `http://localhost` and loopback development.
- Keep validation in the config layer before auth wiring and HTTP serving, and
  repeat the invariant in the auth constructor for direct package wiring.
- Cover accepted and rejected origins with standard-library tests.

### Non-goals

- Add a deployment-topology model.
- Add broad allowed-host configuration.
- Support insecure cookies on private network hosts.
- Change cookie names, paths, SameSite values, or token formats.
- Add reverse-proxy header interpretation.

## Decision

When `GO_AUTH_COOKIE_SECURE` is unset or true, config loading continues as
before.

When `GO_AUTH_COOKIE_SECURE=false`, config loading accepts only public origins
with:

```text
scheme: http
host:   localhost, 127.0.0.0/8, ::1, or another loopback IP
```

Any other origin fails startup with a safe config error. The error identifies
`GO_AUTH_COOKIE_SECURE` and `GO_AUTH_PUBLIC_ORIGIN` by name, but it does not
print the configured origin value.

## Operability and Observability

Local manual run remains:

```bash
GO_AUTH_PUBLIC_ORIGIN=http://localhost:8080 \
GO_AUTH_COOKIE_SECURE=false \
go run -mod=vendor -tags libsqlite3 ./cmd/go-auth
```

Production should omit `GO_AUTH_COOKIE_SECURE` or set it to `true`.

## Stability and Compatibility

This change only tightens invalid startup configuration. It does not change the
HTTP route surface or cookie contract for valid configurations.

Existing local development that uses `http://localhost`, `http://127.0.0.1`, or
`http://[::1]` keeps working. Any deployment using insecure cookies on a public,
private-network, or TLS origin must change configuration before startup will
succeed.

## Alternatives Considered

### Document only

- benefits: no compatibility change
- drawbacks: leaves production-unsafe configuration possible
- decision: reject

### Allow private network hosts

- benefits: convenient for LAN device testing
- drawbacks: too easy to deploy without `Secure` cookies outside localhost
- decision: reject for the MVP

### Infer CookieSecure from scheme

- benefits: fewer environment variables
- drawbacks: hides a security decision and could accidentally disable `Secure`
  when origin config changes
- decision: reject; keep explicit opt-out

## Implementation Notes

- Add config-layer validation after origin normalization and boolean parsing.
- Add auth-constructor validation for callers that wire `auth.Config`
  directly.
- Treat `localhost` case-insensitively.
- Use standard-library IP parsing to recognize loopback IP addresses.
- Add config tests for accepted localhost/loopback origins and rejected
  production, TLS-local, private-network, and public-HTTP origins.
- Add auth-constructor tests for the same invariant and HTTP integration tests
  showing Secure cookies by default and omitted Secure cookies only in local
  HTTP mode.

Quality gate:

```bash
go fmt ./...
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```

## Consequences

### Positive

- The implementation matches the session-delivery spec.
- Insecure browser credential cookies cannot be enabled for non-local origins.
- Misconfiguration fails before requests can be served.

### Negative

- Some ad hoc LAN testing now requires TLS, a loopback tunnel, or a future
  deployment-specific spec.

## Design Drift

Revisit this design if:

- deployment docs introduce a supported reverse-proxy topology
- local device testing becomes a first-class workflow
- multi-origin browser deployments are specified
