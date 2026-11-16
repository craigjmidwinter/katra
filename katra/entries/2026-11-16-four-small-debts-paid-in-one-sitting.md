---
title: Four small debts, paid in one sitting
date: "2026-11-16"
time: "13:22:43"
tags:
    - hub
    - setup
    - security
    - performance
hash: d2733a8
stat:
    f: 16
    a: 851
    d: 69
summary: Hub links encode id and slug, hub install previews itself, the hub stops re-parsing every corpus per request, and setup gets a real uninstall.
closes:
    - viewer-hub-escape-id-slug-in-projhref-navhref-for-defense-in-depth
    - katra-hub-install-dry-run-preview-the-launchd-plist-and-paths-before-writing
    - hub-cache-per-project-listnodes-across-the-registry-refresh-window
    - katra-setup-uninstall-one-command-removes-everything-setup-created
---

Four tasks from August's ergonomics and security sweeps, picked up in a spare
window. Each was small alone; together they close out the hub's loose ends.

## Hub links encode what they carry

`projHref` built `/p/<id>/#<slug>` by concatenation. Ids and slugs pass
`core.Slugify`, so nothing was exploitable, but the hub reads both from other
repos' trees, and the rest of `hub.go` escapes everything it emits. The link
builder now percent-encodes the id as a path segment and the slug as a
fragment, which is the identity on any slugified input, so no existing link
changes. HTML call sites go through `projLink`, which also attribute-escapes;
the JSON API keeps the plain URL, where HTML escaping would corrupt it.

`navHref` needed no change: it only ever returns constants from its switch,
never the key it was given. That is now written next to it, so a new key does
not quietly break the property.

The viewer resolves a bare `#slug` by literal lookup, so it now also tries the
decoded form; a malformed escape falls back to the raw hash.

## `hub install --dry-run`

The install plan (binary, plist path, log path, rendered plist) is computed
first, and both the dry run and the real install read from it, so the preview
cannot drift from what is written. The dry run works on any OS, so a Linux
reviewer can read the agent before it lands on a Mac. Writing it showed that
the plist interpolated paths raw; a home directory with `&` in it would have
produced a plist launchd rejects. The paths are now XML-escaped.

## The hub stops re-parsing

Every hub page called `ListNodes` for every type in every project on every
request. The cache keys on store and type, and a cached list is reused only
while a fingerprint of the directory (each `.md` file's name, size and mtime)
still matches.

## `setup --uninstall`

The README listed five things setup creates and five separate ways to undo
them, one of which was hand-editing JSON. `katra setup --uninstall` now does
the four that belong to the repo, reports each, and is a no-op the second time.

## What the dry run prints

On Linux, with HOME pointed at a scratch directory (paths rewritten to the Mac
shape for reading):

```text
dry run: nothing written, nothing loaded

would write   /Users/you/Library/LaunchAgents/com.katra.hub.plist (new file)
would run     launchctl unload /Users/you/Library/LaunchAgents/com.katra.hub.plist
would run     launchctl load -w /Users/you/Library/LaunchAgents/com.katra.hub.plist
agent runs    /usr/local/bin/katra hub serve --port 4200 (at login, kept alive)
logs to       /Users/you/Library/Logs/katra-hub.log
```

The plist follows, exactly as install would write it.

## Rejected alternatives

- **A TTL on the hub cache** (the task title says "across the registry-refresh
  window"). The watcher reloads open tabs the instant a file changes; a tab
  reloading into a cache that is still inside its TTL shows the old page and is
  never told again. The fingerprint check is exact, so there is no window.
- **Fingerprinting by directory mtime alone.** One stat instead of one a file,
  but a directory mtime moves on create, delete and rename, not on an in-place
  write, and `os.WriteFile` (katra's own writes) is in place. Edits would go
  unseen.
- **Keeping the registry entry on uninstall.** The README argued that
  uninstalling the automation is not abandoning the log. But the entry is
  something setup created, and a command named uninstall that leaves the log on
  the hub surprises more than it helps; `katra hub scan` re-adds it in one step.
- **Removing the launchd agent from `setup --uninstall`.** setup never
  creates it, and it is machine-wide: uninstalling one repo must not take the
  hub down for every other one.

## Measured

On fabric (slow disk), hub index over 15 projects of 100 nodes: 3.9 s a
render uncached, 0.5-0.8 s cached (`BenchmarkHubIndex`). The profile puts what
is left in the stat calls that keep the cache exact, not in parsing.
