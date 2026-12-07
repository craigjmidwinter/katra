package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// git carries symlinks, so a cloned katra can ship a node, a type directory or
// config.yml that is really a link to any file on the host. Reading it would
// parse, render and publish that file. These are the checks every read of a
// store file goes through.

// IsOrHolds reports whether dir is p or one of p's parents. It compares the
// files themselves, so another spelling of a name on a case-insensitive disk
// does not get past it. p must have no symlinks left in it.
func IsOrHolds(dir, p string) bool {
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for {
		if got, err := os.Stat(p); err == nil && os.SameFile(want, got) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}

// resolveStorePath follows path's links. A path that does not exist yet resolves
// as its nearest existing parent does, which is where it would be created. ok is
// false for a link that leads nowhere.
func resolveStorePath(path string) (resolved string, ok bool) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return resolved, true
		}
		if _, lerr := os.Lstat(path); !os.IsNotExist(lerr) {
			return "", false
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", false
		}
		path = parent
	}
}

// inKatra reports whether path stays inside the katra directory once its links
// are followed. The private state files are held to this.
func (s *Store) inKatra(path string) bool {
	if s.absent() {
		return true
	}
	resolved, ok := resolveStorePath(path)
	return ok && IsOrHolds(s.Dir, resolved)
}

// readable reports whether a node, a type directory or config.yml may be read:
// inside the katra, and not a way into .state/, which is private.
func (s *Store) readable(path string) bool {
	if s.absent() {
		return true
	}
	resolved, ok := resolveStorePath(path)
	return ok && IsOrHolds(s.Dir, resolved) && !IsOrHolds(s.StateDir(), resolved)
}

// absent reports whether there is no katra directory at all, so there is no
// link to follow and the read itself reports what is missing.
func (s *Store) absent() bool {
	_, err := os.Lstat(s.Dir)
	return os.IsNotExist(err)
}

// ErrLinkedStore refuses a katra directory that is a link to somewhere else,
// such as another project's katra next door.
var ErrLinkedStore = errors.New("this katra directory is a link that leads outside the directory holding it — use the real directory, or set KATRA_DIR to it")

// linkedAway reports whether dir is a symlink leading anywhere but below the
// directory that holds it. Every other check judges paths against the katra
// directory, so the directory itself has to be where it appears to be.
func linkedAway(dir string) bool {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	if fi, err := os.Lstat(dir); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return false
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return true
	}
	holder := filepath.Dir(dir)
	return !IsOrHolds(holder, resolved) || IsOrHolds(resolved, mustResolve(holder))
}

func mustResolve(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return p
}

// followInside follows ref from root one step at a time and returns where it
// leads. inside is false as soon as a step would leave root, and nothing out
// there is looked at: not even whether it exists, which would otherwise be
// something a katra could be written to find out about its host.
func followInside(root, ref string) (path string, inside bool) {
	if filepath.IsAbs(ref) || filepath.VolumeName(ref) != "" || strings.HasPrefix(ref, "/") {
		return "", false
	}
	base := mustResolve(filepath.Clean(root))
	split := func(p string) []string {
		return strings.FieldsFunc(filepath.FromSlash(p), func(r rune) bool { return r == filepath.Separator })
	}
	cur, todo := base, split(ref)
	for links := 0; len(todo) > 0; {
		part := todo[0]
		todo = todo[1:]
		switch part {
		case ".":
			continue
		case "..":
			if cur == base {
				return "", false
			}
			cur = filepath.Dir(cur) // cur has no links in it
			continue
		}
		next := filepath.Join(cur, part)
		fi, err := os.Lstat(next)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			cur = next
			continue
		}
		target, err := os.Readlink(next)
		if links++; err != nil || links > 40 {
			return "", false
		}
		if filepath.IsAbs(target) {
			// Taken as text, not cleaned: "a/.." means something else when a
			// is itself a link.
			rest, ok := "", false
			for _, r := range []string{base, filepath.Clean(root)} {
				if target == r {
					rest, ok = "", true
					break
				}
				if after, found := strings.CutPrefix(target, r+string(filepath.Separator)); found {
					rest, ok = after, true
					break
				}
			}
			if !ok {
				return "", false
			}
			cur, target = base, rest
		}
		todo = append(split(target), todo...)
	}
	return cur, true
}

// RefFollower returns a function that follows a reference written relative to
// the katra directory, such as media/x.png. The boundary is the repository, or
// the katra without one. It is found once, because that runs git.
func (s *Store) RefFollower() func(ref string) (path string, inside bool) {
	root, prefix := s.Dir, ""
	if repo, err := s.RepoRoot(); err == nil {
		r := mustResolve(repo)
		if rel, err := filepath.Rel(r, mustResolve(s.Dir)); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			root, prefix = r, filepath.ToSlash(rel)+"/"
		}
	}
	return func(ref string) (string, bool) { return followInside(root, prefix+ref) }
}

// warned remembers what has been reported, because the servers read the store
// on every request.
var warned sync.Map

// warnSkipped says once that path was not read. It names the path inside the
// katra and nothing about where the link leads.
func (s *Store) warnSkipped(path string) {
	name := s.storeName(path)
	if _, seen := warned.LoadOrStore(s.Dir+"\x00"+name, true); seen {
		return
	}
	fmt.Fprintf(os.Stderr, "katra: skipped %s: a link that leads out of the katra directory, into .state/ or nowhere\n", name)
}

// linkRefused is the error for a write that would have gone through such a link.
func (s *Store) linkRefused(path string) error {
	return fmt.Errorf("%s is a link that leads out of the katra directory or nowhere — remove the link and run this again", s.storeName(path))
}

func (s *Store) storeName(path string) string {
	rel, err := filepath.Rel(s.Dir, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	return filepath.ToSlash(rel)
}
