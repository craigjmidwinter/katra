package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHubPlist(t *testing.T) {
	p := hubPlist("/usr/local/bin/katra", 4200, "/tmp/katra-hub.log", false)
	for _, want := range []string{
		"<string>com.katra.hub</string>",
		"<string>/usr/local/bin/katra</string>",
		"<string>hub</string>",
		"<string>serve</string>",
		"<string>4200</string>",
		"<string>/tmp/katra-hub.log</string>",
		"<key>RunAtLoad</key><true/>",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("plist missing %q\n%s", want, p)
		}
	}
}

// TestHubPlistEscapesPaths guards the plist against a path holding XML
// metacharacters, which would otherwise make launchd refuse the agent.
func TestHubPlistEscapesPaths(t *testing.T) {
	p := hubPlist("/Users/a&b/bin/katra", 4200, "/Users/a&b/<log>", false)
	if strings.Contains(p, "a&b") || strings.Contains(p, "<log>") {
		t.Errorf("plist carries raw XML metacharacters:\n%s", p)
	}
	if !strings.Contains(p, "<string>/Users/a&amp;b/bin/katra</string>") {
		t.Errorf("binary path not escaped as XML text:\n%s", p)
	}
}

// TestHubInstallDryRunWritesNothing runs `hub install --dry-run` against a
// throwaway HOME: it must print the plist and its path on any OS and leave
// LaunchAgents untouched.
func TestHubInstallDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cmd := hubInstallCmd()
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--dry-run", "--port", "4321"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	got := out.String()
	plistPath := filepath.Join(home, "Library", "LaunchAgents", hubLaunchLabel+".plist")
	for _, want := range []string{
		"dry run: nothing written",
		"would write   " + plistPath + " (new file)",
		"launchctl load -w " + plistPath,
		"<string>4321</string>",
		filepath.Join(home, "Library", "Logs", "katra-hub.log"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("dry-run output missing %q:\n%s", want, got)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "Library")); !os.IsNotExist(err) {
		t.Errorf("dry run created %s (stat err %v)", filepath.Join(home, "Library"), err)
	}
}

// TestHubAgentIsLoopbackUnlessAsked: the plist carries --lan only when install
// was given it.
func TestHubAgentIsLoopbackUnlessAsked(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, lan := range []bool{false, true} {
		args := []string{"--dry-run"}
		if lan {
			args = append(args, "--lan")
		}
		cmd := hubInstallCmd()
		var out strings.Builder
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if got := strings.Contains(out.String(), "<string>--lan</string>"); got != lan {
			t.Errorf("%v: plist carries --lan = %v:\n%s", args, got, out.String())
		}
	}
}
