# Project Architecture

`go-auth` is an early Go authentication product.

Current state: the first neutral Go slice exists. It has a command layer,
runtime address configuration, HTTP server wiring, `GET /healthz`, and SQLite
schema migrations. The OAuth, token, cookie, and GitHub provider behavior
remains specified but not implemented.

## System Context

Primary intended users are:

- browser users signing in with GitHub
- first-party services that trust credentials issued by `go-auth`
- developers and agents validating auth behavior in a checkout
- maintainers deciding which auth features should become durable product
  contracts
- security reviewers who need explicit reasoning for auth decisions

External systems are not chosen yet. Candidate future boundaries include:

- the local operating system and process environment
- HTTP clients
- GitHub OAuth endpoints
- downstream services that validate `go-auth` credentials
- a future secret manager
- a future persistence layer
- future identity-provider integrations

## High-Level Architecture

The implementation should stay small and explicit. Current and candidate
boundaries:

- command layer: process startup and dependency wiring
- config layer: runtime environment loading and validation
- OAuth layer: GitHub login start, callback validation, state, and PKCE
- auth layer: local token-session and credential behavior
- HTTP layer: routing, request parsing, status codes, and JSON responses
- storage layer: users, GitHub account links, OAuth flows, and token sessions
- provider adapter: GitHub only in the MVP

The command, config, basic HTTP, and SQLite storage substrate exist today.

## HTTP Surface

Implemented:

- `GET /healthz`

Specified but not implemented:

- `GET /oauth/github/start`
- `GET /oauth/github/callback`
- `POST /oauth/token/refresh`
- `POST /oauth/token/revoke`

## Request / Data Flow

Implemented health check flow:

1. client calls `GET /healthz`
2. the HTTP handler returns `200 OK`
3. the response body is `ok`
4. the handler does not inspect or disclose provider, database, token, or secret
   state

Draft specs define future auth request flows, including:

1. input shape and authentication requirements
2. validation rules
3. domain behavior
4. persistence or external calls, if any
5. response shape and safe error handling

## Major Components

### Command Layer

Implemented responsibility: process startup and dependency wiring.

### Config Layer

Implemented responsibility: load `GO_AUTH_ADDR` with a safe default and reject
an explicitly empty value without printing raw input.

### Auth Layer

Proposed responsibility: token or credential behavior. The token format, if
any, must be specified before implementation.

### HTTP Layer

Implemented responsibility: endpoint routing for `GET /healthz`.

Future responsibility: OAuth endpoint routing, JSON parsing, authorization
checks, status codes, and safe error responses.

## Data Model

SQLite is the accepted persistence engine. The initial schema creates:

- local users
- GitHub OAuth accounts
- OAuth flow state
- token sessions
- access and refresh token metadata

Any password, multi-provider, OIDC provider, revocation, or audit model beyond
the MVP needs a spec and likely an ADR before implementation.

## Operational Concerns

Security constraints are central:

- provider secrets, OAuth codes, PKCE verifiers, state values, bearer tokens,
  password material, and protected user data must never be printed, persisted,
  logged, or committed
- runtime secrets should be supplied through approved environment or secret
  manager mechanisms
- health checks must not disclose secret state
- failure behavior must be safe and testable

Operational behavior is not specified yet.

## Build and Runtime Boundaries

The deployable unit is the `go-auth` command:

```bash
go build -o /tmp/go-auth ./cmd/go-auth
```

The build uses `github.com/mattn/go-sqlite3`, so cgo and a C compiler are
required.

## References

- `docs/spec/01-introduction.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/03-product-direction.md`
- `docs/designs/0002-sqlite-persistence.md`
- `docs/security.md`
- `docs/development.md`
