package core

import (
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/yuin/goldmark"
	"gopkg.in/yaml.v3"
)

// The built-in component renderers. Each takes the raw fenced-block body and
// returns an HTML fragment. The viewer's styles.css + app.js give them
// behaviour (lightbox, compare slider). Add a component by registering a new
// ComponentFunc in render.go's Registry — that's the whole extension surface.

// EmbedSandbox is the exact sandbox attribute on every embed. Leaving out
// allow-same-origin is the point: alongside allow-scripts it lets a same-origin
// frame delete its own sandbox, and there is deliberately no per-embed key to
// put it back, because that key would live in the same committed markdown the
// sandbox defends against. See docs/design/playable-embed-isolation.md.
const EmbedSandbox = "allow-scripts allow-pointer-lock"

type embedSpec struct {
	Src     string `yaml:"src"`
	Height  int    `yaml:"height"`
	Caption string `yaml:"caption"`
}

// relativeSrc reports whether src is a relative path: no scheme, no host and no
// leading slash. Backslashes, control characters and surrounding space are
// refused, because a browser rewrites them into forms that are none of those.
func relativeSrc(src string) bool {
	odd := func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' }
	if src != strings.TrimSpace(src) || strings.IndexFunc(src, odd) >= 0 || strings.HasPrefix(src, "/") {
		return false
	}
	u, err := url.Parse(src)
	return err == nil && u.Scheme == "" && u.Host == "" && u.Opaque == ""
}

func renderEmbed(body string) (string, error) {
	var s embedSpec
	if err := yaml.Unmarshal([]byte(body), &s); err != nil {
		return "", err
	}
	if s.Src == "" {
		return "", fmt.Errorf("embed requires a src")
	}
	if !relativeSrc(s.Src) {
		// A visible refusal, not an error: the rest of the entry still renders.
		// The src is not repeated.
		return `<figure class="dl-embed"><p class="dl-embed-refused">Embed not shown: its src must be a relative path, such as media/demo.html.</p>` +
			figcap(s.Caption) + `</figure>`, nil
	}
	if s.Height == 0 {
		s.Height = 480
	}
	var b strings.Builder
	b.WriteString(`<figure class="dl-embed">`)
	fmt.Fprintf(&b, `<iframe src="%s" style="height:%dpx" loading="lazy" sandbox="%s"></iframe>`,
		attr(s.Src), s.Height, EmbedSandbox)
	b.WriteString(figcap(s.Caption))
	b.WriteString(`</figure>`)
	return b.String(), nil
}

type compareSpec struct {
	Before  string `yaml:"before"`
	After   string `yaml:"after"`
	Caption string `yaml:"caption"`
}

func renderCompare(body string) (string, error) {
	var s compareSpec
	if err := yaml.Unmarshal([]byte(body), &s); err != nil {
		return "", err
	}
	if s.Before == "" || s.After == "" {
		return "", fmt.Errorf("compare requires before and after")
	}
	var b strings.Builder
	b.WriteString(`<figure class="dl-compare" data-dl-compare>`)
	b.WriteString(`<div class="dl-compare-stage">`)
	fmt.Fprintf(&b, `<img class="dl-compare-after" src="%s" alt="after">`, attr(s.After))
	fmt.Fprintf(&b, `<div class="dl-compare-before"><img src="%s" alt="before"></div>`, attr(s.Before))
	b.WriteString(`<div class="dl-compare-handle"></div>`)
	b.WriteString(`<input class="dl-compare-range" type="range" min="0" max="100" value="50" aria-label="compare">`)
	b.WriteString(`<span class="dl-compare-tag dl-compare-tag-before">before</span>`)
	b.WriteString(`<span class="dl-compare-tag dl-compare-tag-after">after</span>`)
	b.WriteString(`</div>`)
	b.WriteString(figcap(s.Caption))
	b.WriteString(`</figure>`)
	return b.String(), nil
}

type galleryItem struct {
	Src string `yaml:"src"`
	Cap string `yaml:"cap"`
}

func renderGallery(body string) (string, error) {
	var items []galleryItem
	if err := yaml.Unmarshal([]byte(body), &items); err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", fmt.Errorf("gallery requires at least one item")
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="dl-gallery" data-count="%d">`, len(items))
	for _, it := range items {
		if it.Src == "" {
			continue
		}
		b.WriteString(`<figure class="dl-gallery-item">`)
		fmt.Fprintf(&b, `<img src="%s" alt="%s" loading="lazy" data-dl-lightbox>`, attr(it.Src), attr(it.Cap))
		b.WriteString(figcap(it.Cap))
		b.WriteString(`</figure>`)
	}
	b.WriteString(`</div>`)
	return b.String(), nil
}

type videoSpec struct {
	Src     string `yaml:"src"`
	Poster  string `yaml:"poster"`
	Caption string `yaml:"caption"`
	Loop    bool   `yaml:"loop"`
}

func renderVideo(body string) (string, error) {
	var s videoSpec
	if err := yaml.Unmarshal([]byte(body), &s); err != nil {
		return "", err
	}
	if s.Src == "" {
		return "", fmt.Errorf("video requires a src")
	}
	var b strings.Builder
	b.WriteString(`<figure class="dl-video">`)
	b.WriteString(`<video controls playsinline`)
	if s.Loop {
		b.WriteString(` loop muted`)
	}
	if s.Poster != "" {
		fmt.Fprintf(&b, ` poster="%s"`, attr(s.Poster))
	}
	fmt.Fprintf(&b, `><source src="%s"></video>`, attr(s.Src))
	b.WriteString(figcap(s.Caption))
	b.WriteString(`</figure>`)
	return b.String(), nil
}

func renderNote(body string) (string, error) {
	return calloutHTML("note", body, plainMD), nil
}

func renderWarning(body string) (string, error) {
	return calloutHTML("warning", body, plainMD), nil
}

func calloutHTML(kind, body string, conv goldmark.Markdown) string {
	return fmt.Sprintf(`<aside class="dl-callout dl-callout-%s">%s</aside>`, kind, renderPlain(body, conv))
}

func figcap(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return `<figcaption>` + html.EscapeString(s) + `</figcaption>`
}

// attr escapes a string for use inside an HTML attribute value.
func attr(s string) string {
	return strings.NewReplacer(`&`, "&amp;", `"`, "&quot;", `<`, "&lt;", `>`, "&gt;").Replace(s)
}
