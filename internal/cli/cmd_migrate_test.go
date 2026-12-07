package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// TestMigrateNormalizeStatus: open becomes todo only when applied, a node with
// an unreadable value is left alone, and no other status moves.
func TestMigrateNormalizeStatus(t *testing.T) {
	s, err := core.InitStore(filepath.Join(t.TempDir(), core.DefaultDirName), "Statuses")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("KATRA_DIR", s.Dir)
	if err := os.MkdirAll(s.DirForType("task"), 0o755); err != nil {
		t.Fatal(err)
	}
	task := func(name, front string) (string, string) {
		p := filepath.Join(s.DirForType("task"), "2026-12-07-"+name+".md")
		src := "---\ntitle: " + name + "\ndate: \"2026-12-07\"\ntype: task\n" + front + "---\n\nBody.\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p, src
	}
	openPath, openSrc := task("open", "status: open\n")
	oddPath, oddSrc := task("odd", "status: open\nowner: [a, b]\n")
	donePath, doneSrc := task("done", "status: done\n")

	run := func(args ...string) {
		t.Helper()
		cmd := migrateInterimTagsCmd()
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	same := func(when, path, want string) {
		t.Helper()
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%s: %s is\n%s\nwant\n%s", when, filepath.Base(path), b, want)
		}
	}

	run("--normalize-status")
	same("dry run", openPath, openSrc)
	run("--apply") // without --normalize-status no status moves
	same("apply without the flag", openPath, openSrc)

	run("--normalize-status", "--apply")
	same("apply", openPath, strings.Replace(openSrc, "status: open", "status: todo", 1))
	same("apply", oddPath, oddSrc)
	same("apply", donePath, doneSrc)
}
