package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// TestBuildExternalMediaNeedsTheFlag: build publishes linked-out media only
// when the flag is typed.
func TestBuildExternalMediaNeedsTheFlag(t *testing.T) {
	root := t.TempDir()
	s, err := core.InitStore(filepath.Join(root, core.DefaultDirName), "Linked")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("KATRA_DIR", s.Dir)
	elsewhere := filepath.Join(root, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(elsewhere, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(s.MediaDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, s.MediaDir()); err != nil {
		t.Skipf("symlink: %v", err)
	}
	for _, allow := range []bool{false, true} {
		out := t.TempDir()
		args := []string{"--out", out}
		if allow {
			args = append(args, "--allow-external-media")
		}
		cmd := buildCmd()
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		_, err := os.Stat(filepath.Join(out, "media", "a.txt"))
		if published := err == nil; published != allow {
			t.Errorf("%v: published = %v", args, published)
		}
	}
}

// TestExternalMediaFlagIsOnEveryServingCommand also checks that the login agent
// passes it only when install was given it.
func TestExternalMediaFlagIsOnEveryServingCommand(t *testing.T) {
	if serveCmd().Flags().Lookup("allow-external-media") == nil ||
		hubServeCmd().Flags().Lookup("allow-external-media") == nil ||
		buildCmd().Flags().Lookup("allow-external-media") == nil {
		t.Error("serve, hub serve and build must all take --allow-external-media")
	}
	t.Setenv("HOME", t.TempDir())
	for _, allow := range []bool{false, true} {
		args := []string{"--dry-run"}
		if allow {
			args = append(args, "--allow-external-media")
		}
		cmd := hubInstallCmd()
		var out strings.Builder
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if got := strings.Contains(out.String(), "<string>--allow-external-media</string>"); got != allow {
			t.Errorf("%v: plist carries the flag = %v:\n%s", args, got, out.String())
		}
	}
}
