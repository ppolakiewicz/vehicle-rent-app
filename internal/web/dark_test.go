package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// splitDarkMedia returns the stylesheet without comments, split into the text
// inside the "prefers-color-scheme: dark" blocks and the text outside them.
func splitDarkMedia(t *testing.T) (inside, outside string) {
	t.Helper()
	b, err := assets.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	start := regexp.MustCompile(`@media\s*\(\s*prefers-color-scheme\s*:\s*dark\s*\)\s*\{`)
	for {
		loc := start.FindStringIndex(css)
		if loc == nil {
			return inside, outside + css
		}
		depth, end := 1, loc[1]
		for ; end < len(css) && depth > 0; end++ {
			switch css[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		outside += css[:loc[0]]
		inside += css[loc[1] : end-1]
		css = css[end:]
	}
}

// The light calendar stays as the library draws it, so the parts the library
// colours itself are restyled only in the dark scheme.
func TestCalendarLibraryColoursOnlyInDark(t *testing.T) {
	inside, outside := splitDarkMedia(t)
	parts := regexp.MustCompile(`\.vis-(timeline|panel|label|group|grid|text|tooltip)\b`)
	if m := parts.FindString(outside); m != "" {
		t.Errorf("app.css: %s is styled outside the dark scheme: the light calendar changes", m)
	}
	for _, want := range []string{
		`#timeline \.vis-grid[^{]*\{[^}]*border-color:\s*var\(--line\)`,
		`#timeline \.vis-text[^{]*\{[^}]*color:\s*var\(--text-2\)`,
		`#timeline \.vis-label[^{]*\{[^}]*color:\s*var\(--text-2\)`,
		`#timeline \.vis-tooltip\s*\{[^}]*background:\s*var\(--card\)[^}]*color:\s*var\(--text\)`,
	} {
		if !regexp.MustCompile(want).MatchString(inside) {
			t.Errorf("app.css: the dark scheme lacks %s", want)
		}
	}
}

// The agreement and the protocol are paper: they stay light in both schemes, so
// they must not take the program's stylesheet or opt into the dark scheme.
func TestPrintStaysLight(t *testing.T) {
	err := fs.WalkDir(assets, "templates/print", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := assets.ReadFile(path)
		if err != nil {
			return err
		}
		for _, bad := range []string{"app.css", "color-scheme"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s: contains %q", path, bad)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Wrapped fields of a row are divided only by the margin of .field, and the
// fields depending on a radio follow it also after "Back".
func TestRowGapAndShowWhenOnPageShow(t *testing.T) {
	_, css := splitDarkMedia(t)
	if !regexp.MustCompile(`(?m)^\.row\s*\{[^}]*\bgap:\s*0 16px;`).MatchString(css) {
		t.Error("app.css: .row must have no row gap: gap: 0 16px")
	}
	js, err := assets.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^window\.addEventListener\('pageshow', updateShowWhen\);`).Match(js) {
		t.Error("app.js: updateShowWhen must run on pageshow")
	}
}
