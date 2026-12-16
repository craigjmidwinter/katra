package primer

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

var update = flag.Bool("update", false, "rewrite the golden files from the current output")

func build(t *testing.T, s *core.Store, opts Options) *Primer {
	t.Helper()
	opts.Store = s
	p, err := Build(opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return p
}

// TestPrimerGolden pins the whole scaffold for the fixture branch: records,
// components, the import diagram, the snippet picker (symbols first, merged
// when close, then the largest hunk, each capped), and the risk notes.
func TestPrimerGolden(t *testing.T) {
	_, s, shas := fixture(t)
	p := build(t, s, Options{MaxSnippets: 4, MaxSnippetLines: 12})
	got := normalize(p.Markdown(RenderOptions{LinkDir: p.RepoRoot, Title: true}), shas)

	golden := filepath.Join("testdata", "main-discounts.golden.md")
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v — run `go test ./internal/primer -run Golden -update` to create it", err)
	}
	if w := strings.ReplaceAll(string(want), "\r\n", "\n"); got != w {
		t.Errorf("primer differs from %s (re-run with -update after checking the change):\n%s", golden, lineDiff(w, got))
	}
}

// lineDiff names the first lines where want and got part, which is what a
// reader of a failed golden test needs first.
func lineDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	shown := 0
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w == g {
			continue
		}
		b.WriteString("line " + strconv.Itoa(i+1) + ":\n  want: " + w + "\n  got:  " + g + "\n")
		if shown++; shown == 8 {
			break
		}
	}
	return b.String()
}

// TestPrimerSectionsInOrder holds the six sections in the order the format
// promises, whatever the content.
func TestPrimerSectionsInOrder(t *testing.T) {
	_, s, _ := fixture(t)
	md := build(t, s, Options{MaxSnippets: DefaultMaxSnippets, MaxSnippetLines: DefaultMaxSnippetLines}).Markdown(RenderOptions{})
	last := -1
	for _, h := range []string{HeadingChange, HeadingMotive, HeadingBuilt, HeadingLook, HeadingRisk, HeadingNotThis} {
		i := strings.Index(md, "\n"+h+"\n")
		if i < 0 {
			t.Fatalf("missing section %q", h)
		}
		if i < last {
			t.Fatalf("section %q is out of order", h)
		}
		last = i
	}
	if strings.Count(md, NotWritten) != 2 {
		t.Errorf("want the NotWritten marker in sections 1 and 3 only, got %d", strings.Count(md, NotWritten))
	}
}

// TestSecretPathsNeverEnterTheContext is the exclusion guarantee: a file that
// looks secret, a binary and an ignored file are listed by path, and nothing
// of their content (not a line, not a symbol, not an import) reaches the
// primer. A secret-named Go file is the sharpest case, because it would
// otherwise be read three ways: as a hunk, as a symbol and for its imports.
func TestSecretPathsNeverEnterTheContext(t *testing.T) {
	root, s, _ := fixture(t)
	const leak = "LEAK-MARKER-never-in-a-primer"
	writeFiles(t, root, map[string]string{
		"internal/cart/secret_keys.go": "package cart\n\nimport \"example.com/shop/internal/leaked\"\n\n// SecretThing returns " + leak + ".\nfunc SecretThing() string { return leaked.Value + \"" + leak + "\" }\n",
		"deploy/id_ed25519":            "-----BEGIN OPENSSH PRIVATE KEY-----\n" + leak + "\n",
		"certs/server.pem":             leak + "\n",
		"certs/server.key":             leak + "\n",
		"ops/aws_credentials.json":     `{"key": "` + leak + `"}` + "\n",
		".env":                         "TOKEN=" + leak + "\n",
	})
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "Add deployment material")

	p := build(t, s, Options{MaxSnippets: 50, MaxSnippetLines: 500})
	md := p.Markdown(RenderOptions{Title: true})
	for _, marker := range []string{leak, secretMarker, ignoredMarker, "SecretThing", "internal/leaked", "PNG"} {
		if strings.Contains(md, marker) {
			t.Errorf("primer contains %q, which only a left-out file holds", marker)
		}
	}
	leftOut := map[string]string{}
	for _, f := range p.Risk.LeftOut {
		leftOut[f.Path] = f.Excluded
	}
	for path, why := range map[string]string{
		"internal/cart/secret_keys.go": ExcludedSecret,
		"deploy/id_ed25519":            ExcludedSecret,
		"certs/server.pem":             ExcludedSecret,
		"certs/server.key":             ExcludedSecret,
		"ops/aws_credentials.json":     ExcludedSecret,
		".env":                         ExcludedSecret,
		"config/.env.local":            ExcludedSecret,
		"assets/logo.png":              ExcludedBinary,
		"debug.log":                    ExcludedIgnored,
	} {
		if leftOut[path] != why {
			t.Errorf("%s: left out as %q, want %q", path, leftOut[path], why)
		}
		if !strings.Contains(md, "`"+path+"` — "+why) {
			t.Errorf("%s is not listed by path under the left-out files", path)
		}
	}
	for _, c := range p.Components {
		for _, imp := range c.ImportsAdded {
			if strings.Contains(imp, "leaked") {
				t.Errorf("an import was read from a secret-named file: %s", imp)
			}
		}
	}
}

func TestLooksSecret(t *testing.T) {
	for p, want := range map[string]bool{
		".env":                    true,
		"config/.env.production":  true,
		"certs/tls.pem":           true,
		"deploy/server.key":       true,
		"home/id_rsa":             true,
		"home/id_ed25519.pub":     true,
		"ops/client.p12":          true,
		"internal/SecretStore.go": true,
		"aws_credentials":         true,
		"docs/Credentials.md":     true,
		"main.go":                 false,
		"internal/env/env.go":     false,
		"keyboard.go":             false,
		"docs/keys.md":            false,
		"monkey.json":             false,
	} {
		if got := LooksSecret(p); got != want {
			t.Errorf("LooksSecret(%q) = %v, want %v", p, got, want)
		}
	}
}

// TestSaveCreatesThenUpdatesOneDraft: the default output is a draft of type
// primer with range, base, head and records front matter and links relative
// to entries/; re-running on the same range updates that draft, keeps prose
// a writer put in sections 1 and 3, and never makes a second one, even once
// the draft is committed into the range it describes.
func TestSaveCreatesThenUpdatesOneDraft(t *testing.T) {
	root, s, shas := fixture(t)
	opts := Options{MaxSnippets: DefaultMaxSnippets, MaxSnippetLines: DefaultMaxSnippetLines}
	res, err := Save(s, build(t, s, opts))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !res.Created {
		t.Fatal("first Save should create a draft")
	}
	e, err := core.ParseEntry(res.Entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind() != Kind || e.FM.Range != "main..discounts" || e.FM.Base != shas["C1"] || e.FM.Head != shas["C3"] {
		t.Fatalf("front matter: type %q range %q base %q head %q", e.Kind(), e.FM.Range, e.FM.Base, e.FM.Head)
	}
	if strings.Join(e.FM.Records, ",") != "discount-codes-land,discounts-round-half-up,apply-discount-codes,checkout-flow" {
		t.Errorf("records = %v", e.FM.Records)
	}
	if !strings.Contains(e.Body, "(../decisions/2026-01-05-discounts-round-half-up.md)") {
		t.Errorf("record links should be relative to entries/:\n%s", e.Body)
	}
	if strings.HasPrefix(e.Body, "# ") {
		t.Error("a draft carries its title in front matter, not as a heading")
	}
	if d, err := s.ActiveDraft(); err != nil || (d != nil && d.Path == e.Path) {
		t.Fatalf("a primer must never be the draft a stamp lands on (active draft %v, err %v)", d, err)
	}

	// A writer fills section 1.
	written := "Discount codes reach the cart: a SAVE<n> code takes n percent off, rounded half up."
	e.Body = strings.Replace(e.Body, NotWritten+"\n\nCommits in this range, oldest first:", written+"\n\nCommits:", 1)
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}

	// Commit the draft with the branch, then add work and re-run.
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "Add the primer")
	writeFiles(t, root, map[string]string{"docs/discounts.md": "# Discount codes\n\nCodes stack: no.\n"})
	gitIn(t, root, "commit", "-q", "-am", "Say codes do not stack")
	head := gitIn(t, root, "rev-parse", "HEAD")

	p := build(t, s, opts)
	res, err = Save(s, p)
	if err != nil {
		t.Fatalf("second Save: %v", err)
	}
	if res.Created || res.Entry.Path != e.Path {
		t.Fatalf("second Save made a new draft at %s; want %s updated", res.Entry.Path, e.Path)
	}
	if len(res.Kept) != 1 || res.Kept[0] != "The change" {
		t.Errorf("kept = %v, want [The change]", res.Kept)
	}
	again, err := core.ParseEntry(e.Path)
	if err != nil {
		t.Fatal(err)
	}
	if again.FM.Head != head {
		t.Errorf("head = %s, want %s", again.FM.Head, head)
	}
	if !strings.Contains(again.Body, written) {
		t.Error("the written summary was lost on re-run")
	}
	if strings.Count(again.Body, NotWritten) != 1 {
		t.Error("section 3 should still be a scaffold, and section 1 should not")
	}
	rel := repoRel(p.RepoRoot, e.Path)
	for _, f := range p.Files {
		if f.Path == rel {
			t.Errorf("the primer describes itself: %s is in its own file list", rel)
		}
	}
	nodes, err := s.ListNodes("entry")
	if err != nil {
		t.Fatal(err)
	}
	primers := 0
	for _, n := range nodes {
		if n.Kind() == Kind {
			primers++
		}
	}
	if primers != 1 {
		t.Errorf("%d primer drafts, want 1", primers)
	}
}

// TestWriteFileLinksFromItsDirectory: --out writes a titled primer whose
// record links resolve from the file's own directory.
func TestWriteFileLinksFromItsDirectory(t *testing.T) {
	root, s, _ := fixture(t)
	p := build(t, s, Options{MaxSnippets: 1, MaxSnippetLines: 5})
	out := filepath.Join(root, "docs", "primer.md")
	if err := WriteFile(out, p); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "# Primer: main..discounts\n") {
		t.Errorf("--out should carry the title:\n%s", b)
	}
	if !strings.Contains(string(b), "(../katra/tasks/2026-01-05-apply-discount-codes.md)") {
		t.Errorf("links should resolve from docs/:\n%s", b)
	}
	if err := WriteFile(filepath.Join(root, "no", "such", "dir", "p.md"), p); err == nil {
		t.Error("writing into a missing directory should fail with a next step")
	}
}

func TestResolveRange(t *testing.T) {
	root, _, shas := fixture(t)
	g := gitRunner{root: root}
	for _, tc := range []struct {
		spec, spelling, base, head string
	}{
		{"", "main..discounts", shas["C1"], shas["C3"]},
		{"discounts", "main..discounts", shas["C1"], shas["C3"]},
		{"main..discounts", "main..discounts", shas["C1"], shas["C3"]},
		{"main...discounts", "main...discounts", shas["C1"], shas["C3"]},
		{shas["C2"] + "..discounts", shas["C2"] + "..discounts", shas["C2"], shas["C3"]},
		{"main..", "main..", shas["C1"], shas["C3"]},
	} {
		r, err := resolveRange(g, tc.spec, 0)
		if err != nil {
			t.Errorf("%q: %v", tc.spec, err)
			continue
		}
		if r.Spelling != tc.spelling || r.Base != tc.base || r.Head != tc.head {
			t.Errorf("%q: got %s %s..%s, want %s %s..%s", tc.spec, r.Spelling, short(r.Base), short(r.Head), tc.spelling, short(tc.base), short(tc.head))
		}
	}
	for _, bad := range []string{"main..no-such-branch", "-x", "discounts..discounts"} {
		if _, err := resolveRange(g, bad, 0); err == nil {
			t.Errorf("%q should not resolve", bad)
		}
	}
	if _, err := resolveRange(g, "main..discounts", 3); err == nil {
		t.Error("a range and --pr together should be refused")
	}
}

// TestResolvePullRequestFromLocalRef: --pr reads refs/pull/<n>/head when it
// has been fetched, with no network involved.
func TestResolvePullRequestFromLocalRef(t *testing.T) {
	root, _, shas := fixture(t)
	gitIn(t, root, "update-ref", "refs/pull/12/head", shas["C3"])
	gitIn(t, root, "checkout", "-q", "main")
	r, err := resolveRange(gitRunner{root: root}, "", 12)
	if err != nil {
		t.Fatal(err)
	}
	if r.Head != shas["C3"] || r.Base != shas["C1"] || r.Spelling != "main..refs/pull/12/head" {
		t.Errorf("got %s %s..%s", r.Spelling, short(r.Base), short(r.Head))
	}
	// With no local ref and no origin, it says how to fetch the ref.
	if _, err := resolveRange(gitRunner{root: root}, "", 13); err == nil || !strings.Contains(err.Error(), "git fetch origin pull/13/head") {
		t.Errorf("missing pull ref: %v", err)
	}
}

// TestBuildWithoutAKatra: a repository with no katra still gets a primer,
// with no records and a sentence saying why.
func TestBuildWithoutAKatra(t *testing.T) {
	root, s, _ := fixture(t)
	if err := os.RemoveAll(s.Dir); err != nil {
		t.Fatal(err)
	}
	p, err := Build(Options{Dir: root, MaxSnippets: 2, MaxSnippetLines: 5})
	if err != nil {
		t.Fatal(err)
	}
	md := p.Markdown(RenderOptions{})
	if !strings.Contains(md, "No katra in this repository") {
		t.Errorf("no-katra primer should say so:\n%s", md)
	}
	if !strings.Contains(md, "`ASK-7`") {
		t.Errorf("ids in commit messages are still listed without a katra:\n%s", md)
	}
	if len(p.Records) != 0 {
		t.Errorf("records without a katra: %v", p.Records)
	}
}

func TestWrittenProse(t *testing.T) {
	body := HeadingChange + "\n\nIt adds codes.\n\n" + HeadingMotive + "\n\nx\n\n" +
		HeadingBuilt + "\n\n" + NotWritten + "\n\n- parts\n\n" + HeadingLook + "\n"
	sum, arch := WrittenProse(body)
	if sum != "It adds codes." || arch != "" {
		t.Errorf("WrittenProse = %q, %q", sum, arch)
	}
}

func TestPickSnippetsOrderAndCaps(t *testing.T) {
	hunks := []Hunk{
		{File: "big.txt", NewStart: 1, Lines: lines("+", 40), Added: 40},
		{File: "lib/util.py", NewStart: 10, Section: "def helper(x):", Lines: lines("+", 3), Added: 3},
		{File: "pkg/api.go", NewStart: 5, Lines: []string{" x", "+func Serve() {}", "+func helper() {}"}, Added: 2},
		{File: "pkg/api_test.go", NewStart: 1, Lines: []string{"+func TestServe(t *testing.T) {}"}, Added: 1},
		{File: "katra/entries/x.md", NewStart: 1, Lines: lines("+", 99), Added: 99},
	}
	skip := func(p string) bool { return strings.HasPrefix(p, "katra/") }
	got := pickSnippets(hunks, 3, 10, skip)
	if len(got) != 3 {
		t.Fatalf("got %d snippets, want 3", len(got))
	}
	if got[0].File != "pkg/api.go" || got[0].Line != 6 || strings.Join(got[0].Symbols, ",") != "Serve" {
		t.Errorf("first should be the exported Go symbol at pkg/api.go:6, got %+v", got[0])
	}
	if got[1].File != "lib/util.py" || got[1].Reason != ReasonHunkHeader {
		t.Errorf("second should be the hunk-header definition, got %+v", got[1])
	}
	if got[2].File != "big.txt" || len(got[2].Lines) != 10 || got[2].More != 30 {
		t.Errorf("third should be the largest hunk capped at 10 lines, got %s with %d (+%d)", got[2].File, len(got[2].Lines), got[2].More)
	}
	if n := len(pickSnippets(hunks, 0, 10, skip)); n != 0 {
		t.Errorf("--max-snippets 0 gave %d snippets", n)
	}
}

func lines(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + "line " + strconv.Itoa(i+1)
	}
	return out
}

func TestRiskFlags(t *testing.T) {
	for _, tc := range []struct {
		f    FileChange
		want string
	}{
		{FileChange{Path: ".github/workflows/release.yml", Status: "M"}, "CI"},
		{FileChange{Path: "internal/auth/session.go", Status: "M"}, "auth"},
		{FileChange{Path: "web/src/authMiddleware.ts", Status: "M"}, "auth"},
		{FileChange{Path: "AUTHORS.md", Status: "M"}, ""},
		{FileChange{Path: "scripts/run.sh", Status: "M", OldMode: "100644", NewMode: "100755"}, "permissions (mode 100644 → 100755)"},
		{FileChange{Path: "scripts/new.sh", Status: "A", OldMode: "000000", NewMode: "100755"}, "permissions (new executable)"},
		{FileChange{Path: ".github/CODEOWNERS", Status: "M"}, "permissions"},
		{FileChange{Path: "go.mod", Status: "M"}, "dependencies"},
		{FileChange{Path: "deploy/app.yaml", Status: "M"}, "config"},
		{FileChange{Path: "internal/x/testdata/in.yaml", Status: "M"}, ""},
		{FileChange{Path: "internal/cart/cart.go", Status: "M"}, ""},
	} {
		if got := flagFor(tc.f); got != tc.want {
			t.Errorf("flagFor(%s) = %q, want %q", tc.f.Path, got, tc.want)
		}
	}
}

func TestParsePatchLineNumbers(t *testing.T) {
	patch := "diff --git a/f.go b/f.go\nindex 1..2 100644\n--- a/f.go\n+++ b/f.go\n" +
		"@@ -3,4 +3,5 @@ func Old() {\n a\n-b\n+c\n+d\n e\n\\ No newline at end of file\n" +
		"diff --git a/gone.txt b/gone.txt\ndeleted file mode 100644\n--- a/gone.txt\n+++ /dev/null\n@@ -1 +0,0 @@\n-bye\n"
	hs := parsePatch(patch)
	if len(hs) != 2 {
		t.Fatalf("got %d hunks, want 2", len(hs))
	}
	h := hs[0]
	if h.File != "f.go" || h.Section != "func Old() {" || h.Added != 2 || h.Deleted != 1 || len(h.Lines) != 6 {
		t.Errorf("hunk 0 = %+v", h)
	}
	if n := h.newLineAt(3); n != 5 { // " a" is 3, "-b" has none, "+c" is 4, "+d" is 5
		t.Errorf("newLineAt(3) = %d, want 5", n)
	}
	if hs[1].File != "gone.txt" || hs[1].Deleted != 1 {
		t.Errorf("a deleted file keeps its old name: %+v", hs[1])
	}
}
