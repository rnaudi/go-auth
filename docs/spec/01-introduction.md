+++
title = "Introduction"
weight = 1
+++

# Introduction

`go-auth` should provide a small Go authentication service that starts with a
GitHub OAuth 2.0 Authorization Code + PKCE login flow. It should turn a
successful GitHub login into local user identity and first-party credentials
without becoming a full OAuth or OpenID Connect provider in the MVP.

## Purpose

Authentication systems tend to grow hidden coupling quickly: key material,
token formats, user storage, provider configuration, sessions, audit events, and
credential delivery. `go-auth` starts with a narrow GitHub OAuth client flow so
the project can prove redirect security, PKCE handling, local user identity,
database-backed sessions, and token rotation before expanding.

## Scope

This specification covers the first milestone behavior:

- starting a GitHub OAuth login
- validating OAuth callback state and PKCE
- fetching GitHub user identity
- upserting local user and GitHub account records
- issuing local access and refresh tokens
- storing refresh tokens hashed
- rotating refresh tokens

## Out of Scope

- managing, fetching, generating, storing, or rotating secret values
- user registration, login, password storage, or account recovery
- OAuth provider behavior
- OpenID Connect provider behavior
- password auth
- multiple external identity-provider integrations
- production deployment topology

## Definitions

- OAuth flow: in-progress GitHub login attempt containing state, PKCE verifier
  material, redirect target, expiry, and consumed status.
- User: local identity record owned by `go-auth`.
- OAuth account: link between a local user and a GitHub account.
- Access token: short-lived bearer credential issued by `go-auth`.
- Refresh token: longer-lived bearer credential used to rotate and mint new
  access tokens.
- Token ID: stable server-side identifier for a local token session; not an
  OpenID Connect ID token.

## Conformance

A conforming first-milestone implementation provides the documented GitHub OAuth
flow, preserves secret-handling constraints, persists the required local state,
and includes tests for PKCE, state validation, token rotation, and safe failure
behavior.

## Document Status

Early draft. The proposed first-milestone behavior is defined in
`docs/spec/02-github-oauth-pkce-mvp.md`. Product direction and candidate future
command families are defined in `docs/spec/03-product-direction.md`.

## Relationship to ADRs

This specification describes expected behavior and product intent.

Technical implementation decisions should be captured separately as ADRs in
`docs/designs/`.
