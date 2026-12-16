package primer

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// gitRunner runs git at the repository root. Every git call in the package
// goes through run, so pathspecs are always repo-root-relative and the few
// config keys that would change the shape of what we parse are pinned in one
// place.
type gitRunner struct {
	root string
}

// errNoGit is what a missing git executable reports, named so the CLI can say
// "install git" rather than "not a repository".
var errNoGit = errors.New("git not found on PATH — install git")

// run executes git with args and returns raw stdout. stdin, when non-empty, is
// fed to the process; otherwise stdin is empty, so a git that wanted input
// (it should not) gets EOF instead of hanging.
func (g gitRunner) run(stdin string, args ...string) (string, error) {
	// core.quotePath=false keeps non-ASCII paths readable in patch headers;
	// -z output, used for every path list, is never quoted either way.
	full := append([]string{"-c", "core.quotePath=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = g.root
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errNoGit
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return stdout.String(), &gitError{args: args, code: ee.ExitCode(), stderr: strings.TrimSpace(stderr.String())}
		}
		return "", err
	}
	return stdout.String(), nil
}

// line runs git and returns stdout trimmed of surrounding whitespace.
func (g gitRunner) line(args ...string) (string, error) {
	out, err := g.run("", args...)
	return strings.TrimSpace(out), err
}

// gitError is a git command that ran and exited non-zero.
type gitError struct {
	args   []string
	code   int
	stderr string
}

func (e *gitError) Error() string {
	if e.stderr == "" {
		return fmt.Sprintf("git %s: exit status %d", strings.Join(e.args, " "), e.code)
	}
	return fmt.Sprintf("git %s: %s", strings.Join(e.args, " "), e.stderr)
}

// exitCode reports the exit code of a gitError, or -1 for any other error.
func exitCode(err error) int {
	var ge *gitError
	if errors.As(err, &ge) {
		return ge.code
	}
	return -1
}

// RepoRoot returns the top of the git working tree that holds dir.
func RepoRoot(dir string) (string, error) {
	root, err := gitRunner{root: dir}.line("rev-parse", "--show-toplevel")
	if err != nil {
		if errors.Is(err, errNoGit) {
			return "", err
		}
		return "", fmt.Errorf("not inside a git repository — run katra primer from a clone: %w", err)
	}
	return root, nil
}

// commitOf resolves rev to a full commit hash, or reports that it names no
// commit. A rev that begins with "-" is refused outright: git would read it as
// an option, and no branch can be called that.
func (g gitRunner) commitOf(rev string) (string, error) {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return "", fmt.Errorf("%q is not a revision", rev)
	}
	sha, err := g.line("rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil || sha == "" {
		return "", fmt.Errorf("%q names no commit in this repository — check the spelling, or fetch it first", rev)
	}
	return sha, nil
}

// hasCommit reports whether sha is a commit present in the local object store.
func (g gitRunner) hasCommit(sha string) bool {
	_, err := g.run("", "cat-file", "-e", sha+"^{commit}")
	return err == nil
}

// mergeBase returns the best common ancestor of a and b.
func (g gitRunner) mergeBase(a, b string) (string, error) {
	sha, err := g.line("merge-base", a, b)
	if err != nil || sha == "" {
		return "", fmt.Errorf("%s and %s share no history, so there is no merge base to measure from — pass an explicit <base>..<head>", a, b)
	}
	return sha, nil
}

// Commit is one commit in the range.
type Commit struct {
	Hash    string // full
	Short   string // abbreviated, as git abbreviates it here
	Subject string
	Body    string
	Merge   bool
}

// commits lists base..head oldest first.
func (g gitRunner) commits(base, head string) ([]Commit, error) {
	out, err := g.run("", "log", "--reverse", "--no-color", "--no-show-signature",
		"--format=%H%x1f%h%x1f%P%x1f%s%x1f%b%x1e", base+".."+head)
	if err != nil {
		return nil, err
	}
	var cs []Commit
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.TrimLeft(rec, "\n")
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, "\x1f", 5)
		if len(f) < 5 {
			continue
		}
		cs = append(cs, Commit{
			Hash:    f[0],
			Short:   f[1],
			Merge:   len(strings.Fields(f[2])) > 1,
			Subject: strings.TrimSpace(f[3]),
			Body:    strings.TrimSpace(f[4]),
		})
	}
	return cs, nil
}

// FileChange is one path the range touches.
type FileChange struct {
	Path    string // repo-relative, slash-separated
	Status  string // A, M, D or T, as git's raw diff gives it
	OldMode string
	NewMode string
	Added   int
	Deleted int
	Binary  bool

	// Excluded, when set, is why this file never enters the context: it is
	// listed by path and nothing of its content is read.
	Excluded string
}

// fileChanges lists every path base..head touches, with modes and line counts.
// Renames are reported as a delete and an add: it keeps every path a reviewer
// might search for in the list, and keeps the parsers simple.
func (g gitRunner) fileChanges(base, head string) ([]FileChange, error) {
	raw, err := g.run("", "diff", "--raw", "-z", "--no-renames", "--no-ext-diff", base, head)
	if err != nil {
		return nil, err
	}
	var files []FileChange
	index := map[string]int{}
	fields := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		meta, path := fields[i], fields[i+1]
		if !strings.HasPrefix(meta, ":") {
			// Out of step: raw -z output alternates meta and path, so a field
			// that is not meta means the parse can no longer be trusted.
			return nil, fmt.Errorf("unexpected git diff --raw output near %q", meta)
		}
		m := strings.Fields(strings.TrimPrefix(meta, ":"))
		if len(m) < 5 {
			continue
		}
		index[path] = len(files)
		files = append(files, FileChange{
			Path:    path,
			OldMode: m[0],
			NewMode: m[1],
			Status:  m[4][:1],
		})
	}
	num, err := g.run("", "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", base, head)
	if err != nil {
		return nil, err
	}
	for _, rec := range strings.Split(num, "\x00") {
		f := strings.SplitN(rec, "\t", 3)
		if len(f) < 3 {
			continue
		}
		i, ok := index[f[2]]
		if !ok {
			continue
		}
		if f[0] == "-" || f[1] == "-" {
			files[i].Binary = true
			continue
		}
		files[i].Added, _ = strconv.Atoi(f[0])
		files[i].Deleted, _ = strconv.Atoi(f[1])
	}
	return files, nil
}

// ignored returns the subset of paths that the repository's ignore rules
// match, tracked or not. Exit status 1 is git's "none of them", not a failure.
func (g gitRunner) ignored(paths []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(paths) == 0 {
		return out, nil
	}
	res, err := g.run(strings.Join(paths, "\x00")+"\x00", "check-ignore", "--no-index", "-z", "--stdin")
	if err != nil && exitCode(err) != 1 {
		return nil, err
	}
	for _, p := range strings.Split(res, "\x00") {
		if p != "" {
			out[p] = true
		}
	}
	return out, nil
}

// patch returns the unified diff of base..head, leaving out the given paths
// entirely: git never reads them for us, so their content cannot leak into
// anything built from the patch.
func (g gitRunner) patch(base, head string, leaveOut []string) (string, error) {
	args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames",
		"-U3", "--src-prefix=a/", "--dst-prefix=b/", base, head}
	if len(leaveOut) > 0 {
		args = append(args, "--", ".")
		for _, p := range leaveOut {
			args = append(args, ":(exclude,literal)"+p)
		}
	}
	return g.run("", args...)
}

// blobs reads several "<rev>:<path>" objects in one git process. A missing
// object is simply absent from the result.
func (g gitRunner) blobs(specs []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	if len(specs) == 0 {
		return out, nil
	}
	raw, err := g.run(strings.Join(specs, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	b := []byte(raw)
	for _, spec := range specs {
		nl := bytes.IndexByte(b, '\n')
		if nl < 0 {
			break
		}
		header := string(b[:nl])
		b = b[nl+1:]
		// "<sha> <type> <size>" for a found object; "<spec> missing" (or
		// "ambiguous") otherwise, with no content following. The spec may
		// hold spaces, so the suffix is checked before the fields are split.
		if strings.HasSuffix(header, " missing") || strings.HasSuffix(header, " ambiguous") {
			continue
		}
		f := strings.Fields(header)
		if len(f) != 3 {
			break
		}
		size, err := strconv.Atoi(f[2])
		if err != nil || size > len(b) {
			break
		}
		if f[1] == "blob" {
			out[spec] = b[:size]
		}
		b = b[size:]
		if len(b) > 0 && b[0] == '\n' {
			b = b[1:]
		}
	}
	return out, nil
}

// goFilesIn lists the .go files directly inside dir at rev ("." is the root).
func (g gitRunner) goFilesIn(rev, dir string) ([]string, error) {
	args := []string{"ls-tree", "-z", rev}
	if dir != "." {
		args = append(args, "--", dir+"/")
	}
	out, err := g.run("", args...)
	if err != nil {
		// A package that does not exist at rev has no files there.
		return nil, nil
	}
	var files []string
	for _, rec := range strings.Split(out, "\x00") {
		tab := strings.IndexByte(rec, '\t')
		if tab < 0 {
			continue
		}
		meta, path := strings.Fields(rec[:tab]), rec[tab+1:]
		if len(meta) < 2 || meta[1] != "blob" || !strings.HasSuffix(path, ".go") {
			continue
		}
		files = append(files, path)
	}
	return files, nil
}
