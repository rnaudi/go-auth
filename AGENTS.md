# AGENTS.md

This repository contains `go-auth`, a Go HTTP service installed as the
`go-auth` command.

`go-auth` is an authentication foundation for signing users in through upstream
OAuth providers. The current first slice is a GitHub OAuth 2.0 Authorization
Code + PKCE login flow that creates local user identity and first-party token
sessions. The first slice is intentionally narrow: no password storage, OAuth
authorization-server behavior, OpenID Connect provider behavior, or secret
management.

## Purpose

This repo exists to hold:

- the Go service implementation
- a start-of-session contract for agents
- reusable process docs
- workflow adapters for concrete tools
- project specs and technical design records

## Entry Point

Start here at the beginning of every new session.

Then read:

1. `docs/README.md`
2. `docs/process/README.md`
3. the single task-specific process doc you need
4. `workflows/README.md` when you need concrete tool commands

Task-specific docs:

- planning or design work: `docs/process/planning.md`
- implementation work: `docs/process/implementation.md`
- review work: `docs/process/code-review.md`
- commit work: `docs/process/committing.md`
- issue tracking: `docs/process/issue-tracking.md`
- operability work: `docs/process/operability.md`
- stewardship or triage work: `docs/process/stewardship.md`
- tool or workflow setup: `workflows/README.md`
- bootstrap setup: `workflows/bootstrap.md`
- CI or automation setup: `workflows/ci.md`
- commit message style: `docs/process/committing.md`
- security, secrets, tokens, or protected data: `docs/security.md`

Project-specific context:

- development commands: `docs/development.md`
- Go style: `docs/go.md`
- testing style: `docs/testing.md`
- documentation style: `docs/documentation.md`
- architecture: `docs/architecture.md`
- bootstrap contract: `workflows/bootstrap.md`
- CI and quality gates: `workflows/ci.md`
- security and secret handling: `docs/security.md`
- current first-slice behavior: `docs/spec/02-github-oauth-pkce-mvp.md`
- standard-library quality bar:
  `docs/notes/2026-04-27-stdlib-quality-bar.md`

Do not read the whole repo by default.

## Working Rules

1. Keep process docs in `docs/process/`.
2. Keep ADR-style technical decision records in `docs/designs/`.
3. Keep stable behavioral documentation in `docs/spec/`.
4. Put high-level project operating context in `docs/development.md`.
5. Put system shape in `docs/architecture.md`.
6. Put concrete tool commands in `workflows/`.
7. Do not print, persist, log, or commit signing keys, admin tokens, bearer
   tokens, password material, or protected user data.
8. Put lightweight project status surfaces in `devhub/` when they become useful.
9. Create commits noninteractively with `jj commit -m "<message>"`.

## Document Taxonomy

- `docs/spec/` is for stable behavior, scope, and external contracts
- `docs/designs/` is for ADR-style technical decisions, tradeoffs, and
  implementation plans
- `docs/architecture.md` is the project-wide structural overview
- `docs/development.md` is the concrete project's build, test, run, and
  environment guide
- `docs/go.md` is the Go coding style guide
- `docs/testing.md` is the testing style guide
- `docs/documentation.md` is the prose and code-comment style guide
- `docs/process/` is for workflow rules used while shaping and changing the
  project
- `docs/notes/` is for low-friction notes that are not yet curated docs
- `workflows/` is for concrete adapters such as version control and issue
  tracking
- `.github/workflows/` is for GitHub Actions automation that enforces required
  repository checks
- `devhub/` is for project status pages generated or maintained from repo data
- `docs/security.md` is for secrets, tokens, protected data, and access-boundary
  rules

## Canonical Lifecycle

Use this lifecycle everywhere in the repo:

```text
understand -> plan/design -> approve -> implement -> review -> commit
```

Definitions:

- `understand`: gather enough context to avoid blind work
- `plan/design`: decide whether the work needs a brief plan, a spec, a design
  doc, or both
- `approve`: get approval before formal tracking and implementation
- `implement`: execute one coherent bounded slice
- `review`: run mechanical checks and self-review against the repo guides
- `commit`: create a clean commit and update tracking

Do not skip straight to implementation when the problem or scope is still
unclear.

## Agent Handoff Gate

Before telling a human that work is ready for approval, review, or commit, an
agent must run the applicable quality gates:

- mechanical gate for documentation-only work: review changed docs and check
  that specs do not claim implementation status prematurely
- mechanical gate for future Go changes: define the real local commands in
  `docs/development.md` before implementation lands
- Go style gate for Go changes: `docs/go.md`
- testing gate for test changes or missing tests: `docs/testing.md`
- documentation gate for prose, comments, specs, or ADRs:
  `docs/documentation.md`
- code/PR review gate for implementation changes:
  `docs/process/code-review.md`
- spec/ADR review gate for planning artifacts:
  `docs/process/planning.md#reviewing-specs-and-adrs`
- security gate for signing keys, tokens, credentials, auth behavior, or
  protected data: `docs/security.md`

If a gate is not applicable, say so briefly in the handoff. If a gate cannot be
run, report that explicitly with the reason.

## Default Workflow Adapter

Project workflow defaults live in `workflows/jj-bd.md`:

- version control: `jj`
- work tracking: `bd` when tracking is needed
- active tracker: Beads (`bd`) with repo state in `.beads/`

Use `bd` for approved follow-up work and handoff-worthy tasks. If the project
chooses different tools, use the closest project-specific equivalent and update
`workflows/`.

## Portability

This repo is intended to be agent-interface neutral: Codex, Claude, OpenCode,
or another agent should be able to follow the same documentation structure.

Keep `docs/process/` tool-neutral. Put concrete commands, local defaults, and
tool substitutions in `workflows/`.
