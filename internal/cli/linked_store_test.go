package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// TestHubSkipsARegisteredLinkedKatra: registering the link is not a way round
// the refusal.
func TestHubSkipsARegisteredLinkedKatra(t *testing.T) {
	base := t.TempDir()
	if _, err := core.InitStore(filepath.Join(base, "other", "katra"), "Theirs"); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(base, "clone", "katra")
	if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../other/katra", linked); err != nil {
		t.Skipf("symlink: %v", err)
	}
	t.Setenv("KATRA_REGISTRY", filepath.Join(t.TempDir(), "registry.yml"))
	if err := core.Register(linked); err != nil {
		t.Fatal(err)
	}
	projects, err := hubProjects()
	if err != nil || len(projects) != 0 {
		t.Errorf("hubProjects = %d, %v; want none", len(projects), err)
	}
}

// TestDoctorDoesNotCheckMediaOutside: the file is there, and doctor says only
// that it did not look.
func TestDoctorDoesNotCheckMediaOutside(t *testing.T) {
	base := t.TempDir()
	s, err := core.InitStore(filepath.Join(base, "repo", "katra"), "D")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "there.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NewNode("entry", core.Frontmatter{Title: "ref"}, "![x](media/../../../there.png)\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KATRA_DIR", s.Dir)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	cmd := doctorCmd()
	cmd.SetArgs([]string{})
	err = cmd.Execute()
	_ = w.Close()
	out := <-done
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "outside the repository") {
		t.Errorf("doctor did not report the ref as outside:\n%s", out)
	}
}
