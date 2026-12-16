package primer

import (
	"path"
	"strings"
	"unicode"
)

// Flag is a file a reviewer should open first, and why.
type Flag struct {
	Path string
	Why  string
}

// Risk is the primer's risk and test notes.
type Risk struct {
	Flags    []Flag       // config, CI, auth and permission files touched
	LeftOut  []FileChange // files kept out of the context, by path only
	Tests    []FileChange // test files added, changed or deleted
	Untested []string     // code changed with no test change beside it
}

var ciPaths = []string{".github/workflows/", ".github/actions/", ".circleci/", ".buildkite/", ".woodpecker/"}

var ciFiles = map[string]bool{
	".gitlab-ci.yml": true, ".travis.yml": true, "jenkinsfile": true, "azure-pipelines.yml": true,
	"bitbucket-pipelines.yml": true, ".goreleaser.yml": true, ".goreleaser.yaml": true,
}

var depFiles = map[string]bool{
	"go.mod": true, "go.sum": true, "package.json": true, "package-lock.json": true,
	"yarn.lock": true, "pnpm-lock.yaml": true, "cargo.toml": true, "cargo.lock": true,
	"pyproject.toml": true, "poetry.lock": true, "gemfile": true, "gemfile.lock": true,
	"composer.json": true, "composer.lock": true,
}

var configExt = map[string]bool{
	".yml": true, ".yaml": true, ".toml": true, ".ini": true, ".cfg": true, ".conf": true, ".properties": true,
}

var authWords = map[string]bool{
	"auth": true, "authn": true, "authz": true, "oauth": true, "oauth2": true, "authentication": true,
	"authorization": true, "login": true, "logout": true, "signin": true, "session": true, "sessions": true,
	"token": true, "tokens": true, "password": true, "passwords": true, "passwd": true, "jwt": true,
	"saml": true, "sso": true, "csrf": true,
}

var permissionWords = map[string]bool{
	"permission": true, "permissions": true, "acl": true, "acls": true, "rbac": true, "policy": true,
	"policies": true, "role": true, "roles": true, "sudoers": true, "cors": true, "codeowners": true,
}

// flagFor says why a reviewer should open a file first, or "" when there is
// nothing to say. CI comes first, then auth and permissions, then the files
// that change how the project builds or what it depends on.
func flagFor(f FileChange) string {
	p := f.Path
	lower := strings.ToLower(p)
	base := path.Base(lower)
	for _, pre := range ciPaths {
		if strings.HasPrefix(lower, pre) {
			return "CI"
		}
	}
	if ciFiles[base] {
		return "CI"
	}
	words := pathWords(p)
	for _, w := range words {
		if authWords[w] {
			return "auth"
		}
	}
	if f.Status == "M" && f.OldMode != f.NewMode {
		return "permissions (mode " + f.OldMode + " → " + f.NewMode + ")"
	}
	if f.Status == "A" && f.NewMode == "100755" {
		return "permissions (new executable)"
	}
	for _, w := range words {
		if permissionWords[w] {
			return "permissions"
		}
	}
	if isTest(p) {
		return ""
	}
	if depFiles[base] || (strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt")) {
		return "dependencies"
	}
	if base == "makefile" || strings.HasPrefix(base, "dockerfile") || strings.HasPrefix(base, "docker-compose") ||
		base == ".gitignore" || base == ".gitattributes" || configExt[path.Ext(base)] {
		return "config"
	}
	return ""
}

// pathWords splits a path into lower-case words at separators and at
// camelCase boundaries, so "internal/authMiddleware.go" yields "auth" while
// "AUTHORS.md" yields only "authors".
func pathWords(p string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	var prev rune
	for _, r := range p {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
		prev = r
	}
	flush()
	return words
}

// assessRisk builds the risk and test notes for a set of changed files.
// isRecord reports the katra's own record files, which are not code and need
// no test.
func assessRisk(files []FileChange, isRecord func(string) bool) Risk {
	var r Risk
	for _, f := range files {
		if f.Excluded != "" {
			r.LeftOut = append(r.LeftOut, f)
		}
		if isRecord(f.Path) {
			continue
		}
		if why := flagFor(f); why != "" {
			r.Flags = append(r.Flags, Flag{Path: f.Path, Why: why})
		}
		if f.Excluded == "" && isTest(f.Path) {
			r.Tests = append(r.Tests, f)
		}
	}
	for _, f := range files {
		if f.Excluded != "" || f.Status == "D" || isRecord(f.Path) || !isCode(f.Path) || isTest(f.Path) {
			continue
		}
		if !hasTestBeside(f.Path, r.Tests) {
			r.Untested = append(r.Untested, f.Path)
		}
	}
	return r
}

// hasTestBeside reports whether a changed test sits beside a code file: in
// the same directory, or named for it wherever it lives (foo.py and
// tests/test_foo.py).
func hasTestBeside(code string, tests []FileChange) bool {
	dir, stem := path.Dir(code), fileStem(code)
	for _, t := range tests {
		if path.Dir(t.Path) == dir || testSubject(t.Path) == stem {
			return true
		}
	}
	return false
}

func fileStem(p string) string {
	base := path.Base(p)
	return strings.TrimSuffix(base, path.Ext(base))
}

// testSubject is the stem a test file is named for: foo for foo_test.go,
// test_foo.py, foo.test.ts and foo.spec.js.
func testSubject(p string) string {
	s := fileStem(p)
	for _, suf := range []string{"_test", ".test", ".spec"} {
		s = strings.TrimSuffix(s, suf)
	}
	return strings.TrimPrefix(s, "test_")
}
