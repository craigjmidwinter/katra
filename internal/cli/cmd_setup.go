package cli

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/craigjmidwinter/katra/internal/core"
	"github.com/spf13/cobra"
)

//go:embed embed/SKILL.md
var katraSkill string

// Hook command strings written into .claude/settings.json. Setup and uninstall
// recognise their own entries by these exact strings. Every hook
// routes through the single `katra agent-hook <event>` adapter (fail-open).
const (
	hookSessionStart = `katra agent-hook session-start`
	hookTurnStart    = `katra agent-hook turn-start`
	hookPostTool     = `katra agent-hook post-tool`
	hookStop         = `katra agent-hook stop`
	hookPreCompact   = `katra agent-hook snapshot --event pre-compact`
	hookSessionEnd   = `katra agent-hook snapshot --event session-end`
	// hookPreCommit is the coverage gate: a PreToolUse(Bash) check that blocks a
	// `git commit` whose staged code has no reconciliation receipt.
	hookPreCommit = `katra agent-hook pre-commit`
)

// katraHookCommands is every command any version of setup has written. A hook
// is katra's only if its command is one of these: a user's own hook may well
// mention katra. Keep a retired command here, so that upgrading replaces it.
var katraHookCommands = map[string]bool{
	hookSessionStart: true,
	hookTurnStart:    true,
	hookPostTool:     true,
	hookStop:         true,
	hookPreCompact:   true,
	hookSessionEnd:   true,
	hookPreCommit:    true,

	`echo '📓 katra — log work as you go: katra new "…"; the hub board/log shows everything.'`:                       true,
	`katra check --quiet 2>/dev/null || echo '📓 katra — staged changes but no active draft. Log it: katra new "…"'`: true,
	`katra guard`: true,
}

func setupCmd() *cobra.Command {
	var noGate, uninstall bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Install Katra's Claude Code integration plus portable Git auto-stamp",
		Long: "Install Katra's Claude Code integration plus portable Git auto-stamp.\n\n" +
			"--uninstall reverses it: the skill, katra's hooks in .claude/settings.json,\n" +
			"the git post-commit block and the hub registry entry. It never touches\n" +
			"the katra/ store, which is your log.",
		RunE: func(cmd *cobra.Command, args []string) error {
			wd, _ := os.Getwd()
			if uninstall {
				return setupUninstall(wd)
			}

			s, err := resolveStore()

			// A settings.json that does not parse stops setup before it writes
			// anything, a new store included.
			where := gitToplevel(wd)
			if where == "" {
				where = wd
			}
			if err == nil {
				where = filepath.Dir(s.Dir)
				if r, rerr := s.RepoRoot(); rerr == nil {
					where = r
				}
			}
			if _, _, serr := readSettings(filepath.Join(where, ".claude", "settings.json")); serr != nil {
				return serr
			}

			// 1. Ensure a store exists.
			if err != nil {
				base := wd
				if root := gitToplevel(wd); root != "" {
					base = root
				}
				dir := filepath.Join(base, core.DefaultDirName)
				title := titleCase(filepath.Base(base))
				s, err = core.InitStore(dir, title)
				if err != nil {
					return fmt.Errorf("init store: %w", err)
				}
				fmt.Printf("✓ created katra store → %s\n", rel(wd, dir))
			} else {
				fmt.Printf("✓ katra store → %s\n", rel(wd, s.Dir))
			}

			root := filepath.Dir(s.Dir) // repo dir containing the store
			if r, err := s.RepoRoot(); err == nil {
				root = r
			}

			// 2. Install the skill.
			skillPath := filepath.Join(root, ".claude", "skills", "katra", "SKILL.md")
			if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(skillPath, []byte(katraSkill), 0o644); err != nil {
				return err
			}
			fmt.Printf("✓ skill → %s\n", rel(wd, skillPath))

			// 3. Merge Claude Code hooks into .claude/settings.json.
			settingsPath := filepath.Join(root, ".claude", "settings.json")
			if err := mergeKatraHooks(settingsPath, !noGate); err != nil {
				return err
			}
			gate := "with commit gate"
			if noGate {
				gate = "no commit gate"
			}
			fmt.Printf("✓ hooks → %s (session nudges + %s)\n", rel(wd, settingsPath), gate)

			// 4. Git post-commit auto-stamp hook.
			if p, err := s.InstallHook(); err != nil {
				fmt.Printf("  (git hook not installed: %v)\n", err)
			} else {
				fmt.Printf("✓ git post-commit auto-stamp → %s\n", rel(wd, p))
			}

			// 5. Register with the hub.
			if err := core.Register(s.Dir); err == nil {
				fmt.Printf("✓ registered with the katra hub\n")
			}

			fmt.Printf("\nDone. Restart this session (or start a new one) to pick up the skill + hooks.\n")
			return nil
		},
	}
	cmd.Flags().BoolVar(&noGate, "no-gate", false, "install session nudges but not the blocking commit gate")
	cmd.Flags().BoolVar(&uninstall, "uninstall", false, "remove everything setup installed, keeping the katra/ store")
	return cmd
}

// mergeKatraHooks idempotently writes katra's hooks into a Claude Code
// settings.json, preserving any other settings and replacing only katra's own
// prior entries (identified by their exact commands).
func mergeKatraHooks(path string, gate bool) error {
	settings, _, err := readSettings(path)
	if err != nil {
		return err
	}
	if settings == nil { // no file, or a literal null
		settings = map[string]any{}
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}

	// mine builds a single hook-group entry with our command.
	group := func(command string, matcher string) map[string]any {
		g := map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": command}},
		}
		if matcher != "" {
			g["matcher"] = matcher
		}
		return g
	}
	// groupAsync is like group but marks the hook async (non-blocking) — used for
	// the SessionEnd memory snapshot, which must never delay session teardown.
	groupAsync := func(command string, matcher string) map[string]any {
		g := map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": command, "async": true}},
		}
		if matcher != "" {
			g["matcher"] = matcher
		}
		return g
	}
	// setEvent drops any existing katra hooks for an event, then appends ours.
	setEvent := func(event string, mine map[string]any) {
		existing, _ := hooks[event].([]any)
		kept, _ := withoutKatraHooks(existing)
		hooks[event] = append(kept, mine)
	}

	setEvent("SessionStart", group(hookSessionStart, ""))
	setEvent("UserPromptSubmit", group(hookTurnStart, ""))
	setEvent("PostToolUse", group(hookPostTool, "Edit|Write"))
	setEvent("Stop", group(hookStop, ""))
	setEvent("PreCompact", group(hookPreCompact, ""))
	setEvent("SessionEnd", groupAsync(hookSessionEnd, ""))
	if gate {
		setEvent("PreToolUse", group(hookPreCommit, "Bash"))
	} else if existing, ok := hooks["PreToolUse"].([]any); ok {
		// drop any prior katra gate, keep other PreToolUse hooks
		kept, _ := withoutKatraHooks(existing)
		if len(kept) == 0 {
			delete(hooks, "PreToolUse")
		} else {
			hooks["PreToolUse"] = kept
		}
	}

	settings["hooks"] = hooks
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(out, '\n'))
}

// withoutKatraHooks returns a copy of an event's hook groups with katra's own
// hooks taken out, and how many it took. A group is dropped only when that
// leaves it empty, so a user's hook sharing a group with katra's survives.
func withoutKatraHooks(groups []any) (kept []any, removed int) {
	for _, e := range groups {
		g, ok := e.(map[string]any)
		if !ok {
			kept = append(kept, e)
			continue
		}
		list, _ := g["hooks"].([]any)
		var others []any
		for _, h := range list {
			hm, _ := h.(map[string]any)
			if c, _ := hm["command"].(string); katraHookCommands[c] {
				removed++
			} else {
				others = append(others, h)
			}
		}
		if len(others) == len(list) {
			kept = append(kept, e)
		} else if len(others) > 0 {
			trimmed := map[string]any{}
			for k, v := range g {
				trimmed[k] = v
			}
			trimmed["hooks"] = others
			kept = append(kept, trimmed)
		}
	}
	return kept, removed
}

// writeFileAtomic replaces path by writing beside it and renaming over it, so
// an interrupted run leaves the old file or the new one, never half of one. A
// symlinked path is followed, so the link survives, and an existing file keeps
// its mode. A dangling symlink is an error and nothing is written: replacing it
// would break the user's link, and writing through it would create a file
// somewhere they may not expect.
func writeFileAtomic(path string, data []byte) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return fmt.Errorf("%s is a symlink that does not resolve, nothing written — fix or remove the link: %w", path, err)
		}
		path = target
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".katra-settings-*")
	if err != nil {
		return err
	}
	// A no-op once renamed; if it fails the stray temp file is harmless.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close() // the write error is the one worth returning
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// checkUninstall looks at everything uninstall is about to change, so that a
// problem stops the run before anything has been removed.
func checkUninstall(s *core.Store, skillPath, settingsPath string, inGit bool) error {
	var errs []error
	if _, err := os.Lstat(skillPath); err != nil && !os.IsNotExist(err) {
		errs = append(errs, fmt.Errorf("skill: %w", err))
	}
	if _, _, err := readSettings(settingsPath); err != nil {
		errs = append(errs, err)
	}
	if inGit {
		if err := s.CheckHook(); err != nil {
			errs = append(errs, fmt.Errorf("git hook: %w", err))
		}
	}
	if _, err := core.LoadRegistry(); err != nil {
		errs = append(errs, fmt.Errorf("hub registry: %w", err))
	}
	return errors.Join(errs...)
}

// hasGitDir reports whether dir or a parent holds .git. It asks the filesystem
// rather than git, so a repository that git refuses to read still counts, and
// its hook failure is reported instead of skipped.
func hasGitDir(dir string) bool {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// readSettings parses a Claude Code settings.json. found is false, with no
// error, when there is no file. A dangling symlink, text that is not JSON and
// hooks of a shape setup would have to replace are all errors naming the path.
func readSettings(path string) (settings map[string]any, found bool, err error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// A link that leads nowhere reads as missing, but writing would fail.
		if fi, lerr := os.Lstat(path); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return nil, true, fmt.Errorf("%s is a symlink that does not resolve — fix or remove the link", path)
		}
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(b, &settings); err != nil {
		// Neither setup nor uninstall may clobber a file it cannot read.
		return nil, true, fmt.Errorf("%s is not valid JSON, left unchanged — fix it by hand and run this again: %w", path, err)
	}
	if err := checkHookShape(settings); err != nil {
		return nil, true, fmt.Errorf("%s: %w, left unchanged — fix it by hand and run this again", path, err)
	}
	return settings, true, nil
}

// checkHookShape refuses a "hooks" value that is not an object of arrays. A
// null, or no value at all, holds nothing and is fine.
func checkHookShape(settings map[string]any) error {
	v := settings["hooks"]
	if v == nil {
		return nil
	}
	hooks, ok := v.(map[string]any)
	if !ok {
		return errors.New(`"hooks" is not an object`)
	}
	for event, list := range hooks {
		if _, ok := list.([]any); !ok && list != nil {
			return fmt.Errorf("hooks.%s is not a list", event)
		}
	}
	return nil
}

// setupUninstall reverses setup in the repo that holds the current store. It
// removes only what setup writes and leaves the store alone: uninstalling the
// automation is not abandoning the log. Each step is reported, including the
// ones that found nothing, so a second run is a harmless no-op. Everything is
// checked before anything is removed, and any failed step makes the run fail.
func setupUninstall(wd string) error {
	s, err := resolveStore()
	if err != nil {
		return fmt.Errorf("no katra store found — run `katra setup --uninstall` inside the repo setup ran in, or set KATRA_DIR: %w", err)
	}
	root := filepath.Dir(s.Dir)
	if r, err := s.RepoRoot(); err == nil {
		root = r
	}

	skillPath := filepath.Join(root, ".claude", "skills", "katra", "SKILL.md")
	settingsPath := filepath.Join(root, ".claude", "settings.json")
	inGit := hasGitDir(s.Dir)
	if err := checkUninstall(s, skillPath, settingsPath, inGit); err != nil {
		return fmt.Errorf("nothing was uninstalled; fix this and run it again: %w", err)
	}

	// The checks cannot foresee every failed write, so a step that fails does
	// not stop the ones after it.
	var errs []error

	// 1. The skill. Only its own file and, if that leaves it empty, its
	// directory: anything else a user put there stays.
	switch err := os.Remove(skillPath); {
	case err == nil:
		_ = os.Remove(filepath.Dir(skillPath)) // fails, harmlessly, when not empty
		fmt.Printf("✓ removed skill → %s\n", rel(wd, skillPath))
	case os.IsNotExist(err):
		fmt.Printf("· no skill at %s\n", rel(wd, skillPath))
	default:
		errs = append(errs, fmt.Errorf("remove skill: %w", err))
	}

	// 2. katra's hooks in .claude/settings.json.
	switch n, err := removeKatraHooks(settingsPath); {
	case err != nil:
		errs = append(errs, err)
	case n == 0:
		fmt.Printf("· no katra hooks in %s\n", rel(wd, settingsPath))
	default:
		fmt.Printf("✓ removed %d katra hook entries → %s\n", n, rel(wd, settingsPath))
	}

	// 3. The git post-commit auto-stamp block.
	if !inGit {
		fmt.Printf("· not a git repository, no post-commit hook\n")
	} else if p, err := s.UninstallHook(); err != nil {
		errs = append(errs, fmt.Errorf("git hook: %w", err))
	} else {
		fmt.Printf("✓ git post-commit auto-stamp cleared → %s\n", rel(wd, p))
	}

	// 4. The hub registry entry.
	if removed, err := core.Unregister(s.Dir); err != nil {
		errs = append(errs, fmt.Errorf("hub registry: %w", err))
	} else if removed {
		fmt.Printf("✓ removed from the katra hub registry\n")
	} else {
		fmt.Printf("· not in the katra hub registry\n")
	}

	if len(errs) > 0 {
		return fmt.Errorf("uninstall is incomplete: %w", errors.Join(errs...))
	}

	fmt.Printf("\nKept %s — it is your log. `katra setup` reinstalls everything above.\n", rel(wd, s.Dir))
	fmt.Printf("The hub launchd agent is machine-wide, not per repo: `katra hub uninstall` removes it.\n")
	return nil
}

// removeKatraHooks deletes katra's hooks from a Claude Code settings.json,
// keeping everything else, and reports how many it removed. Event keys and the
// hooks object are dropped once empty; the file itself is deleted only when
// nothing at all is left in it. A missing file is zero.
func removeKatraHooks(path string) (int, error) {
	settings, found, err := readSettings(path)
	if err != nil || !found {
		return 0, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	removed := 0
	for event, v := range hooks {
		list, ok := v.([]any)
		if !ok {
			continue
		}
		kept, n := withoutKatraHooks(list)
		if n == 0 {
			continue
		}
		removed += n
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}
	if removed == 0 {
		return 0, nil
	}
	if len(hooks) == 0 {
		delete(settings, "hooks")
	}
	if len(settings) == 0 {
		return removed, os.Remove(path)
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return 0, err
	}
	return removed, writeFileAtomic(path, append(out, '\n'))
}
