package primer

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// networkImport reports an import that can open a connection. net/url only
// parses strings, so it is allowed; everything else under net is not.
func networkImport(path string) bool {
	if path == "net/url" {
		return false
	}
	return path == "net" || strings.HasPrefix(path, "net/") || path == "crypto/tls"
}

// TestPrimerImportsNoNetwork holds the promise that katra stays model-free
// and makes no network calls: the primer package, and every package of this
// module it imports, directly or not, imports no HTTP client and no socket
// package. Test files are not part of the binary and are not checked.
//
// Packages outside the module are not walked; adding a dependency already
// needs a stated reason (AGENTS.md), and that review is where a networked
// one would be caught.
func TestPrimerImportsNoNetwork(t *testing.T) {
	root, module := moduleRoot(t)
	offenders := networkImportsFrom(t, root, module, "internal/primer")
	if len(offenders) > 0 {
		t.Fatalf("the primer must make no network calls, but its import graph reaches:\n  %s", strings.Join(offenders, "\n  "))
	}
}

// TestNoNetworkCheckCatchesAnImport proves the check above can fail: a
// package that imports net/http, planted in a temporary module, is caught.
func TestNoNetworkCheckCatchesAnImport(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":           "module example.com/probe\n\ngo 1.22\n",
		"a/a.go":           "package a\n\nimport \"example.com/probe/b\"\n\nvar _ = b.X\n",
		"b/b.go":           "package b\n\nimport _ \"net/http\"\n\nconst X = 1\n",
		"b/b_test.go":      "package b\n\nimport _ \"net\"\n",
		"c/c.go":           "package c\n\nimport _ \"net/url\"\n",
		"c/unrelated.json": "{}",
	})
	got := networkImportsFrom(t, root, "example.com/probe", "a")
	if len(got) != 1 || !strings.Contains(got[0], "net/http") || !strings.Contains(got[0], "b/b.go") {
		t.Fatalf("want exactly the net/http import in b/b.go, got %v", got)
	}
	if got := networkImportsFrom(t, root, "example.com/probe", "c"); len(got) != 0 {
		t.Fatalf("net/url is not a network client, got %v", got)
	}
}

var moduleLineRe = regexp.MustCompile(`(?m)^module\s+(\S+)`)

// moduleRoot finds go.mod above the test's working directory (the package
// directory, under go test) and returns its directory and module path.
func moduleRoot(t *testing.T) (string, string) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			m := moduleLineRe.FindSubmatch(b)
			if m == nil {
				t.Fatalf("%s/go.mod names no module", dir)
			}
			return dir, string(m[1])
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test directory")
		}
		dir = parent
	}
}

// networkImportsFrom walks the in-module import graph from start (a
// directory relative to root) and returns "file: import" for each network
// import found in a non-test Go file, sorted.
func networkImportsFrom(t *testing.T, root, module, start string) []string {
	t.Helper()
	seen := map[string]bool{}
	var offenders []string
	queue := []string{filepath.ToSlash(start)}
	for len(queue) > 0 {
		pkg := queue[0]
		queue = queue[1:]
		if seen[pkg] {
			continue
		}
		seen[pkg] = true
		ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(pkg)))
		if err != nil {
			t.Fatalf("package %s: %v", pkg, err)
		}
		for _, de := range ents {
			name := de.Name()
			if de.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file := filepath.Join(root, filepath.FromSlash(pkg), name)
			af, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", file, err)
			}
			for _, im := range af.Imports {
				p, err := strconv.Unquote(im.Path.Value)
				if err != nil {
					t.Fatalf("%s: import %s: %v", file, im.Path.Value, err)
				}
				if networkImport(p) {
					offenders = append(offenders, pkg+"/"+name+": "+p)
				}
				if rest, ok := strings.CutPrefix(p, module+"/"); ok {
					queue = append(queue, rest)
				}
			}
		}
	}
	sort.Strings(offenders)
	return offenders
}
