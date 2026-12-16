package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/craigjmidwinter/katra/internal/core"
	"github.com/craigjmidwinter/katra/internal/primer"
	"github.com/spf13/cobra"
)

// primerCmd writes a reviewer's primer for a range: by default a draft of type
// primer in this repository's katra, committed with the branch so it travels
// with the pull request.
func primerCmd() *cobra.Command {
	var toStdout bool
	var out string
	var pr, maxSnippets, maxLines int
	cmd := &cobra.Command{
		Use:   "primer [<base>..<head> | <branch>]",
		Short: "Write a reviewer's primer for a change: what, why, how it is built, where to look",
		Long: `Write a primer for a range of commits: one document a reviewer reads before
the diff. It links the katra records behind the change, lists the components
it touches, picks the code snippets worth opening, and flags the risky files.

With no argument the range is the current branch from its merge base with
main. --pr <n> reads refs/pull/<n>/head, locally or through git ls-remote; it
calls no API. katra writes no prose itself: the summary and the architecture
are left as a scaffold, marked "(summary not written)", for a writer to fill.

Binary files, files ignored by git, and files that look secret (.env*, *.pem,
*.key, id_*, *secret*, *credential*) are listed by path and never read.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if toStdout && out != "" {
				return fmt.Errorf("--stdout and --out both say where the primer goes — pick one")
			}
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			// A repository without a katra can still have a primer, just not
			// as a draft: it goes to stdout or a file, with no records linked.
			s, err := resolveStore()
			switch {
			case err == nil:
			case errors.Is(err, core.ErrNoStore) && (toStdout || out != ""):
				s = nil
			case errors.Is(err, core.ErrNoStore):
				return fmt.Errorf("no katra here to hold the draft — pass --stdout or --out FILE, or run `katra init`")
			default:
				return err
			}
			p, err := primer.Build(primer.Options{
				Spec:            spec,
				PR:              pr,
				MaxSnippets:     maxSnippets,
				MaxSnippetLines: maxLines,
				Store:           s,
				Dir:             mustWd(),
			})
			if err != nil {
				return err
			}
			switch {
			case toStdout:
				_, err := fmt.Fprint(cmd.OutOrStdout(), p.Markdown(primer.RenderOptions{LinkDir: p.RepoRoot, Title: true}))
				return err
			case out != "":
				if err := primer.WriteFile(out, p); err != nil {
					return err
				}
				w := &errWriter{w: cmd.OutOrStdout()}
				w.printf("✓ primer written: %s\n", out)
				return w.err
			}
			res, err := primer.Save(s, p)
			if err != nil {
				return err
			}
			verb := "updated"
			if res.Created {
				verb = "created"
			}
			w := &errWriter{w: cmd.OutOrStdout()}
			w.printf("✓ primer %s: %s\n", verb, rel(mustWd(), res.Entry.Path))
			w.printf("  range: %s  (%d commits, %d files)\n", p.Range.Spelling, len(p.Commits), p.Stat.F)
			for _, k := range res.Kept {
				w.printf("  kept the written %q section — delete its text to regenerate it\n", k)
			}
			w.printf("  commit it with the branch so it travels with the pull request\n")
			return w.err
		},
	}
	cmd.Flags().IntVar(&pr, "pr", 0, "describe pull request <n> (refs/pull/<n>/head; no API call)")
	cmd.Flags().BoolVar(&toStdout, "stdout", false, "print the markdown instead of writing a draft (for a PR description)")
	cmd.Flags().StringVar(&out, "out", "", "write the markdown to FILE instead of a draft")
	cmd.Flags().IntVar(&maxSnippets, "max-snippets", primer.DefaultMaxSnippets, "most code snippets to include")
	cmd.Flags().IntVar(&maxLines, "max-snippet-lines", primer.DefaultMaxSnippetLines, "most lines in one snippet")
	return cmd
}

// errWriter keeps the first write error and skips every write after it, so
// a run of report lines is checked once, at the end, instead of line by line.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) printf(format string, a ...any) {
	if e.err == nil {
		_, e.err = fmt.Fprintf(e.w, format, a...)
	}
}
