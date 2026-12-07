package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/craigjmidwinter/katra/internal/core"
	"github.com/spf13/cobra"
)

// visualOffenders caps how many zero-visual entries doctor names; the count is
// the finding, the list is just enough to start on.
const visualOffenders = 5

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check the katra for problems (dangling media, parse errors, stale epics)",
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := resolveStore()
			if err != nil {
				return err
			}
			fmt.Printf("katra: %s\n", s.Dir)
			problems := 0

			entries, err := s.List()
			if err != nil {
				return err
			}
			drafts := 0
			follow := s.RefFollower()
			var blind []core.Entry // published entries carrying no visual
			for _, e := range entries {
				if e.IsDraft() {
					drafts++
				} else if !core.HasVisual(e) {
					blind = append(blind, e)
				}
				if _, err := core.RenderMarkdown(e.Body); err != nil {
					fmt.Printf("  ✗ %s: render error: %v\n", e.Slug, err)
					problems++
				}
				for _, ref := range core.MediaRefs(e.Body) {
					p, inside := follow(ref)
					if !inside {
						fmt.Printf("  ⚠ %s: media %s is outside the repository — not checked\n", e.Slug, ref)
						continue
					}
					if _, err := os.Stat(p); err != nil {
						fmt.Printf("  ✗ %s: missing media %s\n", e.Slug, ref)
						problems++
					}
				}
			}
			fmt.Printf("  %d entries (%d drafts)\n", len(entries), drafts)
			if drafts > 1 {
				fmt.Printf("  ⚠ %d drafts open — `katra stamp` targets the newest\n", drafts)
			}

			// Zero-visual entries are a habit problem, not a broken file: a
			// warning with names, never an error.
			if published := len(entries) - drafts; published > 0 && len(blind) > 0 {
				fmt.Printf("  ⚠ no visual in %d of %d published entries (%d%% coverage)\n",
					len(blind), published, (published-len(blind))*100/published)
				for i, e := range blind {
					if i >= visualOffenders {
						fmt.Printf("      … and %d more\n", len(blind)-visualOffenders)
						break
					}
					fmt.Printf("      %s  %s\n", e.FM.Date, e.Slug)
				}
			}

			// Epic status is a cache the viewer no longer trusts; report the
			// drift so `katra epic rollup --write` has something to act on.
			if nodes, err := s.ListNodes(); err == nil {
				for _, d := range core.EpicStatusDrift(nodes) {
					fmt.Printf("  ⚠ epic %s: stored %s, its tasks say %s — `katra epic rollup --write`\n",
						d.Slug, orUnset(d.Stored), d.Computed)
				}
			}

			// Ownership and blocking. Every finding is a warning: the format
			// promises that odd values degrade, so a katra written by another
			// tool must still pass doctor. Writers are where values are refused.
			if nodes, err := s.ListNodes(); err == nil {
				for _, n := range nodes {
					for _, verr := range core.ValidateNode(n) {
						fmt.Printf("  ⚠ %s: %v\n", n.Slug, verr)
					}
				}
				for _, p := range core.BlockerProblems(nodes) {
					fmt.Printf("  ⚠ %s: %s\n", p.Slug, p.Message)
				}
				// A katra that has not adopted owners gets no owner noise: the
				// gap list appears once requireOwner is set, or once any node
				// carries an owner.
				if gaps := core.OwnerGaps(nodes); len(gaps) > 0 && (s.Config.RequireOwner || anyOwner(nodes)) {
					fmt.Printf("  ⚠ %d open task(s)/epic(s) with no owner\n", len(gaps))
					for i, n := range gaps {
						if i >= visualOffenders {
							fmt.Printf("      … and %d more\n", len(gaps)-visualOffenders)
							break
						}
						fmt.Printf("      %s  %s\n", n.Kind(), n.Slug)
					}
				}
			}

			// `katra task spec` writes a dangling ref regardless (the spec may land
			// in the same change), so doctor is where it actually gets reported.
			if nodes, err := s.ListNodes(); err == nil {
				root, _ := s.RepoRoot()
				for _, n := range nodes {
					if n.Kind() != "task" || n.FM.Spec == "" {
						continue
					}
					switch kind, _ := core.ResolveSpec(nodes, root, n.FM.Spec); kind {
					case "":
						fmt.Printf("  ⚠ %s: spec %q resolves to neither a node nor a file\n", n.Slug, n.FM.Spec)
					case "outside":
						fmt.Printf("  ⚠ %s: spec %q is outside the repository — not checked\n", n.Slug, n.FM.Spec)
					}
				}
			}

			used := map[string]bool{}
			for _, e := range entries {
				for _, ref := range core.MediaRefs(e.Body) {
					used[strings.TrimPrefix(ref, "media/")] = true
				}
				if e.FM.Cover != "" {
					used[strings.TrimPrefix(e.FM.Cover, "media/")] = true
				}
			}
			// A media/ that leaves the repository is not listed either.
			var mfiles []os.DirEntry
			if dir, inside := follow("media"); inside {
				mfiles, _ = os.ReadDir(dir)
			}
			if mfiles != nil {
				orphans := 0
				for _, mf := range mfiles {
					if !mf.IsDir() && !used[mf.Name()] {
						orphans++
					}
				}
				if orphans > 0 {
					fmt.Printf("  ⚠ %d unreferenced file(s) in media/\n", orphans)
				}
			}

			if _, err := s.RepoRoot(); err != nil {
				if core.IsGitNotFound(err) {
					fmt.Printf("  ⚠ git not found on PATH — install git to enable stamping/hook\n")
				} else {
					fmt.Printf("  ⚠ not a git repo — stamping/hook unavailable\n")
				}
			}

			if problems == 0 {
				fmt.Printf("✓ no problems\n")
			} else {
				fmt.Printf("✗ %d problem(s)\n", problems)
				os.Exit(1)
			}
			return nil
		},
	}
}

// anyOwner reports whether any node in the katra names an owner.
func anyOwner(nodes []core.Entry) bool {
	for _, n := range nodes {
		if strings.TrimSpace(n.FM.Owner) != "" {
			return true
		}
	}
	return false
}

// orUnset labels an empty status readably in doctor output.
func orUnset(s string) string {
	if s == "" {
		return "(unset)"
	}
	return s
}
