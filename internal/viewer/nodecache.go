package viewer

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/craigjmidwinter/katra/internal/core"
)

// nodeCache keeps each store's parsed nodes, per type, between hub requests.
// Every hub page used to re-parse every project's corpus on every request,
// which at fleet scale (15 projects × ~100 nodes) costs hundreds of
// milliseconds a page, and the board, roadmap, log and API each do it again.
//
// A cached list is reused only while its directory fingerprint still matches:
// the name, size and mtime of every .md file ListNodes would read. Checking
// that is a ReadDir plus one stat a file, far cheaper than parsing YAML, and it
// keeps the cache exact rather than time-based. A TTL would be wrong here: the
// watcher reloads open tabs the moment a file changes, and a tab that reloads
// into a stale cache would show the old page and then never be told again.
//
// It lives for the hub process, keyed by store directory, so it survives the
// registry refresh that rebuilds the project list every few seconds. Its size
// is bounded by the registered stores; a store dropped from the registry
// leaves one stale key, which is negligible next to re-parsing.
type nodeCache struct {
	mu sync.Mutex
	m  map[nodeCacheKey]nodeCacheEntry
}

type nodeCacheKey struct{ dir, kind string }

type nodeCacheEntry struct {
	fingerprint uint64
	nodes       []core.Entry
}

var hubNodes = &nodeCache{m: map[nodeCacheKey]nodeCacheEntry{}}

// list returns s.ListNodes(kind), parsing only when the type's directory has
// changed since the last call. Callers get their own copy of the slice, so
// one handler sorting or appending cannot disturb another.
//
// The entries themselves are read-only. The copy is shallow: the slices and
// maps inside each core.Entry are shared with the cache and with concurrent
// requests, so a handler that needs to change one must copy it first.
func (c *nodeCache) list(s *core.Store, kind string) ([]core.Entry, error) {
	dir := s.DirForType(kind)
	fp, err := dirFingerprint(dir)
	if err != nil {
		return s.ListNodes(kind) // let ListNodes report it, uncached
	}
	key := nodeCacheKey{dir, kind}

	c.mu.Lock()
	hit, ok := c.m[key]
	c.mu.Unlock()
	if ok && hit.fingerprint == fp {
		return append([]core.Entry(nil), hit.nodes...), nil
	}

	nodes, err := s.ListNodes(kind)
	if err != nil {
		return nodes, err // a parse error is not cached: the next request retries
	}
	// The fingerprint was taken before parsing, so a write that lands during
	// the parse leaves the stored fingerprint behind the directory and the
	// next request re-parses. Stale is never cached as fresh.
	c.mu.Lock()
	c.m[key] = nodeCacheEntry{fingerprint: fp, nodes: nodes}
	c.mu.Unlock()
	return append([]core.Entry(nil), nodes...), nil
}

// dirFingerprint hashes what ListNodes depends on in dir: each .md file's
// name, size and modification time, following symlinks the way ParseEntry's
// read does. A missing directory is a valid, empty fingerprint.
func dirFingerprint(dir string) (uint64, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	var lines []string
	for _, de := range ents {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".md") {
			continue
		}
		fi, err := os.Stat(filepath.Join(dir, de.Name()))
		if err != nil {
			return 0, err
		}
		lines = append(lines, fmt.Sprintf("%s\x00%d\x00%d", de.Name(), fi.Size(), fi.ModTime().UnixNano()))
	}
	sort.Strings(lines)
	h := fnv.New64a()
	for _, l := range lines {
		_, _ = h.Write([]byte(l))
		_, _ = h.Write([]byte{'\n'})
	}
	// Distinguish an empty directory from a missing one.
	return h.Sum64() | 1, nil
}
