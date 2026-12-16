package primer

import (
	"path"
	"strings"
)

// Reasons a file is kept out of the context. The primer lists such a file by
// path and reads nothing of it: no hunk, no snippet, no import.
const (
	ExcludedSecret  = "looks secret"
	ExcludedBinary  = "binary"
	ExcludedIgnored = "ignored by git"
)

// LooksSecret reports whether a path's name is one that commonly holds a
// secret: .env files, keys and certificates, ssh identities, and anything
// named for a secret or a credential. It errs towards leaving a file out:
// a harmless file left out costs a reviewer one click, while a key read into
// a prompt cannot be taken back.
func LooksSecret(p string) bool {
	base := strings.ToLower(path.Base(strings.ReplaceAll(p, "\\", "/")))
	switch {
	case strings.HasPrefix(base, ".env"),
		strings.HasPrefix(base, "id_"),
		strings.HasSuffix(base, ".pem"),
		strings.HasSuffix(base, ".key"),
		strings.HasSuffix(base, ".p12"),
		strings.HasSuffix(base, ".pfx"),
		strings.Contains(base, "secret"),
		strings.Contains(base, "credential"):
		return true
	}
	return false
}

// markExcluded sets FileChange.Excluded on every file that must stay out of
// the context. Secret-looking names win over the other reasons, so the list a
// reviewer sees says the most important thing about each file.
func markExcluded(files []FileChange, ignored map[string]bool) {
	for i := range files {
		f := &files[i]
		switch {
		case LooksSecret(f.Path):
			f.Excluded = ExcludedSecret
		case f.Binary:
			f.Excluded = ExcludedBinary
		case ignored[f.Path]:
			f.Excluded = ExcludedIgnored
		}
	}
}
