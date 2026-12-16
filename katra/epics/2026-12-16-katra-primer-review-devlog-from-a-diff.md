---
title: 'katra primer: review devlog from a diff'
date: "2026-12-16"
time: "09:00:00"
tags:
    - primer
    - review
summary: A readable devlog for a whole change, written from a diff for the reviewer to read first.
type: epic
status: active
horizon: now
---

`katra primer [<base>..<head> | <branch> | --pr <n>]` writes one document that
a reviewer reads before the diff: what the change does and why, the katra
records that motivated it, how it is built, where to look, and the risk and
test notes. It is a map, not a review verdict; the diff stays the source of
truth.

katra stays model-free and makes no network calls. Without a writer the
primer is a scaffold whose deterministic sections are complete; the prose for
the summary and the architecture comes from the agent already in the session
(over MCP) or a command the person names (`--exec`).

Rounds:

- **R1** — the command, range resolution, record linking, the snippet picker,
  risk notes, the scaffold, and the entry, `--stdout` and `--out` outputs.
- **R2** — `primer_context` and `primer_write` MCP tools, the skill, `--exec`
  with a timeout and a size cap.
- **R3** — the viewer renders the `primer` type; `katra list` and
  `katra build` include it.
