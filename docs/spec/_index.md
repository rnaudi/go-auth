+++
title = "go-auth Specification"
sort_by = "weight"
+++

# go-auth Specification

This is the main specification for `go-auth`.

`go-auth` is a Go authentication product for signing users in through upstream
OAuth providers. The current first slice is a GitHub OAuth 2.0 Authorization
Code + PKCE flow that creates a local user and issues first-party access and
refresh tokens.

Documents in this area follow a functional-spec / RFD-style:

- define what should be built and why
- allow open questions while the direction is forming
- become more stable as the project solidifies

## Sections

- `01-introduction.md`: product purpose, scope, and definitions
- `02-github-oauth-pkce-mvp.md`: current first-slice GitHub OAuth behavior
- `03-product-direction.md`: product direction and candidate future slices
- `04-session-and-token-delivery.md`: browser cookie delivery and CSRF behavior
- `05-database-and-persistence-model.md`: conceptual persistence model
- `06-refresh-token-rotation-and-replay.md`: refresh lifecycle and replay policy
- `07-access-token-format.md`: opaque access-token format and validation
