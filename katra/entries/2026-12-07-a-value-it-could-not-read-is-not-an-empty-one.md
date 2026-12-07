---
title: A value it could not read is not an empty one
date: "2026-12-07"
time: "23:38:35"
tags:
    - core
    - fix
hash: 36a4c83
stat:
    f: 6
    a: 65
    d: 5
summary: migrate interim-tags skips nodes with unreadable frontmatter (N1)
---

Review found that `migrate interim-tags --write` could replace a hand-written `owner: [a, b]` with a tag value. The unreadable field reads as empty, so the tag looked free to fill it, and Apply edits the raw YAML, past the Serialize refusal.

The planner now skips the whole node and lists it. Skipping only the affected tag was the alternative; skipping the node is simpler and also covers an unreadable `tags` value.

Not built or tested on the authoring machine: the test run, and the run with the fix reverted, are requested from the gate worker.
