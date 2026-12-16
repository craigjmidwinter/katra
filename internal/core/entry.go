package core

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DraftPlaceholder is the body `katra new` writes so a freshly created draft
// isn't an empty file staring back at you. It is a prompt, not content: every
// writer treats a body that is only this as "no body yet", and the first
// AppendBody overwrites it rather than appending below it.
const DraftPlaceholder = "Start writing here."

// DraftPlaceholderBody is DraftPlaceholder as a complete entry body.
const DraftPlaceholderBody = DraftPlaceholder + "\n"

// IsDraftPlaceholder reports whether a body is still just the new-draft prompt.
func IsDraftPlaceholder(body string) bool {
	return strings.TrimSpace(body) == DraftPlaceholder
}

// IsUnwrittenBody reports whether a body carries no writing yet — either empty
// or still just the prompt. IsDraftPlaceholder answers the narrow question ("is
// this exactly the prompt"); this is the question a gate asks, because a draft
// nobody has typed into is not a record of anything.
func IsUnwrittenBody(body string) bool {
	return strings.TrimSpace(body) == "" || IsDraftPlaceholder(body)
}

// Stat is a commit diffstat: files changed, lines added, lines deleted.
type Stat struct {
	F int `yaml:"f" json:"f"`
	A int `yaml:"a" json:"a"`
	D int `yaml:"d" json:"d"`
}

// Add accumulates another stat (used when chaptering several commits).
func (s *Stat) Add(o Stat) {
	s.F += o.F
	s.A += o.A
	s.D += o.D
}

// Frontmatter is the YAML block at the top of every entry file.
type Frontmatter struct {
	Title    string   `yaml:"title"`
	Date     string   `yaml:"date"`
	Time     string   `yaml:"time,omitempty"` // HH:MM:SS, orders same-day entries
	Tags     []string `yaml:"tags,omitempty"`
	Hash     string   `yaml:"hash,omitempty"`
	Hashes   []string `yaml:"hashes,omitempty"`
	Stat     *Stat    `yaml:"stat,omitempty"`
	Summary  string   `yaml:"summary,omitempty"`
	Cover    string   `yaml:"cover,omitempty"`
	Featured bool     `yaml:"featured,omitempty"` // lands in the "Deep Dives" zone
	Pinned   bool     `yaml:"pinned,omitempty"`

	// Node-model fields (Katra). Empty Type means "entry" for back-compat.
	Type         string     `yaml:"type,omitempty"`          // "" or "entry" = entry; else task|epic|decision|article
	Status       string     `yaml:"status,omitempty"`        // task: todo|specced|doing|done|cut ; epic: planned|active|done|cut ; decision: proposed|accepted|superseded|deprecated
	Spec         string     `yaml:"spec,omitempty"`          // task -> spec artifact ref: a node slug in the katra, else a path relative to the repo root
	Effort       string     `yaml:"effort,omitempty"`        // XS|S|M|L|XL (see Efforts)
	Horizon      string     `yaml:"horizon,omitempty"`       // now|next|later
	Owner        string     `yaml:"owner,omitempty"`         // task/epic -> who answers for it; opaque, katra never resolves it (not the author: git knows that)
	BlockedBy    StringList `yaml:"blocked_by,omitempty"`    // task/epic -> what it waits on: node slugs, or free text for an outside blocker
	Epic         string     `yaml:"epic,omitempty"`          // task -> parent epic slug
	Entry        string     `yaml:"entry,omitempty"`         // task/decision -> the entry slug that recorded/occasioned it
	Closes       []string   `yaml:"closes,omitempty"`        // entry -> task slug(s) it completes; consumed at stamp time
	Advances     []string   `yaml:"advances,omitempty"`      // entry -> task slug(s) it moves forward (todo -> doing); a declared edge, not a wikilink suggestion
	Supersedes   []string   `yaml:"supersedes,omitempty"`    // decision chain
	SupersededBy []string   `yaml:"superseded-by,omitempty"` // mirror of supersedes

	// Primer fields (type: primer, written by `katra primer`). Range is the
	// range as it was named, and the primer's identity: a re-run on the same
	// range updates this node. Base and Head are the full hashes it last
	// described; Records the slugs it linked.
	Range   string     `yaml:"range,omitempty"`
	Base    string     `yaml:"base,omitempty"`
	Head    string     `yaml:"head,omitempty"`
	Records StringList `yaml:"records,omitempty"`

	// Extra holds every frontmatter key this version of katra does not know,
	// so that saving a node writes them back instead of erasing them. The
	// format promises that an unknown key is ignored (docs/format.md); without
	// this, "ignored" meant "deleted on the next status change", which loses
	// another tool's data, or a newer katra's, the first time an older one
	// touches the file. Keys come back after the known ones, sorted; their
	// values round-trip, their comments do not.
	Extra map[string]any `yaml:",inline" json:"-"`
}

// Entry is one katra post: a markdown file with YAML frontmatter.
type Entry struct {
	Path string      // absolute path to the .md file
	Slug string      // filename minus the date prefix and extension
	FM   Frontmatter // parsed frontmatter
	Body string      // markdown body (everything after the frontmatter)

	// Unreadable lists frontmatter values whose shape katra cannot hold (a
	// list where it keeps a string, say). The node still parses and lists
	// with those fields empty, because one odd file must not make the whole
	// store unreadable; but it cannot be written back, since writing would
	// erase the values it could not read. Doctor reports these.
	Unreadable []string
}

// StringList is a list key that also accepts a single scalar, the form people
// naturally hand-write for one item: `blocked_by: other-task` reads as a
// one-item list. Null or empty reads as no items.
type StringList []string

// UnmarshalYAML implements yaml.Unmarshaler.
func (l *StringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!null" || strings.TrimSpace(n.Value) == "" {
			*l = nil
		} else {
			*l = StringList{n.Value}
		}
		return nil
	}
	var v []string
	if err := n.Decode(&v); err != nil {
		return err
	}
	*l = v
	return nil
}

// Kind returns the node type: FM.Type, or "entry" when empty (back-compat).
func (e Entry) Kind() string {
	if e.FM.Type == "" {
		return "entry"
	}
	return e.FM.Type
}

// IsDraft reports whether the entry has not yet been stamped with a commit.
// A draft renders in the "In Progress" panel; it just needs a hash.
// Draft-ness is an entry-only concept — other node types (task/epic/decision/
// article) carry their own lifecycle in FM.Status and are never "drafts".
func (e Entry) IsDraft() bool {
	return e.Kind() == "entry" && e.FM.Hash == "" && len(e.FM.Hashes) == 0
}

// AllHashes returns the unified list of commit hashes for the entry.
func (e Entry) AllHashes() []string {
	if len(e.FM.Hashes) > 0 {
		return e.FM.Hashes
	}
	if e.FM.Hash != "" {
		return []string{e.FM.Hash}
	}
	return nil
}

var fmDelim = []byte("---")

// ParseEntry reads and parses an entry file.
func ParseEntry(path string) (Entry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}
	return parseEntryBytes(path, b)
}

func parseEntryBytes(path string, b []byte) (Entry, error) {
	e := Entry{Path: path, Slug: slugFromFilename(path)}
	rest := b
	// Optional frontmatter: a leading `---` line, YAML, then a closing `---` line.
	if bytes.HasPrefix(b, fmDelim) {
		lines := bytes.SplitN(b, []byte("\n"), 2)
		if len(lines) == 2 {
			body := lines[1]
			idx := bytes.Index(body, []byte("\n---"))
			if idx >= 0 {
				yamlBlock := body[:idx]
				after := body[idx+1:] // starts at "---"
				if nl := bytes.IndexByte(after, '\n'); nl >= 0 {
					rest = after[nl+1:]
				} else {
					rest = nil
				}
				if err := yaml.Unmarshal(yamlBlock, &e.FM); err != nil {
					// A type mismatch is an odd value, not a broken file:
					// yaml.v3 decodes every other field and reports the
					// mismatches together. Malformed YAML stays an error.
					var te *yaml.TypeError
					if !errors.As(err, &te) {
						return e, fmt.Errorf("frontmatter: %w", err)
					}
					e.Unreadable = te.Errors
				}
			}
		}
	}
	e.Body = strings.TrimLeft(string(rest), "\n")
	return e, nil
}

// Serialize renders the entry back to file bytes (frontmatter + body).
func (e Entry) Serialize() ([]byte, error) {
	if len(e.Unreadable) > 0 {
		return nil, fmt.Errorf("%s: frontmatter has values katra cannot read (%s) — fix them by hand; rewriting the file would erase them",
			e.Slug, strings.Join(e.Unreadable, "; "))
	}
	y, err := yaml.Marshal(e.FM)
	if err != nil {
		return nil, err
	}
	var sb bytes.Buffer
	sb.WriteString("---\n")
	sb.Write(y)
	sb.WriteString("---\n\n")
	sb.WriteString(strings.TrimRight(e.Body, "\n"))
	sb.WriteString("\n")
	return sb.Bytes(), nil
}

// Save writes the entry back to its Path.
func (e Entry) Save() error {
	b, err := e.Serialize()
	if err != nil {
		return err
	}
	return os.WriteFile(e.Path, b, 0o644)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify turns a title into a filesystem-safe slug.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

var datePrefixRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

func slugFromFilename(path string) string {
	name := filepath.Base(path)
	name = strings.TrimSuffix(name, ".md")
	name = datePrefixRe.ReplaceAllString(name, "")
	return name
}

// Today returns today's date in the canonical YYYY-MM-DD form.
func Today() string { return time.Now().Format("2006-01-02") }

// NowTime returns the current wall-clock time in the canonical HH:MM:SS form.
func NowTime() string { return time.Now().Format("15:04:05") }
