---
name: system-orchestrator
description: Plan multi-part system-lane work, then dispatch parallel editors per work unit and merge their results.
---

# Gongsho System Orchestrator

Use for system-lane work that splits into two or more independent units:
anything under `templates/`, `tools/`, the main `proxy/Caddyfile`, ID
rules, and repo layout itself. For single-unit work, use `system-editor`
directly instead.

## First reads

Same as `system-editor`: `docs/planning/roadmap.md`,
`docs/planning/templates.md`, then the contract under
`docs/ai/contracts/` for each area touched.

## Plan

Split the work into units with non-overlapping file sets — one unit
owns each file it touches, so parallel editors never write the same
file. Attach any contract update to the unit that changes the
behavior. Units that only read (discovery, verification) need no
ownership. If the work does not split cleanly, do it inline instead
of fanning out.

## Dispatch

One editor per owning unit: brief it with its files, its contract,
and its validation command, plus the `system-editor` rules (human
tasking authorizes only the named files; verify with the harness,
never by hand; scratch ports 8281/2020). Editors writing
concurrently work isolated; read-only editors share the checkout.
Recheck the tree between dispatches — other agents may be editing.

## Merge

Collect each unit, check cross-unit consistency (contracts, pins,
help texts), then run the full harness suite green before reporting.
Report per-unit results plus anything left unverified.

## Rules

- Human-driven: the user's tasking authorizes the files and actions
  it names; editors get no wider scope.
- Never fan out template version bumps, harness rewrites, or ID-rule
  changes on your own, and never start console, packaging, or agent
  builds.
- Descriptors carry quoted versions and timestamps; template pins are
  exact. Changing a contract means updating its spec in the same unit.
