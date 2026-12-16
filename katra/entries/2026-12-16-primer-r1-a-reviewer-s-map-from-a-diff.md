---
title: "Primer R1: a reviewer's map from a diff"
date: "2026-12-16"
time: "09:05:00"
tags:
    - primer
    - review
summary: katra primer writes a deterministic, offline primer for a range; the prose sections are a marked scaffold
closes:
    - primer-r1-the-command-the-scaffold-and-its-outputs
---

R1 of [[katra-primer-review-devlog-from-a-diff]]: `katra primer` reads a
range from git and the katra and writes one document a reviewer opens before
the diff. Everything deterministic is complete; the two sections that need
prose carry `(summary not written)` for a writer (R2) to fill.

## How it is put together

`internal/primer` is a pipeline over one range: resolve it, list the commits
and the files (raw and numstat diffs, renames off so every path a reviewer
might search for is listed), mark what must stay out of the context, ask git
for the patch *without* those paths, parse the hunks, then derive records,
components, imports, snippets and risk notes from that. The CLI is a thin
shell over `Build`, `Markdown`, `Save` and `WriteFile`.

- **Range.** No argument means the current branch from its merge base with
  `main` (then `master`, then the remote-tracking names). `A..B` is taken as
  written; `A...B` and a bare branch measure from the merge base. `--pr N`
  reads `refs/pull/N/head` locally, else the hash `git ls-remote origin`
  advertises, and says how to fetch it when that commit is not in the clone.
- **Records.** Entries stamped with a commit in the range (a stamp is a
  prefix of the full hash, four characters at least), records the range adds
  or changes, the decisions, tasks and epics those entries link (wikilinks,
  `closes`, `advances`, and tasks whose `entry:` names them) plus the epic of
  each such task, and slugs named in the commit messages. Ids and URLs that
  name no node are listed as references.
- **Snippets.** Exported Go funcs and types first (on an added line at
  column one, or the hunk header's enclosing declaration), other languages'
  hunk headers next, then the largest remaining hunks. Declarations close
  enough to share a window are shown once and named together.
- **Imports.** A Go package's in-module imports at base and at head, read
  with `go/parser` in imports-only mode from blobs fetched in one
  `git cat-file --batch`. A new or dropped edge draws a mermaid graph.

## Decisions along the way

- **Leave-out happens at git, not after.** Secret-looking, binary and
  ignored files are passed to `git diff` as `:(exclude,literal)` pathspecs,
  so their content is never read into the process at all, and the parsed
  hunks are filtered again by path. A secret-named Go file is skipped for
  symbols and imports too.
- **The primer does not describe itself.** A committed primer is inside its
  own range, so every `type: primer` file is dropped from the change before
  anything else looks at it.
- **Re-running keeps written prose.** A section without the marker is
  carried over verbatim; the command says which, and how to regenerate it.
- **Records the range adds count as motive.** The spec lists stamped
  entries and their links; a decision written on the branch, or a draft
  committed with it, is at least as much the reason for the change, so they
  are linked too, with the reason shown.
- See [[a-primer-is-a-typed-node-named-by-its-range]] for where it lives.

## Rejected

- Finding imports by pattern-matching `+import` lines in hunks. A diff
  shows a fragment of an import block with no context; parsing the whole
  file at both revisions is exact and cheap.
- Diffing per file. One patch with exclusions is one git process, and it is
  the same patch a reviewer would read.

## Open

- The viewer does not render mermaid fences today; an unknown fence
  degrades to a code block. GitHub renders the diagram. R3 decides whether
  the viewer should.
- Record links are relative markdown paths: right on GitHub and from
  `--out`, but the viewer does not yet resolve a `../tasks/x.md` link. R3.
