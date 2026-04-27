# Committing Changes

This document describes how to create commits in this workflow.

## Prerequisites

Before committing:

1. relevant verification passed
2. review is complete
3. no blocking issues remain

## Version Control

Use the version-control tool chosen by the project.

The default adapter for this project is `../../workflows/jj-bd.md`, but the
commit process should remain the same with Git, Jujutsu, or another VCS:
inspect the diff, verify it is coherent, write a clear message, and leave the
main branch releasable.

## Commit Message Guidelines

The commit style rule for this project is Google's Go commit message style,
adapted to `go-auth` areas.

Primary reference:

- [Go Commit Messages](https://go.dev/wiki/CommitMessage)

Format:

```text
<area>: <summary>

<optional body>
```

Treat the Go rule as normative unless this document says otherwise. The only
intentional adaptation is that `go-auth` uses repo areas instead of Go package
names when no Go package, command, or endpoint is the best prefix.

Summary line:

- prefix the primary affected area before the colon, matching Go's package
  prefix convention
- write the text after the colon as a lowercase phrase
- make the phrase complete: "this change modifies go-auth to ..."
- keep it short, preferably under 72 characters
- concise
- no period at the end

Body:

- explain what changed and why
- wrap prose around 72 columns
- avoid file lists
- avoid restating the diff

Footer:

- reference tracking items when useful
- use `Fixes <id>` for completed tracked work
- use `Updates <id>` or `For <id>` for partial progress
- do not use alternate GitHub verbs such as `Closes` or `Resolves`

Examples:

```text
docs: add token introspection spec
```

```text
internal/token: refine validation boundary

Keep expiry checks in the auth package so HTTP handlers can classify token
state without parsing claims directly.

Related to <tracking-id>
```

```text
internal/storage/sqlite: add schema migrations
```

Useful areas include `cmd/go-auth`, `internal/config`, `internal/httpserver`,
`internal/storage/sqlite`, `docs`, `process`, `ci`, and `deps`. Prefer the
smallest accurate area over broad labels. Use `all` only when the commit is
intentionally broad and cannot be described by one package or document area.

## Workflow

### 1. Inspect Current Work

Use the selected VCS to inspect the diff before committing.

For the default adapter:

```bash
jj status
jj diff
```

Check for:

- unrelated changes
- generated or formatted drift
- accidental secrets or real token values
- stale docs or examples
- missing tests or verification notes

### 2. Close Related Tracking

If the commit completes tracked work, close or update the tracking item using
the selected workflow adapter.

For the default adapter:

```bash
bd close <bd-id> --reason "Completed" --json
```

Commit `.beads/issues.jsonl` with the related code or docs changes when `bd`
tracking changed.

### 3. Create the Commit

Use the selected VCS workflow to create a focused commit. Commands should be
noninteractive so they work reliably in agent sessions and scripts.

With Jujutsu, describe the current in-progress change when useful:

```bash
jj describe -m "docs: document commit message style"
```

For the default adapter:

```bash
jj commit -m "docs: document commit message style"
```

Use a body when the summary alone cannot preserve the intent. Pass additional
`-m` arguments rather than opening an editor:

```bash
jj commit -m "internal/storage/sqlite: add schema migrations" \
  -m "Create the initial SQLite schema through project-owned migrations."
```

### 4. Verify the Result

Inspect the resulting commit and working-copy status with the selected VCS.

For the default adapter:

```bash
jj log -r @-
jj status
```

## Commit Quality

Each commit should be:

- complete
- focused
- reviewable
- mechanically verified
- safe to keep on main

Do not commit:

- debug leftovers
- real secrets, bearer tokens, signing keys, password material, or protected
  data
- partial work without an intentional reason
- unrelated edits bundled together
- TODOs without Beads issue IDs
- editor-driven commit commands in normal agent workflow

## Handoff

When handing off uncommitted work, say:

- what changed
- what verification ran
- what was not run and why
- any residual risk or follow-up
