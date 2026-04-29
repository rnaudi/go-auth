# Security and Protected Data

This project is security-sensitive because its purpose is to handle OAuth login
flows and issue bearer credentials.

## Defaults

- Do not commit secrets, tokens, credentials, private keys, password hashes, or
  protected data.
- `go-auth` may read secret values transiently from the process environment for
  startup validation, GitHub OAuth exchange, token signing, and token-session
  behavior.
- `go-auth` must never print, persist, log, or commit secret values.
- HTTP responses may include safe identities and metadata only after the OAuth
  flow or token session has been validated.
- Invalid token, OAuth, or refresh requests must not echo supplied secret
  values.

## Runtime Secrets

The current first slice uses runtime secrets such as:

- GitHub OAuth client secret
- encryption key material for protected OAuth flow state
- service token material for first-party HTTP access-token validation
- future token signing or token-session secret material, if signed tokens are
  chosen later

Environment-variable names are documented in `docs/development.md`. Docs and
tests must never include real values.

## Safe Work Without Secrets

Normal tests use synthetic values and local fake providers. The service command
requires runtime configuration for manual OAuth login, but real values must stay
outside the repository and command output.

Do not paste real values into docs, tests, shell scripts, issue trackers, or
commit messages.

## Issued Tokens

Issued tokens are bearer credentials. Treat them as sensitive.

Rules:

- do not log request or response bodies for token endpoints
- do not log service-token values used to call first-party validation endpoints
- do not commit issued tokens as fixtures
- use short TTLs by default
- validate token-session state before trusting credentials
- reject invalid or expired tokens without echoing token values
- store refresh token values hashed, never plaintext

## Passwords and User Data

The current first slice stores local users, GitHub account links, OAuth flow
state, and token-session state. It does not store passwords, password hashes, or
general profile data beyond what the approved GitHub OAuth spec requires.

Before adding any password or user-data feature, write or update:

- a spec in `docs/spec/`
- an ADR in `docs/designs/`
- tests for redaction and failure modes
- operational guidance for storage, migration, rotation, and incident response

## Protected Data

Tests and fixtures in this repository must use synthetic values only. Do not use
real bearer tokens, signing keys, private URLs, production logs, password
material, or customer data as test fixtures.

If tests need representative upstream provider behavior, use local HTTP
fixtures or scrubbed synthetic endpoints. Tests must not reach the real GitHub
network.

If specs, fixtures, recordings, or datasets contain sensitive information,
document:

- data classification
- storage location
- access rules
- redaction or anonymization process
- retention and deletion expectations
- whether agents may read, transform, or generate the data

Until the project chooses a protected-data workflow, keep protected data out of
the repository.

## Agent Rules

Agents working in this repository must:

- validate secret presence by name only
- avoid printing environment values
- avoid adding real credentials to docs, tests, fixtures, logs, or commits
- avoid running commands that would expose shell history or process listings
  containing real tokens
- ask before running commands that mutate external identity systems, registries,
  or production-like infrastructure

## References

- `docs/spec/02-github-oauth-pkce-mvp.md`
- `forge.bootstrap.toml`
