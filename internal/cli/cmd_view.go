package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/craigjmidwinter/katra/internal/viewer"
	"github.com/spf13/cobra"
)

func listCmd() *cobra.Command {
	var draftsOnly, asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List entries (newest first)",
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := resolveStore()
			if err != nil {
				return err
			}
			entries, err := s.List()
			if err != nil {
				return err
			}
			if asJSON {
				type row struct {
					Slug   string   `json:"slug"`
					Title  string   `json:"title"`
					Date   string   `json:"date"`
					Time   string   `json:"time,omitempty"`
					Draft  bool     `json:"draft"`
					Hashes []string `json:"hashes,omitempty"`
					Tags   []string `json:"tags,omitempty"`
				}
				var rows []row
				for _, e := range entries {
					if draftsOnly && !e.IsDraft() {
						continue
					}
					rows = append(rows, row{e.Slug, e.FM.Title, e.FM.Date, e.FM.Time, e.IsDraft(), e.AllHashes(), e.FM.Tags})
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(rows)
			}
			for _, e := range entries {
				if draftsOnly && !e.IsDraft() {
					continue
				}
				marker := "  "
				if e.IsDraft() {
					marker = "● "
				}
				stat := ""
				if e.FM.Stat != nil {
					stat = fmt.Sprintf("  (+%d −%d)", e.FM.Stat.A, e.FM.Stat.D)
				}
				hash := "draft"
				if h := e.AllHashes(); len(h) > 0 {
					hash = fmt.Sprintf("%v", h)
				}
				when := e.FM.Date
				if e.FM.Time != "" {
					when += " " + e.FM.Time
				}
				fmt.Printf("%s%-19s  %-46s  %s%s\n", marker, when, truncate(e.FM.Title, 46), hash, stat)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&draftsOnly, "drafts", false, "only show unstamped drafts")
	cmd.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	return cmd
}

func serveCmd() *cobra.Command {
	var port int
	var externalMedia, lan bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the live, auto-reloading dev log (this machine only; --lan for the network)",
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := resolveStore()
			if err != nil {
				return err
			}
			s.AllowExternalMedia = externalMedia
			return viewer.Serve(s, port, lan)
		},
	}
	cmd.Flags().IntVar(&port, "port", 8080, "port to serve on")
	cmd.Flags().BoolVar(&externalMedia, externalMediaFlag, false, externalMediaUsage)
	cmd.Flags().BoolVar(&lan, "lan", false, lanUsage)
	return cmd
}

func buildCmd() *cobra.Command {
	var out string
	var all, externalMedia bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Build a static site (index.html + data.json + media)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if all {
				projects, err := hubProjects()
				if err != nil {
					return err
				}
				if len(projects) == 0 {
					return fmt.Errorf("no katras registered — run `katra init` in a repo first")
				}
				allowExternalMedia(projects, externalMedia)
				if err := viewer.BuildHub(projects, out); err != nil {
					return err
				}
				fmt.Printf("✓ built aggregate site for %d project(s) → %s\n", len(projects), rel(mustWd(), out))
				return nil
			}
			s, err := resolveStore()
			if err != nil {
				return err
			}
			s.AllowExternalMedia = externalMedia
			if err := viewer.Build(s, out); err != nil {
				return err
			}
			fmt.Printf("✓ built static dev log → %s\n", rel(mustWd(), out))
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "dist", "output directory")
	cmd.Flags().BoolVar(&all, "all", false, "build one aggregate site of every registered katra")
	cmd.Flags().BoolVar(&externalMedia, externalMediaFlag, false, externalMediaUsage+" (with --all, in every registered katra)")
	return cmd
}

const lanUsage = "listen on all network interfaces, with no authentication (default: this machine only)"

const (
	externalMediaFlag  = "allow-external-media"
	externalMediaUsage = "use a media/ that links outside its katra directory"
)

// allowExternalMedia applies the flag to every project of a hub or an
// aggregate build.
func allowExternalMedia(projects []viewer.HubProject, allow bool) {
	for _, p := range projects {
		p.Store.AllowExternalMedia = allow
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
