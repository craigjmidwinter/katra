package primer

import (
	"fmt"
	"strconv"
	"strings"
)

// Range is the resolved span a primer describes.
type Range struct {
	// Spelling is the range as a person would name it ("main..my-branch").
	// It is the primer's identity: re-running on the same spelling updates
	// the same draft, even after the branch has gained commits, because the
	// hashes move and the name does not.
	Spelling string
	BaseName string // the base as named, before resolution
	HeadName string // the head as named
	Base     string // full hash of the base commit (a merge base when one was computed)
	Head     string // full hash of the head commit
}

// defaultBases are tried in order when no base is named. The local branch
// comes first: it is what "merge-base(main)" means to someone on a branch,
// and the remote-tracking name covers a clone that never checked main out.
var defaultBases = []string{"main", "master", "origin/main", "origin/master"}

// resolveRange turns the command's arguments into a Range.
//
//   - "" measures the current branch from its merge base with main;
//   - "A..B" is taken as written (an empty side means HEAD, as in git);
//   - "A...B" measures B from the merge base of A and B;
//   - any other word is a branch or ref, measured from its merge base with main;
//   - pr > 0 finds refs/pull/<pr>/head locally, else asks the remote for its
//     hash with git ls-remote. It makes no API call.
func resolveRange(g gitRunner, spec string, pr int) (Range, error) {
	spec = strings.TrimSpace(spec)
	if pr < 0 {
		return Range{}, fmt.Errorf("--pr %d is not a pull request number", pr)
	}
	if pr > 0 && spec != "" {
		return Range{}, fmt.Errorf("give a range or --pr, not both")
	}
	var r Range
	switch {
	case pr > 0:
		head, err := pullHead(g, pr)
		if err != nil {
			return Range{}, err
		}
		base, err := defaultBase(g)
		if err != nil {
			return Range{}, err
		}
		r = Range{BaseName: base, HeadName: "refs/pull/" + strconv.Itoa(pr) + "/head", Head: head}
		if r.Base, err = g.mergeBase(base, head); err != nil {
			return Range{}, err
		}
	case strings.Contains(spec, "..."):
		a, b, _ := strings.Cut(spec, "...")
		r = Range{BaseName: orHEAD(a), HeadName: orHEAD(b)}
		var err error
		if r.Head, err = g.commitOf(r.HeadName); err != nil {
			return Range{}, err
		}
		if _, err = g.commitOf(r.BaseName); err != nil {
			return Range{}, err
		}
		if r.Base, err = g.mergeBase(r.BaseName, r.Head); err != nil {
			return Range{}, err
		}
	case strings.Contains(spec, ".."):
		a, b, _ := strings.Cut(spec, "..")
		r = Range{BaseName: orHEAD(a), HeadName: orHEAD(b)}
		var err error
		if r.Base, err = g.commitOf(r.BaseName); err != nil {
			return Range{}, err
		}
		if r.Head, err = g.commitOf(r.HeadName); err != nil {
			return Range{}, err
		}
	default:
		head := spec
		if head == "" {
			// Name the branch rather than HEAD: HEAD means something else
			// after a checkout, and the spelling is the draft's identity.
			if b, err := g.line("symbolic-ref", "--short", "-q", "HEAD"); err == nil && b != "" {
				head = b
			} else {
				head = "HEAD"
			}
		}
		base, err := defaultBase(g)
		if err != nil {
			return Range{}, err
		}
		r = Range{BaseName: base, HeadName: head}
		if r.Head, err = g.commitOf(head); err != nil {
			return Range{}, err
		}
		if r.Base, err = g.mergeBase(base, r.Head); err != nil {
			return Range{}, err
		}
	}
	if spec != "" && strings.Contains(spec, "..") {
		r.Spelling = spec
	} else {
		r.Spelling = r.BaseName + ".." + r.HeadName
	}
	if r.Base == r.Head {
		return Range{}, fmt.Errorf("%s has no commits to describe — run katra primer on a branch with work on it, or pass <base>..<head>", r.Spelling)
	}
	return r, nil
}

func orHEAD(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return "HEAD"
	}
	return s
}

// defaultBase is the first of defaultBases that names a commit here.
func defaultBase(g gitRunner) (string, error) {
	for _, b := range defaultBases {
		if _, err := g.commitOf(b); err == nil {
			return b, nil
		}
	}
	return "", fmt.Errorf("no main or master branch to measure from — pass a range such as <base>..HEAD")
}

// pullHead resolves a pull request's head commit from refs/pull/<n>/head: the
// local ref when one has been fetched, otherwise the hash the remote
// advertises for it, which must then already be in this clone.
func pullHead(g gitRunner, n int) (string, error) {
	ref := "refs/pull/" + strconv.Itoa(n) + "/head"
	if sha, err := g.commitOf(ref); err == nil {
		return sha, nil
	}
	out, err := g.line("ls-remote", "origin", ref)
	if err != nil {
		return "", fmt.Errorf("could not ask origin for %s — fetch it with `git fetch origin pull/%d/head` and pass the range instead: %w", ref, n, err)
	}
	var sha string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && f[1] == ref {
			sha = f[0]
		}
	}
	if sha == "" {
		return "", fmt.Errorf("origin has no pull request %d (%s not advertised)", n, ref)
	}
	if !g.hasCommit(sha) {
		return "", fmt.Errorf("pull request %d's head %s is not in this clone — fetch it with `git fetch origin pull/%d/head` and run again", n, short(sha), n)
	}
	return sha, nil
}

// short abbreviates a full hash for messages.
func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
