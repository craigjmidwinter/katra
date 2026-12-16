# Changelog

All notable changes to katra are documented here, in [Keep a
Changelog](https://keepachangelog.com/en/1.1.0/) format.

No version has been tagged yet — see [Status and
scope](README.md#status-and-scope) and [RELEASING.md](RELEASING.md). Until the
first release, everything lands under `[Unreleased]`.

## [Unreleased]

### Security

- **Nothing in a katra is read through a link that leaves it.** A cloned katra
  could ship a node, a type directory, `config.yml` or a state file that was
  really a link to any file on the host, and katra rendered and published it.
  Such a path is now skipped with a warning, and writes through it are refused.
  Links that stay inside the katra still work.
- **The katra directory may not be a link to somewhere else,** such as another
  project's katra: it must resolve below the directory holding it. A store kept
  elsewhere by symlink must now be reached by its real path (`KATRA_DIR`).
- **`doctor`, `task spec` and the MCP server no longer check whether a file
  outside the repository exists.** Such a reference is reported as outside.
- **Media import no longer writes into a `media/` that links outside the
  katra,** with or without `--allow-external-media`.
- **An embed's `src` must be a relative path.** Anything else renders as a
  placeholder. The page policy already blocked external frames.
- **Every media path that leads outside `media/` gets the same 403,** whether or
  not the target exists, including one swapped in while the request is served.
- **Server errors no longer send their detail to the client.** The message could
  carry paths on the host. It is printed by the server instead.
- **`media/` must resolve inside the katra directory.** git carries symlinks, so
  a cloned katra whose `media/` pointed elsewhere served and published whatever
  was there. Such a directory is now refused. To keep media elsewhere on purpose, pass
  `--allow-external-media` to `serve`, `hub serve`, `hub install` or `build`;
  nothing in the repository can grant it.
- **Embeds run in an opaque origin.** The sandbox is now `allow-scripts
  allow-pointer-lock`, because `allow-same-origin` let an embed remove it. Under
  `serve` and `hub serve`, every `media/` response is sandboxed by header as
  well, so opening a file directly no longer runs it on the viewer origin.
- **Content security policy on every page.** Inline event handlers and
  `javascript:` links in entries no longer run, and remote images and frames are
  blocked. This changes existing content: see
  [the migration note](docs/components.md#migrating-to-the-opaque-origin-sandbox).
- **Fixed stored cross-site scripting in the hub.** A node's slug comes from
  its filename, which does not pass `core.Slugify`, and the hub reads other
  repositories' trees: a hostile filename could inject script into hub pages.
  Hub links now encode the project id and slug, and are attribute-escaped.

### Fixed

- **`katra setup` writes nothing when `settings.json` is a dangling symlink or
  holds hooks of the wrong shape.** It used to install part of itself, or replace
  the odd value.
- **`katra setup` no longer overwrites a `settings.json` it cannot parse.** It
  stops, names the file and writes nothing.
- **`katra setup` no longer replaces a dangling `settings.json` symlink** with a
  regular file. It reports the link and leaves it.
- **A symlink inside `media/` can no longer take a file from outside it into
  view.**
  `serve` and `hub serve` refuse a media path that resolves outside the media
  directory, and `build` does not copy such a link's target.
- **`katra setup` and `setup --uninstall` leave your own hooks alone.** Only the
  exact commands setup writes count as katra's, not any command that mentions
  katra. `settings.json` is replaced by a rename, not rewritten in place.
- **`katra setup --uninstall` checks every step before removing anything,** and
  exits non-zero if any step fails.
- **One hand-written value of the wrong shape no longer makes the whole store
  unreadable.** `blocked_by: other-task` reads as a one-item list; a shape
  katra cannot hold (a list under `owner`) leaves that field empty, is
  reported by `doctor`, and stops katra rewriting the file rather than
  erasing the value. Reported in review before release.
- **`katra migrate interim-tags` skips a node with values it cannot read**
  and lists it, where a matching tag could overwrite a hand-written list or map.
  Reported in review before release.
- **`katra migrate interim-tags` no longer writes an unreadable file** when
  the key it fills was present but empty (`owner:`), and checks every file
  reads back as planned before replacing it.
- **Saving a node no longer erases frontmatter keys katra does not know.** A
  status change or stamp re-wrote the file from katra's own fields, so a key
  added by another tool, or by a newer katra, vanished the first time an older
  one touched the file. Unknown keys now round-trip with their values.

### Added

- **`katra primer`** writes a reviewer's primer for a change: what it does,
  the katra records that motivated it, the components it touches, the
  snippets worth opening and the risky files, read before the diff. It is a
  committed `type: primer` draft by default, or `--stdout` / `--out FILE`. It
  is model-free and offline; the summary and architecture are left as a
  marked scaffold. Secret-looking, binary and ignored files are listed by
  path and never read.

- **`katra migrate interim-tags --normalize-status`** rewrites a task's
  `status: open` to `todo`. It is a dry run unless `--write` or `--apply`.
- **`katra migrate interim-tags [--write]`** moves `owner:`, `blocked-by:` and
  `size:` tags into `owner`, `blocked_by` and `effort`. It is a dry run by
  default, edits only the migrated lines, and is idempotent. Conflicts are
  reported and left as tags.
- **`--owner` on `task new` and `epic new`** (and `owner` on the MCP
  creation tools), plus **`requireOwner`** in `config.yml`, off by default,
  which refuses to create a task or epic without one. The viewer's board shows
  a task's owner.
- **`katra doctor` checks the initiative model**, as warnings only: values no
  writer would produce, blockers that name no node or are all finished, and
  owner gaps once a katra uses owners.
- **Tasks can be `blocked` or `waiting_on_owner`.** `katra task block <slug>
  --by …` records what a task waits on (node slugs or free text), `task wait
  --owner` marks it waiting on a person, and `task unblock` returns it to
  `todo` or `specced`. The MCP server gains `katra_task_block` and
  `katra_task_unblock`. The board, in the viewer and the hub, has a Blocked
  column that says what each card waits on. An epic counts both statuses as
  not started.
- **Status changes are validated.** `task start`/`done` and the MCP
  `katra_task_set_status` refuse a status the node's type does not have, and a
  `blocked` or `waiting_on_owner` the node cannot support, and write nothing.
  Only problems the change introduces are refused; an older odd value
  elsewhere in the node does not block it.
- **Effort is a fixed scale, `XS|S|M|L|XL`.** `task new --effort` and the MCP
  `task_new` tool accept any case and write uppercase, and refuse anything
  else with the scale in the error. Files already on disk still read; `doctor`
  will report odd values in a later change.
- **`owner` and `blocked_by` frontmatter keys** for tasks and epics: who
  answers for a node, and what it waits on (node slugs, or free text for an
  outside blocker). Both are optional, and a node without them is written
  exactly as before. `core.ValidateNode` checks them for writers; readers
  never reject a node.
- **`katra setup --uninstall`** reverses setup in one command: the skill,
  katra's Claude Code hooks, the post-commit block and the hub registry entry.
  It keeps your other settings and never touches `katra/`.
- **`katra hub install --dry-run`** prints the launchd plist, the paths and
  the `launchctl` commands without writing anything, on any OS.
- **`rawHTML: allow|sanitize`** in `config.yml`. `sanitize` strips raw HTML from
  entries; the default keeps it.
- **Windows release support.** Tagged releases now include amd64 and arm64 zip
  archives containing `katra.exe` and `katra-mcp.exe`, plus matching MCPB
  bundles. Native Windows locking and path handling make those binaries usable,
  not merely cross-compiled.
- **One harness-neutral Katra workflow.** The complete epic → specced task →
  committed spec → running entry → decision/evidence → stamp/closure loop now
  lives in public docs and canonical `AGENTS.md`, rather than depending on the
  Claude Code skill. Release CI checks the packaged CLI for all three spec-phase
  surfaces that an installed v0.1.0 binary lacks.
- **Official MCP Registry release packaging.** The existing 15-tool
  `katra-mcp` stdio server now has validated `server.json` metadata, a minimal
  registry-only OCI wrapper, and tag-gated GitHub OIDC publication with no
  stored registry token. Native binaries remain the supported install path;
  no image is published before the first tag.
- **The core log workflow.** `katra new` starts a draft, `katra append` /
  `capture` / `compare` build it up while you work, and the commit you were
  already making stamps it with its hash and diffstat. A draft is an entry
  with no commit hash — that's the whole state machine, so nothing sits in a
  scratch file waiting to be promoted.
- **Six rich components** — `compare`, `gallery`, `video`, `embed`, `note`,
  `warning` — as fenced code blocks. An unregistered language renders as a
  plain code block instead of erroring, so an entry written against a newer
  katra still reads in an older one.
- **A node model beyond entries**: `task`, `epic`, `decision` and `article`
  node types, cross-linked with `[[wikilinks]]` and rolled up onto a board and
  a roadmap.
- **A `specced` task status and `spec:` reference.** `katra task spec <slug>
  <ref>` points a task at a committed design — a decision, an article, or a
  path in the repo — and moves it from `todo` to `specced`: a design exists,
  committed, and nobody has started building it yet.
- **Agent integration**: a Claude Code skill, seven lifecycle hooks
  (`SessionStart`, `PostToolUse`, `Stop`, `PreToolUse`, and the git
  post-commit stamp), an optional commit gate that blocks a commit whose
  authored changes nothing has declared a purpose for, an MCP server
  (`katra-mcp`) for clients that would rather call a tool than shell out, and
  `katra memory scan` to ingest Claude Code's own project memory into a
  local, gitignored ledger.
- **The hub.** `katra hub serve` gives every registered katra on the machine
  one cross-project board, roadmap and merged chronological log, with a
  launchd agent for macOS (`katra hub install`) and a systemd unit in
  `contrib/` for Linux.
- **`katra build`**, a self-contained static site — `index.html`, `data.json`,
  media, no external requests — and `katra build --all` for the hub's
  cross-project equivalent.

### Changed

- **`katra build` empties the output's `media/` before copying.** Files from an
  earlier build, including media refused since, used to stay published. It stops,
  deleting nothing, if `media/` is in a directory that is not an earlier build.
- **`katra serve` and `katra hub serve` now listen on loopback only.** They used
  to listen on every interface with no authentication, including the login agent
  from `katra hub install`. Pass `--lan` for the old behaviour. An installed agent
  becomes loopback-only when it next starts on this version.
- **Both servers refuse a request under a name that is not theirs** (403), which
  stops DNS rebinding. Accepted: `localhost`, `127.0.0.1`, `[::1]`, and with
  `--lan` the hostname and network addresses. A reverse proxy or a `name.local`
  address that sends another `Host` is now refused. The servers print
  `127.0.0.1` rather than `localhost`.
- **The hub parses each project once, not once a request.** Parsed nodes are
  cached per store and type, and reused only while every file's name, size
  and mtime is unchanged, so an edit shows on the next load as before. On 15
  projects of 100 nodes, a hub index render went from 3.9 s to 0.5–0.8 s on a
  slow disk; what remains is the stat a file that keeps the cache exact.
