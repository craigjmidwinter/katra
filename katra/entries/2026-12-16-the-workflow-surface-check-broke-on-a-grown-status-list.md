---
title: The workflow-surface check broke on a grown status list
date: "2026-12-16"
time: "08:30:00"
tags:
    - ci
summary: the archive check grepped for the old five-status help text; it is now a prefix check and a suffix check
---

`scripts/check-workflow-surface.sh` checks a packaged `katra` binary against
the published spec-to-stamp workflow. One of its checks looked for the
literal text `todo|specced|doing|done|cut` in `katra task list --help`.

The status list grew on purpose: `blocked` and `waiting_on_owner` were
added, and the flag's help now reads
`todo|specced|doing|blocked|waiting_on_owner|done|cut`. The fixed-string grep
could no longer match a correct binary, and under `set -euo pipefail` the
check fails.

It is now two checks, both required: the order prefix `todo|specced|doing|`
(specced sits between todo and doing) and the suffix `|done|cut` (the list
still ends with done and cut). Everything the old exact line checked is still
checked except the middle, which is free to grow.

## Not this entry's subject: the release dry run

Separately, and earlier in the same job, the release dry run fails at
"Validate release config": `goreleaser check`, with v2.20.5 resolved from the
floating `~> v2` version range, exits 2 (CI run 47821102149). That failure is
not caused by the check above, which runs later. Its cause is not yet known;
a follow-up task will take it.
