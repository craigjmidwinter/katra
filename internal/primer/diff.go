package primer

import (
	"regexp"
	"strconv"
	"strings"
)

// Hunk is one "@@" section of a unified diff.
type Hunk struct {
	File     string
	OldStart int
	NewStart int
	Section  string   // the text git prints after the second @@: the enclosing function, when it found one
	Lines    []string // raw diff lines, each still carrying its ' ', '+', '-' or '\' prefix
	Added    int
	Deleted  int
}

// Changed is the hunk's line churn.
func (h Hunk) Changed() int { return h.Added + h.Deleted }

// newLineAt is the new-file line number of Lines[i]. A removed line has no
// new-file number of its own; it reports the line it sits before.
func (h Hunk) newLineAt(i int) int {
	n := h.NewStart
	for _, l := range h.Lines[:i] {
		if l != "" && (l[0] == ' ' || l[0] == '+') {
			n++
		}
	}
	return n
}

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@ ?(.*)$`)

// parsePatch splits a unified diff (as git diff prints it with a/ and b/
// prefixes) into hunks, in the order git printed them.
func parsePatch(patch string) []Hunk {
	var hunks []Hunk
	var cur *Hunk
	var oldPath, newPath string
	inHeader := false
	flush := func() {
		if cur != nil {
			hunks = append(hunks, *cur)
			cur = nil
		}
	}
	for _, l := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			flush()
			oldPath, newPath = "", ""
			inHeader = true
		case inHeader && strings.HasPrefix(l, "--- "):
			oldPath = patchPath(strings.TrimPrefix(l, "--- "), "a/")
		case inHeader && strings.HasPrefix(l, "+++ "):
			newPath = patchPath(strings.TrimPrefix(l, "+++ "), "b/")
		case strings.HasPrefix(l, "@@ "):
			m := hunkHeaderRe.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			flush()
			inHeader = false
			file := newPath
			if file == "" {
				file = oldPath // a deleted file has only its old name
			}
			oldStart, _ := strconv.Atoi(m[1])
			newStart, _ := strconv.Atoi(m[2])
			cur = &Hunk{File: file, OldStart: oldStart, NewStart: newStart, Section: strings.TrimSpace(m[3])}
		case cur != nil && l != "":
			switch l[0] {
			case '+':
				cur.Added++
			case '-':
				cur.Deleted++
			case ' ', '\\':
			default:
				continue
			}
			cur.Lines = append(cur.Lines, l)
		}
	}
	flush()
	return hunks
}

// patchPath reads a path from a ---/+++ header line: "/dev/null" is no path,
// a quoted path is unquoted, and the a/ or b/ prefix is dropped.
func patchPath(s, prefix string) string {
	s = strings.TrimRight(s, "\t")
	if s == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	return strings.TrimPrefix(s, prefix)
}
