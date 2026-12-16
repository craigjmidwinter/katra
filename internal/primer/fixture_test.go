package primer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigjmidwinter/katra/internal/core"
)

// isolateGit points git at an empty configuration and a fixed identity and
// clock, so a fixture repository comes out the same on every machine: no
// global ignore file, signing key, hook path or default branch leaks in.
func isolateGit(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	cfg := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(cfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL":   cfg,
		"GIT_CONFIG_NOSYSTEM": "1",
		"HOME":                home,
		"XDG_CONFIG_HOME":     home,
		"GIT_AUTHOR_NAME":     "Fixture Author",
		"GIT_AUTHOR_EMAIL":    "author@example.com",
		"GIT_COMMITTER_NAME":  "Fixture Author",
		"GIT_COMMITTER_EMAIL": "author@example.com",
		"GIT_AUTHOR_DATE":     "2026-01-05T10:00:00Z",
		"GIT_COMMITTER_DATE":  "2026-01-05T10:00:00Z",
	} {
		t.Setenv(k, v)
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		abs := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newNode(t *testing.T, s *core.Store, typ string, fm core.Frontmatter, body string) *core.Entry {
	t.Helper()
	e, err := s.NewNode(typ, fm, body)
	if err != nil {
		t.Fatalf("NewNode %s: %v", fm.Title, err)
	}
	return e
}

// The fixture is an invented shop. main holds a cart package and a katra with
// an epic, a task and a decision; the discounts branch adds a discount
// package, changes the cart to use it, adds a test, a CI workflow, a doc, a
// binary, a secret-looking file and a force-added ignored file, and then logs
// the work in a stamped entry.

const cartBase = `package cart

// Total sums the line prices.
func Total(prices []int) int {
	sum := 0
	for _, p := range prices {
		sum += p
	}
	return sum
}
`

// cartHead appends TotalWithCode and a constant, and imports discount. The
// file ends on the constant, not on a closing brace, so git has exactly one
// way to draw the appended hunk.
const cartHead = `package cart

import "example.com/shop/internal/discount"

// Total sums the line prices.
func Total(prices []int) int {
	sum := 0
	for _, p := range prices {
		sum += p
	}
	return sum
}

// TotalWithCode sums the line prices and takes a discount code off.
func TotalWithCode(prices []int, code string) (int, error) {
	c, err := discount.Parse(code)
	if err != nil {
		return 0, err
	}
	return c.Apply(Total(prices)), nil
}

// MaxCodes is how many codes one order may carry.
const MaxCodes = 1
`

const discountGo = `package discount

import (
	"errors"
	"strconv"
	"strings"
)

// Code is a parsed discount code: a percentage off the total.
type Code struct {
	Percent int
}

// Parse reads a code of the form SAVE<n>, such as SAVE10.
func Parse(s string) (Code, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "SAVE"))
	if err != nil || n <= 0 || n > 90 {
		return Code{}, errors.New("not a discount code")
	}
	return Code{Percent: n}, nil
}

// Apply takes the discount off a total, rounding half up.
func (c Code) Apply(total int) int {
	off := (total*c.Percent + 50) / 100
	return total - off
}
`

const discountTest = `package discount

import "testing"

// TestApplyRoundsHalfUp pins the rounding rule.
func TestApplyRoundsHalfUp(t *testing.T) {
	c, err := Parse("SAVE10")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Apply(105); got != 94 {
		t.Fatalf("Apply(105) = %d, want 94", got)
	}
}
`

const ciYml = `name: ci
on: [push]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: go test ./...
`

// Markers that must never reach a primer: they live only in files the
// primer is required to leave out.
const (
	secretMarker  = "fixture-not-a-real-token"
	ignoredMarker = "IGNORED-FIXTURE-LINE"
)

// fixture builds the shop repository and returns its root, its katra, and the
// commit hashes keyed C1 (main), C2 and C3 (the branch, oldest first).
func fixture(t *testing.T) (string, *core.Store, map[string]string) {
	t.Helper()
	isolateGit(t)
	root := t.TempDir()
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "symbolic-ref", "HEAD", "refs/heads/main")

	writeFiles(t, root, map[string]string{
		"go.mod":                "module example.com/shop\n\ngo 1.22\n",
		".gitignore":            "*.log\n",
		"internal/cart/cart.go": cartBase,
	})
	s, err := core.InitStore(filepath.Join(root, "katra"), "Shop")
	if err != nil {
		t.Fatal(err)
	}
	newNode(t, s, "epic", core.Frontmatter{Title: "Checkout flow", Date: "2026-01-05", Time: "10:00:00", Status: "planned"}, "")
	newNode(t, s, "task", core.Frontmatter{Title: "Apply discount codes", Date: "2026-01-05", Time: "10:00:01", Status: "todo", Epic: "checkout-flow"}, "")
	newNode(t, s, "decision", core.Frontmatter{Title: "Discounts round half up", Date: "2026-01-05", Time: "10:00:02", Status: "accepted"}, "Half a cent goes to the customer.\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "Seed the shop")
	shas := map[string]string{"C1": gitIn(t, root, "rev-parse", "HEAD")}

	gitIn(t, root, "checkout", "-q", "-b", "discounts")
	writeFiles(t, root, map[string]string{
		"internal/cart/cart.go":              cartHead,
		"internal/discount/discount.go":      discountGo,
		"internal/discount/discount_test.go": discountTest,
		".github/workflows/ci.yml":           ciYml,
		"docs/discounts.md":                  "# Discount codes\n\nA code such as SAVE10 takes ten percent off, rounded half up.\n",
		"config/.env.local":                  "SHOP_API_TOKEN=" + secretMarker + "\n",
		"debug.log":                          ignoredMarker + "\n",
		"assets/logo.png":                    "\x89PNG\r\n\x1a\n\x00\x00\x00\x00",
	})
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "add", "-f", "debug.log")
	gitIn(t, root, "commit", "-q", "-m", "Add discount codes to the cart",
		"-m", "Implements [[apply-discount-codes]]. See ASK-7 and https://example.com/asks/7.")
	shas["C2"] = gitIn(t, root, "rev-parse", "HEAD")

	newNode(t, s, "entry", core.Frontmatter{
		Title: "Discount codes land", Date: "2026-01-06", Time: "11:00:00",
		Hash: shas["C2"][:7], Closes: []string{"apply-discount-codes"},
	}, "Codes parse as SAVE<n>; rounding follows [[discounts-round-half-up]].\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "Log the discount work")
	shas["C3"] = gitIn(t, root, "rev-parse", "HEAD")
	return root, s, shas
}

// normalize swaps the fixture's commit hashes for their keys, full hashes
// first, so the golden file does not depend on git's object hashing.
func normalize(s string, shas map[string]string) string {
	for k, h := range shas {
		s = strings.ReplaceAll(s, h, k+"FULL")
	}
	for k, h := range shas {
		s = strings.ReplaceAll(s, h[:7], k)
	}
	return s
}
