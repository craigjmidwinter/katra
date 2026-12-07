package core

import (
	"fmt"
	"os"
	"path/filepath"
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
