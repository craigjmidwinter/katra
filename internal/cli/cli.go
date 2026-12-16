// Package cli wires the katra subcommands. Every command is a thin shell over
// internal/core (and internal/viewer); the same operations are also exposed
// over MCP, so the logic stays in core, not here.
package cli

import (
	"fmt"
	"os"

	"github.com/craigjmidwinter/katra/internal/core"
	"github.com/spf13/cobra"
)

// Execute runs the katra CLI. version is stamped at link time by the release
// build (see the Makefile and .goreleaser.yml); a plain `go build` or
// `go install` leaves it "dev", which is why bug reports ask for a commit.
func Execute(version string) {
	root := &cobra.Command{
		Use:           "katra",
		Short:         "A committed, rich-component dev log you write as you build",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		initCmd(),
		newCmd(),
		appendCmd(),
		checkpointCmd(),
		stampCmd(),
		captureCmd(),
		compareCmd(),
		listCmd(),
		serveCmd(),
		buildCmd(),
		hookCmd(),
		doctorCmd(),
		checkCmd(),
		guardCmd(),
		setupCmd(),
		hubCmd(),
		taskCmd(),
		epicCmd(),
		decideCmd(),
		articleCmd(),
		memoryCmd(),
		reconcileCmd(),
		migrateCmd(),
		agentHookCmd(),
		primerCmd(),
	)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// resolveStore finds the katra for the current directory (or $KATRA_DIR,
// falling back to the legacy $DEVLOG_DIR).
func resolveStore() (*core.Store, error) {
	if env := core.EnvDir(); env != "" {
		return core.FindStore(env)
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return core.FindStore(wd)
}
