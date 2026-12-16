---
title: CLI reference
layout: default
nav_order: 4
description: >-
  Every katra command and flag — creating and stamping entries, capturing
  media, serving and building, the node model, and the agent-facing commands.
---

# CLI reference

Every command resolves the katra by looking for a `katra/` directory (or the
legacy `devlog/`) at the git root, unless `$KATRA_DIR` names one explicitly.
The commands that come up most, in the order you would actually run them:

```bash
katra init                       # create katra/ in this repo
katra new "Reworked the swing"   # start a draft
katra append "Why X over Y."     # write into it
katra capture shot.png           # drop a screenshot into it
katra stamp                      # attach HEAD's hash + diffstat, publish it
katra serve                      # live page at http://127.0.0.1:8080
```

Everything below is the full reference: every command, every flag.

## Setting up

### `katra init`

Create a katra in this repository.

| Flag | Meaning |
| --- | --- |
| `--title T` | Log title. Defaults to the repository name. |
| `--here` | Create it in the current directory rather than the repo root. |
| `--install-hook` | Also install the `post-commit` auto-stamp hook. |

### `katra setup`

Install the Claude Code integration on this repo: store, skill, Claude Code
hooks, portable Git auto-stamp, and hub registration. **Idempotent** — re-run
it after upgrading katra to pick up new hook wiring. Other harnesses use
`katra init --install-hook` or `katra hook install` instead.

| Flag | Meaning |
| --- | --- |
| `--no-gate` | Install the session nudges but not the blocking commit gate. |
| `--uninstall` | Remove what setup installed in this repo: the skill, katra's hooks in `.claude/settings.json`, the post-commit block and the hub registry entry. Never touches `katra/`. Checks every step first, and exits non-zero if any step fails. See [Uninstalling](https://github.com/craigjmidwinter/katra#uninstalling). |

See [Agents](agents) for what each hook does and what the gate blocks.

## Writing

### `katra new "Title"`

Start a draft entry.

| Flag | Meaning |
| --- | --- |
| `--tags a,b` | Comma-separated tags. |
| `--summary S` | One-line summary for the index. |
| `--body M` | Initial body markdown. |
| `--date YYYY-MM-DD` | Entry date. Defaults to today. |
| `--featured` | Mark as a Deep Dive. |

The title is a headline — write it like one. "The HUD was eating the city"
beats "Implemented WorldHUD.cs changes".

### `katra append [text...]`

Append markdown to a draft. Takes text arguments, `--file`, or stdin.

| Flag | Meaning |
| --- | --- |
| `--entry SLUG` | Target entry. Defaults to the active draft. |
| `--file F` | Read markdown from a file; `-` for stdin. |

### `katra capture <file>`

Copy an image, gif, video or HTML artifact into `media/` and append the right
block to the active draft.

| Flag | Meaning |
| --- | --- |
| `--caption C` | Caption for the media. |
| `--entry SLUG` | Target entry. Defaults to the active draft. |
| `--name N` | Store under this filename. |
| `--as KIND` | Force `image`, `video` or `embed`. |
| `--no-append` | Import only; do not add it to an entry. |

### `katra compare <before> <after>`

Import two images and append a before/after slider.

| Flag | Meaning |
| --- | --- |
| `--caption C` | |
| `--entry SLUG` | |
| `--no-import` | The paths already point inside `media/`; do not copy. |

## Stamping

### `katra stamp`

Stamp the active draft with one or more commit hashes and the computed
diffstat, moving it from *In Progress* into the log. Defaults to `HEAD`.

| Flag | Meaning |
| --- | --- |
| `--hash a,b,c` | Commit hash(es). Repeat or comma-separate for a chapter. |
| `--entry SLUG` | Target entry. Defaults to the active draft. |
| `--closes SLUG` | Task slug(s) this entry completes — marks them done and links them. |
| `--commit` | `git add` + commit the stamped entry. |

### `katra hook install | uninstall`

Manage the git `post-commit` auto-stamp hook. After each commit it stamps the
active draft with that commit, skipping its own stamp commits and commits that
only touch the katra.

The hook honours `core.hooksPath`. Under husky it installs to the tracked
`.husky/post-commit`, not the generated `.husky/_/`, which husky regenerates on
every `npm install`.

### `katra check`

Exit **1** if code is staged with no *written* draft — no draft at all, or
one whose body is still `katra new`'s "Start writing here." placeholder, which
records nothing — else exit **0**. Intended for commit-gate hooks; `--quiet`
suppresses the message. It fails open: any uncertainty (no store, a git error,
nothing staged, only the katra staged) exits 0, so a katra bug can never
strand a commit.

## Reading and publishing

### `katra list`

List entries, newest first.

| Flag | Meaning |
| --- | --- |
| `--drafts` | Only unstamped drafts. |
| `--json` | Machine-readable output. |

### `katra serve`

Serve the live, auto-reloading page. It answers this machine only, and only
requests whose `Host` is `localhost`, `127.0.0.1` or `[::1]` (with `--lan`, also
the machine's hostname and network addresses).

| Flag | Meaning |
| --- | --- |
| `--port N` | Defaults to `8080`. |
| `--lan` | Listen on all network interfaces. There is no authentication. |

### `katra build`

Build a static site — `index.html`, `data.json` and media — into a
self-contained directory with no external requests.

| Flag | Meaning |
| --- | --- |
| `--out DIR` | Output directory. Defaults to `dist`. |
| `--all` | Build one aggregate site of every registered katra. |

`index.html`, `app.js`, `styles.css` and `data.json` are **rewritten on every
build**. Files you add to the output directory yourself are untouched — which is
what makes this worth stating rather than assuming: the build respecting your
added file does not mean it respects your edit to a generated one. Anything
hand-edited into those four is gone on the next build, and the page keeps
rendering, so the loss is invisible until whatever it powered is missed.

Host customisations (analytics, social tags, a favicon) belong in a step that
runs after the build. Check it by confirming a fresh build plus that step
reproduces the committed file — looking at the page proves it worked once, not
that it still works.

### `katra primer [<base>..<head> | <branch>]`

Write a primer for a change: one document a reviewer reads before the diff. It
holds, in order, the change in one paragraph; the katra records that motivated
it (entries stamped with a commit in the range, records the range adds or
changes, the decisions, tasks and epics those entries link, and slugs, ids and
URLs named in the commit messages); the components it touches, by Go package or
top-level folder, with a mermaid diagram when imports between packages
changed; the code snippets worth opening, each with its `file:line`; risk and
test notes; and a line saying it is a map, not a review verdict.

With no argument the range is the current branch from its merge base with
`main` (or `master`). `A..B` is taken as written; `A...B` and a bare branch
measure from the merge base. katra writes no prose: the one-paragraph summary
and the architecture are a scaffold of commit subjects and components under a
`(summary not written)` marker. Everything else is complete and deterministic,
and the command makes no network call beyond the `git ls-remote` that `--pr`
may need.

Binary files, files git ignores, and files that look secret (`.env*`, `*.pem`,
`*.key`, `id_*`, `*secret*`, `*credential*`) are listed by path and never read.

| Flag | Meaning |
| --- | --- |
| `--pr N` | Describe pull request `N`: `refs/pull/N/head` if fetched, else its hash from `git ls-remote origin`. No API call. |
| `--stdout` | Print the markdown, titled, for a pull request description. |
| `--out FILE` | Write the markdown to `FILE`, with record links relative to it. |
| `--max-snippets N` | Most snippets. Defaults to `8`. |
| `--max-snippet-lines N` | Most lines in one snippet. Defaults to `30`. |

The default output is a node of type `primer` in `entries/`, to commit with the
branch so it travels with the pull request. Re-running on the same range
updates it, and keeps any prose written into its first and third sections.

### `katra checkpoint`

Capture open loops before losing context — status, not narrative.

An entry says what happened; a checkpoint says what is unfinished. Use it when a
session is about to be compacted or cleared, which is the moment knowledge is
destroyed *between* commits — the failure `katra check` cannot help with,
because it only speaks at commit time.

Everything katra can derive is derived: tasks in flight and owed, changed code
and whether it has been declared, unresolved memory, the branch and commit. The
part only the session knows is added as text, `--file`, or stdin.

| Flag | Meaning |
| --- | --- |
| `--entry SLUG` | Target entry. Defaults to the active draft. |
| `--file PATH` | Read the note from a file (`-` for stdin). |
| `--dry-run` | Print the checkpoint instead of writing it. |

With no active draft, one is created — a session running out of room should not
have to make a second decision.

The `PreCompact` hook runs this automatically when there is something in flight,
so the derived half survives even if the session does nothing. It stays silent
when nothing is in flight, because a hook that fires every time is one people
mute.

### `katra migrate interim-tags [--write] [--normalize-status]`

Move the tags a katra used before these keys existed into the keys:
`owner:<who>` becomes `owner`, `blocked-by:<slug>` an item in `blocked_by`, and
`size:<XS..XL>` the `effort` (it replaces the old effort, since `XL` had no key
before). Migrated tags are dropped. Only tasks and epics are migrated.

Without `--write` it prints the plan per node and changes no file. With
`--write` it applies the plan as a minimal edit: only the migrated lines
change, and quoting, key order and the body are left exactly as they were. A
second run finds nothing to do.

A task or epic with a frontmatter value katra cannot read (a list under
`owner`, say) is skipped whole and listed; fix it by hand and run again.

With `--normalize-status`, a task's `status: open` is also rewritten to `todo`,
under the same rules: a dry run until `--write` (or `--apply`), and a node with an
unreadable value is skipped. An epic's `open` is reported and left.

A conflict stays a tag and is reported: two owner tags or two size tags on one
node, an owner tag that disagrees with an existing `owner`, a size off the
scale. Each file is checked to read back with the planned values before it is
replaced, and is replaced by a rename, so an interrupted run leaves whole
files. A file's own list indent is kept. No other status is
changed; a task that gains `blocked_by` stays as it was until someone runs
`katra task block`.

### `katra doctor`

Check the katra for problems: dangling media references and entries that fail
to parse. Exits **1** when it finds something, else exits **0**.

It also reports things that are not broken, only worth knowing, as warnings that
do not affect the exit code:

- published entries carrying no visual (a count, the coverage percentage, and
  the first few offenders by name)
- epics whose stored status disagrees with the status their child tasks
  compute — fix with `katra epic rollup --write`
- a task's `spec:` reference that resolves to neither a node nor a file
- a node value no writer would produce: a status its type does not have, an
  effort off the `XS`–`XL` scale, `blocked` with no `blocked_by`
- a blocked task whose blocker looks like a slug but names no node, or whose
  blockers are all done or cut — fix with `katra task unblock`. A blocker
  with a space in it is free text, and one shaped like an ask id
  (`20261111-1d3c47`) is a pending decision; neither is checked.
- a frontmatter value of a shape katra cannot read, which also stops katra
  rewriting that file, and a misspelt `blocked-by:` key
- open tasks and epics with no owner, once the katra sets `requireOwner` or
  any node has an owner
- more than one draft open, and unreferenced files in `media/`

## The node model

{: .warning }
The installed v0.1.0 CLI predates `task spec`, `task new --spec`, and the
`specced` task-list help value. They are available in current source and are
gated against release artifacts for the next tag.

An entry is one kind of node. Tasks, epics, decisions and articles are the
others; they share the frontmatter schema and the `[[wikilink]]` graph. See
[On-disk format](format).

### `katra task new "Title"`

Create a task (status `todo`, or `specced` if `--spec` is given).

| Flag | Meaning |
| --- | --- |
| `--spec REF` | Spec artifact ref (node slug, or a path relative to the repo root); creates the task already `specced`. |
| `--effort XS\|S\|M\|L\|XL` | Effort estimate, any case; anything else is refused. |
| `--owner WHO` | Who answers for the task. Required when `config.yml` sets `requireOwner`. |
| `--epic SLUG` | Parent epic slug. |
| `--tags a,b` | Comma-separated tags. |
| `--summary S` | One-line summary. |
| `--body M` | Initial body markdown. |

### `katra task spec SLUG REF`

Point an existing task at a committed spec. `todo`/empty → `specced`;
`doing`/`done`/`cut` is left alone.

### `katra task start SLUG`

Mark it `doing`. Legal from `specced`.

### `katra task done SLUG`

Mark it `done`.

### `katra task block SLUG --by X [--by Y]`

Mark a task `blocked` and add each `--by` value to its `blocked_by` list,
keeping blockers already recorded. A value is a node slug, or free text for a
blocker outside the katra.

### `katra task wait SLUG [--owner WHO]`

Mark a task `waiting_on_owner`. Refused if the task has no `owner` and none is
given.

### `katra task unblock SLUG`

Return a `blocked` or `waiting_on_owner` task to `todo`, or to `specced` if it
has a spec, and clear `blocked_by`. Starting it again is `katra task start`.

`start`, `done`, `block`, `wait` and `unblock` refuse a change that would leave
the task invalid, such as `blocked` with nothing in `blocked_by`, and write
nothing.

### `katra task list`

List tasks, newest first.

| Flag | Meaning |
| --- | --- |
| `--status S` | Filter by status — `todo`, `specced`, `doing`, `blocked`, `waiting_on_owner`, `done`, `cut`. Comma-separate for more than one. |

### `katra epic new "Title"`

Create an epic (status `planned`).

| Flag | Meaning |
| --- | --- |
| `--horizon now\|next\|later` | Planning horizon. |
| `--owner WHO` | Who answers for the epic. Required when `config.yml` sets `requireOwner`. |
| `--tags a,b` | Comma-separated tags. |
| `--summary S` | One-line summary. |
| `--body M` | Initial body markdown. |

### `katra epic rollup [slug]`

Show each epic's status computed from its child tasks. A `specced`-only epic
counts as not started, same as `planned`.

| Flag | Meaning |
| --- | --- |
| `--write` | Apply the computed status instead of only displaying it. |

### `katra decide "Title"`

Record a decision (status `accepted`).

| Flag | Meaning |
| --- | --- |
| `--entry SLUG` | Entry slug that occasioned this decision. |
| `--supersedes a,b` | Slug(s) of decision(s) this replaces. |
| `--tags a,b` | Comma-separated tags. |
| `--summary S` | One-line summary. |
| `--body M` | Initial body markdown. |

### `katra article new "Title"`

Longer-form writing that is not tied to a commit.

| Flag | Meaning |
| --- | --- |
| `--tags a,b` | Comma-separated tags. |
| `--summary S` | One-line summary. |
| `--body M` | Initial body markdown. |

`REF`, on `task spec` and `task new --spec`, resolves first against a node
slug in the katra (a decision, article or entry — the same rule as a
`[[wikilink]]`), then against a path relative to the **repository root**. A
ref that resolves to neither still writes — the spec may be authored in the
same change — and shows up in `katra doctor` instead.

## Agent-facing commands

These exist for the [hooks](agents) to call. You can run them by hand, and
`reconcile status` in particular is useful when the commit gate has blocked you.

| Command | What it does |
| --- | --- |
| `katra reconcile status` | Print what the gate currently wants. |
| `katra reconcile --advance SLUG` | This work advances a task (`todo` → `doing`). |
| `katra reconcile --close SLUG` | This work closes a task, applied at publish. |
| `katra reconcile --no-task --reason R` | This work advances no task. |
| `katra reconcile --skip --reason R` | Resolve just this unit of work. |
| `katra memory scan` | Scan Claude Code memory and update the ledger. |
| `katra memory status` | List ledger generations. |
| `katra memory ignore <file>` | Mark a memory generation ignored. |
| `katra memory resolve <file>` | Resolve a generation into the log. |
| `katra agent-hook <event>` | The Claude Code hook adapter. Not for humans. |
| `katra guard` | Legacy PreToolUse guard, superseded by `agent-hook pre-commit`. |

## Rebuilding

`build` empties the output's `media/` before copying, so a file you have since
removed is not published again; anything you added there by hand goes too. With
`--all`, the media of a project no longer registered is removed as well. If the
output has a `media/` but is not an earlier katra build, `build` stops and
changes nothing.

## Media kept elsewhere

`serve`, `build`, `hub serve` and `hub install` take `--allow-external-media`,
which permits a `media/` that links outside its katra directory. For the hub and
`build --all` it applies to every registered katra. See
[Configuration](configuration#media-kept-elsewhere).

## Across projects

| Command | What it does |
| --- | --- |
| `katra hub list` | List every registered katra, pruning ones that no longer exist. |
| `katra hub scan [root...]` | Find and register every katra under a root. |
| `katra hub serve [--port N] [--lan]` | Serve them all from one URL. Defaults to `4200`, this machine only; `--lan` listens on all interfaces, with no authentication. |
| `katra hub install [--port N] [--lan] [--dry-run]` | Install a launchd agent so the hub runs at login (macOS). `--dry-run` prints the plist, its path, the log path and the `launchctl` commands, and changes nothing; it works on any OS. |
| `katra hub uninstall` | Remove it. |

See [The hub](hub).

## Environment

| Variable | Meaning |
| --- | --- |
| `KATRA_DIR` | Explicit path to the store directory, overriding discovery. |
| `DEVLOG_DIR` | The pre-rename name, still honoured. |
| `KATRA_REGISTRY` | Path to the hub registry. Defaults to `$XDG_CONFIG_HOME/katra/registry.yml`. |

## Exit codes

Contract, for anything scripting against the CLI:

| Code | Meaning |
| --- | --- |
| `0` | Success, or — for `katra check` and `katra doctor` specifically — nothing found to block. |
| `1` | Any command error (a bad flag, no store found, a git error) — and the deliberate case, `katra check`/`katra doctor` finding a problem. |
| `2` | `katra guard` and `katra agent-hook pre-commit` only, when the commit gate blocks. This is a Claude Code `PreToolUse` convention — exit 2 is what stops the tool call — not a general CLI exit code. |

Every other command follows the plain Unix convention: 0 on success, 1 on any
error, with the error printed to stderr.
