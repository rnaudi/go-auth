# DevHub

DevHub is the project's lightweight internal surface.

## Current State

`go-auth` has its first neutral Go slice.

There is currently:

- a Go module
- a `go-auth` command
- `GET /healthz`
- SQLite schema migrations
- vendored Go dependencies
- standard-library tests
- local `go test`, `go vet`, and `go build` gates

Current useful work is:

- resolve the implementation blockers in
  `docs/designs/0001-github-oauth-pkce-mvp-plan.md`
- keep refining product scope in `docs/spec/`
- implement auth only after the blocking decisions are approved

## Releasability

The service is not product-releasable. It only exposes `GET /healthz`.

## Active Product Docs

- `docs/spec/01-introduction.md`
- `docs/spec/02-github-oauth-pkce-mvp.md`
- `docs/spec/03-product-direction.md`
- `docs/spec/04-session-and-token-delivery.md`
- `docs/spec/05-database-and-persistence-model.md`
- `docs/spec/06-refresh-token-rotation-and-replay.md`
- `docs/spec/07-access-token-format.md`

## Known Non-goals for the Current Phase

- no auth code before the blocking decisions in design 0001 are approved
- no password storage
- no OAuth provider behavior
- no OpenID Connect provider behavior
- no auth storage methods wired into request handling
- no production deployment contract
- no secret-manager integration

## Triage Notes

Use this page for high-signal status only. Put behavior in `docs/spec/`, design
decisions in `docs/designs/`, and workflow commands in `workflows/`.
