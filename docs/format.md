---
title: On-disk format
layout: default
nav_order: 6
description: >-
  The contract for what katra writes — the directory layout, every frontmatter
  key on every node type, the wikilink graph, and the compatibility rules a
  consumer can rely on.
---

# On-disk format

**The files katra writes are its public API.** They are markdown in your
repository, readable and editable without the tool, and they outlive it. This
page is the contract.

## Symlinks

A node file, a type directory or `config.yml` may be a symlink only while it
resolves inside the katra directory and outside `.state/`. Otherwise it is
skipped, with a warning naming it. A skipped `config.yml` counts as empty. The
files in `.state/` and the katra's `.gitignore` must resolve inside it too.
The katra directory itself may be a symlink only to somewhere below the
directory that holds it. katra never writes into a `media/` that links outside.
A `spec:` or media reference that leads out of the repository is reported as
outside and not looked at. For `media/`, see
[Configuration](configuration#media-kept-elsewhere).

## Layout

```
katra/
  config.yml        title, accent, hook behaviour, memory settings
  entries/          one .md per post
  tasks/            one .md per task
  epics/            one .md per epic
  decisions/        one .md per decision record
  articles/         longer-form writing not tied to a commit
  media/            images, gifs, video, html embeds
  .state/           machine state — ledger, receipts, sessions (gitignored)
```

A directory is a katra if and only if it contains `config.yml`. The
conventional name is `katra/` at the repo root; `devlog/` is the pre-rename
name and is still discovered, so repositories created before the rename keep
working without migration.

Filenames are `YYYY-MM-DD-slug.md`. The date prefix orders the directory; the
slug is derived from the title. Neither carries identity — the file *is* the
node, and renaming it renames the node.

## Frontmatter

YAML, then the markdown body. Every node type shares one schema; which keys are
meaningful depends on `type`.

```yaml
---
title: Reworked the swing arc
date: "2026-08-03"
tags: [physics, gameplay]
hash: 5ddc0f5
summary: tuned the magnus model
---

The magnus model was fighting the animation, not the physics.
```

`hash` is the only key doing real work above: its presence is what makes this
entry logged rather than a draft. The full key set, by what it applies to:

### Common to every node

| Key | Type | Notes |
| --- | --- | --- |
| `title` | string | Required. |
| `date` | string | `YYYY-MM-DD`. Quoted, because YAML would otherwise parse it as a date. |
| `time` | string | `HH:MM:SS`. Orders nodes created on the same day. |
| `type` | string | `entry` (or absent), `task`, `epic`, `decision`, `article`, `primer`. |
| `tags` | list | |
| `summary` | string | One line, shown in the index. |

An absent `type` means `entry`. That is the back-compatibility hinge: every
entry written before the node model existed still parses.

### Entries

| Key | Type | Notes |
| --- | --- | --- |
| `hash` | string | The commit this entry describes. **Its presence is what makes the entry not a draft.** |
| `hashes` | list | For a chapter spanning several commits. Use instead of `hash`. |
| `stat` | mapping | `{f: files, a: added, d: deleted}` — the computed diffstat. |
| `cover` | string | Path to a banner image. |
| `featured` | boolean | Lands in the "Deep Dives" zone. |
| `pinned` | boolean | Held at the top of the index. |
| `closes` | list | Task slugs this entry completes. Consumed at stamp time. |
| `advances` | list | Task slugs this entry moves forward (`todo` → `doing`). |

```yaml
---
title: Reworked the swing arc
date: "2026-08-03"
time: "14:22:07"
tags: [physics, gameplay]
hash: 5ddc0f5
stat: {f: 12, a: 340, d: 50}
summary: tuned the magnus model
---
```

### Tasks, epics and decisions

| Key | Applies to | Values |
| --- | --- | --- |
| `status` | task | `todo`, `specced`, `doing`, `blocked`, `waiting_on_owner`, `done`, `cut`. `blocked` needs a non-empty `blocked_by`, and `waiting_on_owner` an `owner`. Both count as not started in an epic's rollup. |
| `status` | epic | `planned`, `active`, `done`, `cut` |
| `status` | decision | `proposed`, `accepted`, `superseded`, `deprecated` |
| `spec` | task | Reference to the committed spec artifact. Resolved as a node slug in the katra first, otherwise a path relative to the **repository root** (not the katra directory). Legal in any status; setting it never moves a status backwards. |
| `effort` | task | `XS`, `S`, `M`, `L`, `XL`. The CLI and MCP accept any case and write uppercase, and refuse anything else. |
| `horizon` | task | `now`, `next`, `later` |
| `epic` | task | Parent epic slug. |
| `owner` | task, epic | Who answers for it: a person, a role, an agent. Opaque; katra stores it and never resolves it. Not the author, which git records. |
| `blocked_by` | task, epic | What it waits on. Each item is a node slug, or free text for a blocker outside the katra (a decision someone else owes, say). |
| `entry` | task, decision | The entry slug that recorded or occasioned it. |
| `supersedes` | decision | Slugs this decision replaces. |
| `superseded-by` | decision | The mirror of the above. |

`specced` sits between `todo` and `doing`: a design exists, committed, and the
task points at it, but nothing has been built yet. It is optional — `todo →
doing` is still a legal transition, and `katra epic rollup` treats a
`specced`-only epic the same as `planned`, because a spec is thinking, not
work.

### Primers

A primer is a reviewer's map of a change, written by `katra primer`. It lives
in `entries/` with `type: primer`, so it is never a draft a stamp lands on.

| Key | Type | Notes |
| --- | --- | --- |
| `range` | string | The range as it was named (`main..my-branch`). Its identity: a re-run on the same range rewrites this node. |
| `base` | string | Full hash of the base commit it last described. |
| `head` | string | Full hash of the head commit it last described. |
| `records` | list | Slugs of the records it links. |

Its body has six `##` sections in a fixed order: *The change*, *What
motivated it*, *How it is built*, *Where to look*, *Risk and test notes* and
*What this primer is not*. A section whose prose is still to be written
carries the text `(summary not written)`; a re-run replaces such a section and
keeps any other.

## A draft is an entry with no hash

That is the entire state machine, and the most important thing to know about
the format.

- No `hash` and no `hashes` → a **draft**. It renders in the *In Progress*
  panel.
- Either present → **logged**. It renders in the log, with its diffstat.

There is no `status: draft`, no separate directory, and no scratch file. Adding
a hash is what publishes an entry, which is why stamping is the only publish
step and why nothing can get stranded.

A consumer deciding whether an entry is a draft should test for the absence of
both keys, not for the presence of a status field.

## Wikilinks

`[[slug]]` in any body links to another node. The renderer resolves the slug
against the node set and marks unresolvable links with a
`dl-wikilink-missing` class rather than failing — a link to a node you have not
written yet is a valid thing to write.

Links are the graph. There is no separate index file to keep in sync, and no
link database: the graph is recomputed from the bodies on every render.

## Rich components

A fenced code block whose language is registered renders as a component; see
[Components](components) for the six built in and the keys each takes.

**An unregistered language renders as an ordinary code block.** This is a
compatibility guarantee, not a fallback: an entry using a component your katra
does not have still renders, showing the block's YAML as source. Nothing errors,
and nothing is lost. It is why adding a component is a safe, additive change.

## Media

`katra/media/` holds everything an entry references. Paths in frontmatter and
in component bodies are relative to the katra directory (`media/shot.png`), not
to the entry file.

`katra capture` imports a file, giving it a collision-free name. `katra doctor`
reports references that point at files which are not there — the one integrity
check the format needs, because everything else is just markdown.

## The compatibility rules

For anyone writing a tool that reads or writes a katra, and for anyone changing
katra itself:

- **An unknown frontmatter key is ignored, never an error.** Adding an optional
  key is a safe change. A consumer older than `spec` ignores it and shows the
  task with no reference at all — only the prose written from it is lost.
  Ignored is not erased: when katra rewrites a node (a status change, a
  stamp), it writes every key it does not know back with its value, after the
  ones it does. The values are re-encoded, not copied: comments are dropped,
  anchors are expanded, flow lists become block lists, and a scalar may change
  spelling (`0755` becomes `493`, `1.10` becomes `1.1`). Quote a value whose
  spelling matters.
- **A value of the wrong shape degrades, too.** `blocked_by: other-task` reads
  as a one-item list. A shape katra cannot hold at all (a list under `owner`)
  leaves that field empty; the node still lists and renders, `katra doctor`
  reports it, and katra refuses to rewrite that file until it is fixed by
  hand, because rewriting would erase the value.
- **A new status value degrades silently, the same way.** A consumer older
  than `specced` finds it outside every switch it wrote; it must fall into
  whatever default bucket it already has (a `specced` task rendering as
  `todo`, say) rather than erroring or vanishing from a count it used to
  appear in.
- **An unknown fence language degrades to a code block.**
- **An unknown `type` is not an entry.** Consumers filtering for entries should
  match `type` absent or `entry`, rather than excluding the types they know.
- **Renaming or repurposing a key is a breaking change**, and so is making an
  optional key required. Somebody's 2026 entry has to render next year.

The static build's `data.json` is a *rendering*, not the format. It is
regenerated from the markdown on every build, its shape follows the viewer's
needs, and it carries no compatibility promise. Read the markdown.

## What is deliberately not in the format

- **No entry ids.** The file path is the identity. This makes `git mv` a rename
  and makes a hand-edited file still valid, at the cost of making a slug change
  break inbound wikilinks — which `katra doctor` will tell you about.
- **No ordering field.** Date plus time plus filename is the order. An explicit
  `order:` would be a second source of truth that drifts.
- **No author field.** Git already knows. A katra is per-repository, and the
  commit it is stamped with carries the author.
