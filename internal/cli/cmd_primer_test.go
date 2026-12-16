package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPrimerCommand runs the real binary on a branch: --stdout prints the
// primer and returns with stdin held open (it runs from hooks and CI, like
// every other command), the default writes a draft, and --stdout with --out
// is refused with a next step.
func TestPrimerCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary; skipped under -short")
	}
	bin := buildKatra(t)
	dir := katraRepo(t, bin)
	for _, args := range [][]string{
		{"checkout", "-q", "-b", "feature"},
		{"add", "-A"},
		{"commit", "-q", "-m", "Add the katra"},
	} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\n// Run starts it.\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "main.go"}, {"commit", "-q", "-m", "Add Run"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	out, err := runWithOpenStdin(t, bin, dir, "primer", "--stdout")
	if err != nil {
		t.Fatalf("katra primer --stdout: %v\n%s", err, out)
	}
	for _, want := range []string{"# Primer: ", "## The change", "`Run` — `main.go:4`", "## What this primer is not"} {
		if !strings.Contains(out, want) {
			t.Errorf("--stdout output lacks %q:\n%s", want, out)
		}
	}

	out, err = runWithOpenStdin(t, bin, dir, "primer")
	if err != nil || !strings.Contains(out, "✓ primer created") {
		t.Fatalf("katra primer: %v\n%s", err, out)
	}
	out, err = runWithOpenStdin(t, bin, dir, "primer")
	if err != nil || !strings.Contains(out, "✓ primer updated") {
		t.Fatalf("a re-run should update the draft: %v\n%s", err, out)
	}

	out, err = runWithOpenStdin(t, bin, dir, "primer", "--stdout", "--out", "p.md")
	if err == nil || !strings.Contains(out, "pick one") {
		t.Errorf("--stdout with --out should be refused: %v\n%s", err, out)
	}
}
