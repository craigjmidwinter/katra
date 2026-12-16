---
title: A primer is a typed node named by its range
date: "2026-12-16"
time: "09:30:00"
tags:
    - primer
summary: type primer in entries/, identified by the range as it was named, never by hashes
type: decision
status: accepted
entry: primer-r1-a-reviewer-s-map-from-a-diff
---

`katra primer` saves to `entries/` with `type: primer`. Draft-ness is an
entry-only concept, so a primer is never the active draft a stamp or the
post-commit hook could land on, and the format already promises that an
unknown type is not an entry, so older consumers skip it rather than show it
as a log post.

Its identity is the `range` key: the range as a person named it
(`main..my-branch`), not the hashes. The hashes move every time the branch
gains a commit; the name does not. Keying on hashes would mint a second
primer on every re-run, which is the one thing the command must never do.
`base` and `head` carry the hashes it last described.

Rejected: a separate `primers/` directory. It would add a sixth store
directory that every reader would have to learn, for a node that is, like an
entry, a dated account of a change.
