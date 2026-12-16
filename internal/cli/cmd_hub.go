package cli

import (
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/craigjmidwinter/katra/internal/core"
	"github.com/craigjmidwinter/katra/internal/viewer"
	"github.com/spf13/cobra"
)

const hubLaunchLabel = "com.katra.hub"

// hubCmd groups cross-project ("hub") commands: list every registered katra and
// serve them all from one URL.
func hubCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hub",
		Short: "Work across every registered katra",
	}
	cmd.AddCommand(hubListCmd(), hubServeCmd(), hubScanCmd(), hubInstallCmd(), hubUninstallCmd())
	return cmd
}

func hubScanCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "scan [root...]",
		Short: "Find and register every katra under the given roots (default: cwd)",
		RunE: func(cmd *cobra.Command, args []string) error {
			roots := args
			if len(roots) == 0 {
				wd, _ := os.Getwd()
				roots = []string{wd}
			}
			r, err := core.LoadRegistry()
			if err != nil {
				return err
			}
			skip := map[string]bool{"node_modules": true, ".venv": true, "Library": true, ".git": true, "vendor": true, "dist": true, "PackageCache": true}
			added := 0
			for _, root := range roots {
				_ = filepath.Walk(root, func(path string, fi os.FileInfo, err error) error {
					if err != nil || !fi.IsDir() {
						return nil
					}
					if skip[fi.Name()] {
						return filepath.SkipDir
					}
					if fi.Name() == core.DefaultDirName || fi.Name() == core.LegacyDirName {
						if isStore(path) {
							if r.Add(path) {
								added++
								fmt.Printf("  + %s\n", path)
							}
							return filepath.SkipDir
						}
					}
					return nil
				})
			}
			if added > 0 {
				if err := r.Save(); err != nil {
					return err
				}
			}
			fmt.Printf("✓ %d newly registered (%d total)\n", added, len(r.Projects))
			return nil
		},
	}
}

// isStore reports whether dir looks like a katra store (config.yml + entries/).
func isStore(dir string) bool {
	if fi, err := os.Stat(filepath.Join(dir, "config.yml")); err != nil || fi.IsDir() {
		return false
	}
	fi, err := os.Stat(filepath.Join(dir, "entries"))
	return err == nil && fi.IsDir()
}

// hubPlistPath is the launchd agent file location.
func hubPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", hubLaunchLabel+".plist"), nil
}

// hubPlist renders the launchd agent plist that keeps `katra hub serve` running.
// The paths are escaped as XML text: a home directory or install path holding
// '&' or '<' would otherwise produce a plist launchd refuses to load.
// flags are the further arguments the agent passes to `hub serve`.
func hubPlist(binary string, port int, logPath string, flags ...string) string {
	extra := ""
	for _, f := range flags {
		extra += "\n    <string>" + html.EscapeString(f) + "</string>"
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>hub</string>
    <string>serve</string>
    <string>--port</string>
    <string>%d</string>%s
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, hubLaunchLabel, html.EscapeString(binary), port, extra, html.EscapeString(logPath), html.EscapeString(logPath))
}

func hubInstallCmd() *cobra.Command {
	var port int
	var dryRun, externalMedia, lan bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install a launchd agent so the hub runs at login (macOS)",
		Long: "Install a launchd agent so the hub runs at login (macOS).\n\n" +
			"--dry-run prints the plist, its path, the log path and the launchctl\n" +
			"commands, and changes nothing. It works on any OS, so the agent can be\n" +
			"reviewed before it is installed on a Mac.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" && !dryRun {
				return fmt.Errorf("hub install is only supported on macOS — `katra hub install --dry-run` previews it on any OS")
			}
			var flags []string
			if lan {
				flags = append(flags, "--lan")
			}
			if externalMedia {
				flags = append(flags, "--"+externalMediaFlag)
			}
			plan, err := planHubInstall(port, flags...)
			if err != nil {
				return err
			}
			if dryRun {
				plan.preview(cmd.OutOrStdout())
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(plan.plistPath), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(plan.plistPath, []byte(plan.plist), 0o644); err != nil {
				return err
			}
			// Reload cleanly: unload any existing, then load.
			_ = exec.Command("launchctl", "unload", plan.plistPath).Run()
			if out, err := exec.Command("launchctl", "load", "-w", plan.plistPath).CombinedOutput(); err != nil {
				return fmt.Errorf("launchctl load: %v: %s", err, out)
			}
			fmt.Printf("✓ hub agent installed → %s\n", plan.plistPath)
			fmt.Printf("  serving on http://127.0.0.1:%d/ at login; logs at %s\n", port, plan.logPath)
			if lan {
				fmt.Printf("  warning: --lan, no authentication — anyone on the network can read the hub.\n")
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&port, "port", 4200, "port the agent serves on")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what install would write and run, and change nothing")
	cmd.Flags().BoolVar(&externalMedia, externalMediaFlag, false, "have the agent "+externalMediaUsage+", in every registered katra")
	cmd.Flags().BoolVar(&lan, "lan", false, "have the agent "+lanUsage)
	return cmd
}

// hubInstallPlan is everything `katra hub install` touches, computed before
// anything is written so --dry-run and the real install cannot disagree.
type hubInstallPlan struct {
	binary, plistPath, logPath, plist string
	port                              int
	flags                             []string
}

func planHubInstall(port int, flags ...string) (hubInstallPlan, error) {
	bin, err := os.Executable()
	if err != nil {
		return hubInstallPlan{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return hubInstallPlan{}, err
	}
	plistPath, err := hubPlistPath()
	if err != nil {
		return hubInstallPlan{}, err
	}
	logPath := filepath.Join(home, "Library", "Logs", "katra-hub.log")
	return hubInstallPlan{
		binary: bin, plistPath: plistPath, logPath: logPath, port: port, flags: flags,
		plist: hubPlist(bin, port, logPath, flags...),
	}, nil
}

// preview prints the plan in the order install carries it out.
func (p hubInstallPlan) preview(w io.Writer) {
	note := "(new file)"
	if _, err := os.Stat(p.plistPath); err == nil {
		note = "(exists; would be replaced)"
	}
	// A preview to the terminal: a failed write has nowhere better to be
	// reported than the terminal it failed on, and nothing depends on it.
	_, _ = fmt.Fprintf(w, "dry run: nothing written, nothing loaded\n\n")
	_, _ = fmt.Fprintf(w, "would write   %s %s\n", p.plistPath, note)
	_, _ = fmt.Fprintf(w, "would run     launchctl unload %s\n", p.plistPath)
	_, _ = fmt.Fprintf(w, "would run     launchctl load -w %s\n", p.plistPath)
	extra := ""
	for _, f := range p.flags {
		extra += " " + f
	}
	_, _ = fmt.Fprintf(w, "agent runs    %s hub serve --port %d%s (at login, kept alive)\n", p.binary, p.port, extra)
	_, _ = fmt.Fprintf(w, "logs to       %s\n\n", p.logPath)
	_, _ = fmt.Fprintf(w, "plist:\n%s", p.plist)
}

func hubUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the hub launchd agent (macOS)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" {
				return fmt.Errorf("hub uninstall is only supported on macOS")
			}
			plistPath, err := hubPlistPath()
			if err != nil {
				return err
			}
			_ = exec.Command("launchctl", "unload", plistPath).Run()
			if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
				return err
			}
			fmt.Printf("✓ hub agent removed\n")
			return nil
		},
	}
}

// hubProjects builds the served project list from the global registry, pruning
// missing stores and assigning each a stable, unique URL id.
func hubProjects() ([]viewer.HubProject, error) {
	r, err := core.LoadRegistry()
	if err != nil {
		return nil, err
	}
	if len(r.Prune()) > 0 {
		_ = r.Save()
	}
	used := map[string]bool{}
	var projects []viewer.HubProject
	for _, dir := range r.Projects {
		s, err := core.FindStore(dir)
		if err != nil {
			// The hub reloads every few seconds: say it once.
			if errors.Is(err, core.ErrLinkedStore) {
				if _, seen := refusedStores.LoadOrStore(dir, true); !seen {
					fmt.Fprintf(os.Stderr, "katra: not served: %v\n", err)
				}
			}
			continue
		}
		projects = append(projects, viewer.HubProject{ID: projectID(dir, used), Store: s})
	}
	return projects, nil
}

// refusedStores holds the registered katras already reported as refused.
var refusedStores sync.Map

// projectID derives a stable URL slug from a store dir: the repo name (the dir
// holding the katra/), de-duplicated with a numeric suffix on collision.
func projectID(storeDir string, used map[string]bool) string {
	base := filepath.Base(storeDir)
	if base == core.DefaultDirName || base == core.LegacyDirName {
		base = filepath.Base(filepath.Dir(storeDir))
	}
	id := core.Slugify(base)
	if id == "" {
		id = "katra"
	}
	orig := id
	for n := 2; used[id]; n++ {
		id = fmt.Sprintf("%s-%d", orig, n)
	}
	used[id] = true
	return id
}

func hubServeCmd() *cobra.Command {
	var port int
	var externalMedia, lan bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve every registered katra from one URL (this machine only; --lan for the network)",
		RunE: func(cmd *cobra.Command, args []string) error {
			projects, err := hubProjects()
			if err != nil {
				return err
			}
			if len(projects) == 0 {
				return fmt.Errorf("no katras registered — run `katra init` in a repo first")
			}
			// Pass the loader, not the snapshot: the hub re-reads the registry
			// while it runs so katras created later show up on their own.
			load := func() ([]viewer.HubProject, error) {
				projects, err := hubProjects()
				allowExternalMedia(projects, externalMedia)
				return projects, err
			}
			return viewer.ServeHub(load, port, lan)
		},
	}
	cmd.Flags().IntVar(&port, "port", 4200, "port to serve on")
	cmd.Flags().BoolVar(&externalMedia, externalMediaFlag, false, externalMediaUsage+", in every registered katra")
	cmd.Flags().BoolVar(&lan, "lan", false, lanUsage)
	return cmd
}

func hubListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all registered katra projects",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := core.LoadRegistry()
			if err != nil {
				return err
			}
			if stale := r.Prune(); len(stale) > 0 {
				for _, p := range stale {
					fmt.Printf("  (dropped missing: %s)\n", p)
				}
				_ = r.Save()
			}
			if len(r.Projects) == 0 {
				fmt.Println("No katras registered yet — `katra init` registers one.")
				return nil
			}
			for _, dir := range r.Projects {
				s, err := core.FindStore(dir)
				if err != nil {
					fmt.Printf("%-28s %s  (unreadable: %v)\n", "?", dir, err)
					continue
				}
				entries, _ := s.ListNodes("entry")
				tasks, _ := s.ListNodes("task")
				var drafts, doing int
				for _, e := range entries {
					if e.IsDraft() {
						drafts++
					}
				}
				for _, t := range tasks {
					if t.FM.Status == "doing" {
						doing++
					}
				}
				fmt.Printf("%-28s %s  (%d entries, %d drafts, %d doing)\n",
					truncate(s.Config.Title, 28), dir, len(entries), drafts, doing)
			}
			return nil
		},
	}
}
