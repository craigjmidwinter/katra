package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// TestSetupUninstallReversesSetup runs setup then setup --uninstall in a
// throwaway repo with a throwaway registry, and checks that everything setup
// created is gone, that a hook the user added to settings.json survives, and
// that the store is untouched. A second uninstall must be a clean no-op.
func TestSetupUninstallReversesSetup(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v: %s", err, out)
	}
	t.Setenv("KATRA_REGISTRY", filepath.Join(t.TempDir(), "registry.yml"))
	t.Setenv("KATRA_DIR", "")
	t.Setenv("DEVLOG_DIR", "")
	t.Chdir(repo)

	run := func(args ...string) {
		t.Helper()
		cmd := setupCmd()
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("setup %v: %v", args, err)
		}
	}
	run()

	storeDir := filepath.Join(repo, core.DefaultDirName)
	skill := filepath.Join(repo, ".claude", "skills", "katra", "SKILL.md")
	settingsPath := filepath.Join(repo, ".claude", "settings.json")
	postCommit := filepath.Join(repo, ".git", "hooks", "post-commit")
	for _, p := range []string{skill, settingsPath, postCommit} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("setup did not create %s: %v", p, err)
		}
	}

	if reg, err := core.LoadRegistry(); err != nil || len(reg.Projects) != 1 {
		t.Fatalf("setup did not register the store: %v %v", reg, err)
	}

	// A user hook under an event katra also uses, and an unrelated setting.
	var settings map[string]any
	b, _ := os.ReadFile(settingsPath)
	if err := json.Unmarshal(b, &settings); err != nil {
		t.Fatal(err)
	}
	hooks := settings["hooks"].(map[string]any)
	userHook := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "echo mine"}}}
	hooks["Stop"] = append(hooks["Stop"].([]any), userHook)
	settings["model"] = "opus"
	b, _ = json.Marshal(settings)
	if err := os.WriteFile(settingsPath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	run("--uninstall")

	if _, err := os.Stat(filepath.Dir(skill)); !os.IsNotExist(err) {
		t.Errorf("skill dir still present (stat err %v)", err)
	}
	if _, err := os.Stat(postCommit); !os.IsNotExist(err) {
		t.Errorf("post-commit hook still present (stat err %v)", err)
	}
	b, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("settings.json with a user hook was deleted: %v", err)
	}
	if strings.Contains(string(b), "katra") {
		t.Errorf("katra hooks left in settings.json:\n%s", b)
	}
	if !strings.Contains(string(b), "echo mine") || !strings.Contains(string(b), `"model": "opus"`) {
		t.Errorf("user settings lost:\n%s", b)
	}
	reg, err := core.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Projects) != 0 { // the registry is this test's own
		t.Errorf("registry still lists %v", reg.Projects)
	}
	if _, err := os.Stat(filepath.Join(storeDir, core.ConfigFile)); err != nil {
		t.Errorf("uninstall touched the store: %v", err)
	}

	run("--uninstall") // idempotent
}

// TestRemoveKatraHooksLeavesInvalidJSONAlone guards the one case where
// uninstall must refuse rather than rewrite: a settings file it cannot parse.
func TestRemoveKatraHooksLeavesInvalidJSONAlone(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	orig := []byte(`{"hooks": {"Stop": [ katra agent-hook stop`)
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := removeKatraHooks(p); err == nil {
		t.Error("want an error for invalid JSON")
	}
	if b, _ := os.ReadFile(p); string(b) != string(orig) {
		t.Errorf("invalid settings.json was rewritten: %s", b)
	}
}

// TestRemoveKatraHooksKeepsUserHooksThatMentionKatra: only the exact commands
// setup writes are katra's, even inside a group the user added to.
func TestRemoveKatraHooksKeepsUserHooksThatMentionKatra(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	src := `{"hooks":{"Stop":[
		{"hooks":[{"type":"command","command":"~/katra-notes/sync.sh"}]},
		{"hooks":[{"type":"command","command":"katra agent-hook stop"},{"type":"command","command":"katra list"}]},
		{"hooks":[{"type":"command","command":"katra guard"}]}
	]}}`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := removeKatraHooks(p)
	if err != nil || n != 2 {
		t.Fatalf("removeKatraHooks = %d, %v; want 2 hooks removed", n, err)
	}
	b, _ := os.ReadFile(p)
	for _, mine := range []string{"~/katra-notes/sync.sh", "katra list"} {
		if !strings.Contains(string(b), mine) {
			t.Errorf("user hook %q lost:\n%s", mine, b)
		}
	}
	for _, theirs := range []string{"agent-hook stop", "katra guard"} {
		if strings.Contains(string(b), theirs) {
			t.Errorf("katra hook %q kept:\n%s", theirs, b)
		}
	}
}

// TestSetupUninstallChecksBeforeActing: a step that cannot succeed fails the
// run before the steps ahead of it have removed anything.
func TestSetupUninstallChecksBeforeActing(t *testing.T) {
	for name, breakIt := range map[string]func(t *testing.T, repo string){
		"invalid settings.json": func(t *testing.T, repo string) {
			if err := os.WriteFile(filepath.Join(repo, ".claude", "settings.json"), []byte("{"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"unreadable git hook": func(t *testing.T, repo string) {
			p := filepath.Join(repo, ".git", "hooks", "post-commit")
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"invalid registry": func(t *testing.T, _ string) {
			if err := os.WriteFile(os.Getenv("KATRA_REGISTRY"), []byte("projects: {"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
				t.Skipf("git init: %v: %s", err, out)
			}
			t.Setenv("KATRA_REGISTRY", filepath.Join(t.TempDir(), "registry.yml"))
			t.Setenv("KATRA_DIR", "")
			t.Setenv("DEVLOG_DIR", "")
			t.Chdir(repo)
			run := func(args ...string) error {
				cmd := setupCmd()
				cmd.SetArgs(args)
				return cmd.Execute()
			}
			if err := run(); err != nil {
				t.Fatal(err)
			}
			breakIt(t, repo)
			if err := run("--uninstall"); err == nil {
				t.Fatal("want an error")
			}
			if _, err := os.Stat(filepath.Join(repo, ".claude", "skills", "katra", "SKILL.md")); err != nil {
				t.Errorf("the skill was removed before the failing check: %v", err)
			}
		})
	}
}

// TestRemoveKatraHooksDeletesFileLeftEmpty covers a settings.json that only
// ever held katra's hooks: nothing of the user's remains, so the file goes.
func TestRemoveKatraHooksDeletesFileLeftEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := mergeKatraHooks(p, true); err != nil {
		t.Fatal(err)
	}
	n, err := removeKatraHooks(p)
	if err != nil || n != 7 {
		t.Fatalf("removeKatraHooks = %d, %v; want 7 groups removed", n, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("empty settings.json not removed (stat err %v)", err)
	}
}

// TestSetupRefusesInvalidSettings is F1: setup used to ignore the parse error
// and write its hooks over whatever the user had. It must fail, name the file,
// leave it byte for byte and write nothing else, not even a store.
func TestSetupRefusesInvalidSettings(t *testing.T) {
	for name, orig := range map[string]string{"trailing comma": `{"model": "opus",}`, "blank": ""} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
				t.Skipf("git init: %v: %s", err, out)
			}
			t.Setenv("KATRA_REGISTRY", filepath.Join(t.TempDir(), "registry.yml"))
			t.Setenv("KATRA_DIR", "")
			t.Setenv("DEVLOG_DIR", "")
			t.Chdir(repo)

			settingsPath := filepath.Join(repo, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settingsPath, []byte(orig), 0o644); err != nil {
				t.Fatal(err)
			}

			cmd := setupCmd()
			cmd.SetArgs([]string{})
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "settings.json is not valid JSON") {
				t.Errorf("setup = %v, want an error naming the file", err)
			}
			if b, err := os.ReadFile(settingsPath); err != nil || string(b) != orig {
				t.Errorf("settings.json changed: %q, %v", b, err)
			}
			for _, p := range []string{
				filepath.Join(repo, core.DefaultDirName),
				filepath.Join(repo, ".claude", "skills"),
				filepath.Join(repo, ".git", "hooks", "post-commit"),
			} {
				if _, err := os.Stat(p); !os.IsNotExist(err) {
					t.Errorf("setup wrote %s before refusing (stat err %v)", p, err)
				}
			}
		})
	}
}

// setupRepo is a throwaway git repo and registry, with .claude/ ready.
func setupRepo(t *testing.T) (repo, settingsPath string) {
	t.Helper()
	repo = t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v: %s", err, out)
	}
	t.Setenv("KATRA_REGISTRY", filepath.Join(t.TempDir(), "registry.yml"))
	t.Setenv("KATRA_DIR", "")
	t.Setenv("DEVLOG_DIR", "")
	t.Chdir(repo)
	settingsPath = filepath.Join(repo, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo, settingsPath
}

func runSetup() error {
	cmd := setupCmd()
	cmd.SetArgs([]string{})
	return cmd.Execute()
}

func wroteNothing(t *testing.T, repo string) {
	t.Helper()
	for _, p := range []string{
		filepath.Join(repo, core.DefaultDirName),
		filepath.Join(repo, ".claude", "skills"),
		filepath.Join(repo, ".git", "hooks", "post-commit"),
	} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("setup wrote %s before refusing (stat err %v)", p, err)
		}
	}
}

// TestSetupRefusesDanglingSettingsLink is H1.
func TestSetupRefusesDanglingSettingsLink(t *testing.T) {
	repo, settingsPath := setupRepo(t)
	if err := os.Symlink(filepath.Join(repo, "gone.json"), settingsPath); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if err := runSetup(); err == nil {
		t.Error("want an error")
	}
	wroteNothing(t, repo)
}

// TestSetupAcceptsNullSettings is G1: a literal null once panicked.
func TestSetupAcceptsNullSettings(t *testing.T) {
	_, settingsPath := setupRepo(t)
	if err := os.WriteFile(settingsPath, []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runSetup(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(settingsPath); !strings.Contains(string(b), hookStop) {
		t.Errorf("hooks not written:\n%s", b)
	}
}

// TestSetupRefusesWrongHookShapes is G2 and G3: valid JSON that setup would
// have to replace is refused like invalid JSON, naming the file once.
func TestSetupRefusesWrongHookShapes(t *testing.T) {
	for _, src := range []string{`{"hooks": []}`, `{"hooks": "x"}`, `{"hooks": {"Stop": {}}}`, `{"hooks": {"Mine": 1}}`} {
		t.Run(src, func(t *testing.T) {
			repo, settingsPath := setupRepo(t)
			if err := os.WriteFile(settingsPath, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			err := runSetup()
			if err == nil {
				t.Fatal("want an error")
			}
			if n := strings.Count(err.Error(), "settings.json"); n != 1 {
				t.Errorf("the error names settings.json %d times: %v", n, err)
			}
			if b, _ := os.ReadFile(settingsPath); string(b) != src {
				t.Errorf("settings.json changed: %s", b)
			}
			wroteNothing(t, repo)
		})
	}
}
