package viewer

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// hostileID is a project id that would break out of a double-quoted href, end
// the path segment, start a fragment, and put a bare & in an attribute, if any
// link builder used it raw.
const hostileID = `x"><script>alert(1)</script>/../#y&z`

// TestProjHrefEncodesIDAndAnchor pins the URL form: an id or slug cannot end
// its path segment or the fragment, and an ordinary slug is left untouched so
// the existing links do not change.
func TestProjHrefEncodesIDAndAnchor(t *testing.T) {
	cases := []struct {
		id, anchor string
		web        bool
		want       string
	}{
		{"katra", "the-sandbox", true, "/p/katra/#the-sandbox"},
		{"katra", "", false, "p/katra/index.html"},
		{"a/b", "c#d", true, "/p/a%2Fb/#c%23d"},
		{`q"x`, `<s>`, false, "p/q%22x/index.html#%3Cs%3E"},
	}
	for _, c := range cases {
		if got := projHref(c.id, c.anchor, c.web); got != c.want {
			t.Errorf("projHref(%q, %q, %v) = %q, want %q", c.id, c.anchor, c.web, got, c.want)
		}
	}
	// PathEscape keeps '&', which is legal in a URL but must be &amp; in an
	// attribute; projLink is the HTML form.
	if got := projLink("a&b", "", true); got != "/p/a&amp;b/" {
		t.Errorf("projLink did not attribute-escape: %q", got)
	}
}

// TestHubPagesEscapeHostileProjectID renders every hub page with an id that
// skipped core.Slugify and checks that no raw quote, angle bracket or script
// tag from it reaches the markup, and that the projects JSON carries an
// encoded href.
func TestHubPagesEscapeHostileProjectID(t *testing.T) {
	s, err := core.InitStore(t.TempDir(), "Hostile")
	if err != nil {
		t.Fatalf("InitStore: %v", err)
	}
	if _, err := s.NewNode("task", core.Frontmatter{Title: "Doing Task", Status: "doing"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NewNode("decision", core.Frontmatter{Title: "A Decision"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NewNode("epic", core.Frontmatter{Title: "An Epic", Horizon: "now"}, ""); err != nil {
		t.Fatal(err)
	}
	blocked, err := s.NewNode("task", core.Frontmatter{Title: "Blocked Task", Status: "blocked", BlockedBy: core.StringList{"other"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	projects := []HubProject{{ID: hostileID, Store: s}}

	for _, web := range []bool{true, false} {
		// PathEscape keeps '&', so only the exact escaped href shows that the
		// blocked lane went through projLink.
		card := `href="` + projLink(hostileID, blocked.Slug, web) + `"`
		if !strings.Contains(hubBoardHTML(projects, web), card) {
			t.Errorf("board (web=%v): no blocked card with the attribute-escaped %s", web, card)
		}
		pages := map[string]string{
			"index":   hubIndexHTML(projects, web),
			"board":   hubBoardHTML(projects, web),
			"roadmap": hubRoadmapHTML(projects, web),
			"log":     hubLogHTML(projects, web),
		}
		for name, page := range pages {
			if strings.Contains(page, "<script>alert(1)") {
				t.Errorf("%s (web=%v): raw script tag from the id reached the page", name, web)
			}
			if strings.Contains(page, `x">`) {
				t.Errorf("%s (web=%v): the id closed an attribute", name, web)
			}
		}
	}

	var got struct {
		Projects []struct{ Href string } `json:"projects"`
	}
	if err := json.Unmarshal(projectsJSON(projects, true), &got); err != nil {
		t.Fatal(err)
	}
	want := "/p/" + url.PathEscape(hostileID) + "/"
	if len(got.Projects) != 1 || got.Projects[0].Href != want {
		t.Errorf("projects.json href = %+v, want %q", got.Projects, want)
	}
}
