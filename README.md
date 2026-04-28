# go-auth

`go-auth` is an early Go authentication product.

The implemented surface is intentionally small:

- `GET /healthz`
- `GET /oauth/github/start`
- `GET /oauth/github/callback`
- `POST /oauth/token/refresh`
- `POST /oauth/token/revoke`
- a thin `go-auth` command
- standard-library HTTP integration tests with a fake GitHub provider
- SQLite schema migrations through `database/sql` and `go-sqlite3`

The draft first auth milestone focuses on:

- GitHub OAuth 2.0 Authorization Code flow with PKCE
- local user and GitHub account records
- local access and refresh token issuance
- hashed refresh-token storage and rotation
- opaque access-token validation through the auth service boundary
- keeping the service standard-library shaped and dependency-light

`go-auth` does not manage passwords, implement OAuth provider behavior,
implement OpenID Connect provider behavior, fetch secrets, or write local shell
profiles in its initial scope.

## Operating Biases

- Keep product intent, specs, and design decisions in the repo.
- Prefer small executable slices over broad framework scaffolding.
- Treat provider secrets, OAuth codes, PKCE verifiers, access tokens, refresh
  tokens, and token payloads as sensitive operational data.
- Keep auth behavior explicit and tested before adding provider abstraction or
  password auth.
- Use boring Go and the standard library unless a dependency clearly earns its
  maintenance cost.

## HTTP Surface

Implemented endpoints:

```text
GET  /healthz
GET  /oauth/github/start
GET  /oauth/github/callback
POST /oauth/token/refresh
POST /oauth/token/revoke
```

## Development

Start with:

- `AGENTS.md` for the project lifecycle and agent entry point
- `docs/development.md` for Go commands
- `docs/architecture.md` for the system shape
- `docs/spec/02-github-oauth-pkce-mvp.md` for draft first-milestone behavior
- `docs/notes/2026-04-27-stdlib-quality-bar.md` for the code and test quality
  bar

The default workflow remains:

- version control: `jj`
- tracking: Beads (`bd`)

Current local checks:

```bash
go test -mod=vendor -tags libsqlite3 ./...
go vet -mod=vendor -tags libsqlite3 ./...
go build -mod=vendor -tags libsqlite3 -o /tmp/go-auth ./cmd/go-auth
```
