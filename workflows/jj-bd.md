# Jujutsu + bd Workflow

This is the default workflow adapter for `go-auth`. It is optional: replace it
when the project chooses different tools.

## Tools

- version control: Jujutsu (`jj`)
- issue tracking: `bd` / beads

## Inspect Work

```bash
jj status
jj diff
bd ready --json
```

## Create Tracking

Use Beads for one approved feature, production-ready change, or meaningful
design or operational change. Do not create a Beads item for every commit. A
single Beads item can produce several commits or a stacked PR.

Approved work:

```bash
bd create "<title>" -t feature -p 2 --json
```

Large approved work:

```bash
bd create "<title>" -t epic -p 2 --json
bd create "Phase 1: <desc>" -t task --parent <epic-id> --json
bd create "Phase 2: <desc>" -t task --parent <epic-id> --json
```

## Work an Item

```bash
bd show <bd-id> --json
bd update <bd-id> --status in_progress --json
```

Create a subtask when the approved work needs splitting:

```bash
bd create "Subtask: <description>" --parent <bd-id> -t task --json
```

## Close and Commit

When the commit completes the Beads item, close it before committing so the
tracker change and code or docs change are captured together.

```bash
bd close <bd-id> --reason "Completed" --json
jj commit -m "<area>: <summary>" \
  -m "<body explaining what changed and why>" \
  -m "Fixes <bd-id>"
jj log -r @-
jj status
```

Commit `.beads/issues.jsonl` with related code or docs changes when `bd`
tracking changed.

Use `Updates <bd-id>` for partial progress and `For <bd-id>` for related
context that does not directly move or complete the issue. Do not use a
`bd-id:` trailer unless project tooling later requires it. If no tracked item
applies, commit without a Beads footer.
