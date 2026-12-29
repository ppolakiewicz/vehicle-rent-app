package web

import (
	"io/fs"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// cssTokens returns the hex colours of the two :root blocks of the stylesheet,
// the light one and the one for the dark scheme, each as written, and the
// stylesheet without both blocks.
func cssTokens(t *testing.T) (light, dark map[string]string, rest string) {
	t.Helper()
	b, err := assets.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	darkRe := regexp.MustCompile(`@media\s*\(\s*prefers-color-scheme\s*:\s*dark\s*\)\s*\{\s*:root\s*\{([^{}]*)\}\s*\}`)
	rootRe := regexp.MustCompile(`:root\s*\{([^{}]*)\}`)
	darks := darkRe.FindAllStringSubmatchIndex(css, -1)
	if len(darks) != 1 {
		t.Fatalf("app.css: want one :root block for the dark scheme, got %d", len(darks))
	}
	d := darks[0]
	rest = css[:d[0]] + css[d[1]:]
	roots := rootRe.FindAllStringSubmatchIndex(rest, -1)
	if len(roots) != 1 {
		t.Fatalf("app.css: want one light :root block, got %d", len(roots))
	}
	l := roots[0]
	if before := rest[:l[0]]; strings.Count(before, "{") != strings.Count(before, "}") {
		t.Fatal("app.css: the light :root block must not be inside another block")
	}
	// the same specificity: the later block wins
	if d[0] < l[0] {
		t.Fatal("app.css: the dark :root block must follow the light one")
	}
	read := func(block, scheme string) map[string]string {
		if !regexp.MustCompile(`(^|;)\s*color-scheme\s*:\s*` + scheme + `\s*;`).MatchString(block) {
			t.Errorf("app.css: the %s :root block must declare color-scheme: %s", scheme, scheme)
		}
		tokens := map[string]string{}
		for _, m := range regexp.MustCompile(`(--[\w-]+)\s*:\s*#([0-9a-fA-F]{6})\s*;`).FindAllStringSubmatch(block, -1) {
			tokens[m[1]] = m[2]
		}
		return tokens
	}
	light = read(rest[l[2]:l[3]], "light")
	dark = read(css[d[2]:d[3]], "dark")
	return light, dark, rest[:l[0]] + rest[l[1]:]
}

// cssThemes returns the colours in effect in each scheme, as the browser sees
// them: the dark one is the light one overridden by the dark block.
func cssThemes(t *testing.T) (map[string]map[string]string, string) {
	t.Helper()
	light, dark, rest := cssTokens(t)
	both := maps.Clone(light)
	maps.Copy(both, dark)
	return map[string]map[string]string{"light": light, "dark": both}, rest
}

// Every colour has its dark value; only a registration plate looks like a real
// one in both schemes. A token only the dark block knows is a typing mistake.
func TestDarkTokensComplete(t *testing.T) {
	light, dark, _ := cssTokens(t)
	for name := range light {
		if _, ok := dark[name]; !ok && !strings.HasPrefix(name, "--plate-") {
			t.Errorf("app.css: no dark value for %s", name)
		}
	}
	for name := range dark {
		if _, ok := light[name]; !ok {
			t.Errorf("app.css: dark token %s is not in the light block", name)
		}
	}
}

// luminance is the WCAG relative luminance of an "rrggbb" colour.
func luminance(hex string) float64 {
	channel := func(s string) float64 {
		v, _ := strconv.ParseUint(s, 16, 8)
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(hex[0:2]) + 0.7152*channel(hex[2:4]) + 0.0722*channel(hex[4:6])
}

func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestContrast(t *testing.T) {
	if got := contrast("000000", "ffffff"); math.Abs(got-21) > 0.01 {
		t.Fatalf("contrast(black, white) = %.2f, want 21", got)
	}
	themes, _ := cssThemes(t)
	for scheme, tokens := range themes {
		t.Run(scheme, func(t *testing.T) { testContrast(t, tokens) })
	}
}

func testContrast(t *testing.T, tokens map[string]string) {
	check := func(min float64, fg string, backgrounds ...string) {
		for _, bg := range backgrounds {
			f, b := tokens[fg], tokens[bg]
			if f == "" || b == "" {
				t.Errorf("app.css: missing token %s or %s", fg, bg)
				continue
			}
			if got := contrast(f, b); got < min {
				t.Errorf("%s on %s: %.2f:1, want at least %.1f:1", fg, bg, got, min)
			}
		}
	}
	for _, fg := range []string{"--text", "--text-2", "--accent-text"} {
		check(4.5, fg, "--bg", "--card", "--side", "--fill")
	}
	check(4.5, "--accent-text", "--sel")
	check(4.5, "--danger", "--bg", "--card", "--fill")
	check(4.5, "--on-accent", "--accent", "--accent-hover")
	for _, s := range []string{"reserved", "issued", "free", "overdue", "blocked", "returned", "warn", "info"} {
		check(4.5, "--st-"+s, "--st-"+s+"-bg")
	}
	check(4.5, "--plate-text", "--plate-bg")
	check(3, "--focus", "--bg", "--card", "--side")
	check(3, "--control", "--bg", "--card")
}

// A dark theme must only need other token values.
func TestColoursOnlyInTokens(t *testing.T) {
	_, _, rest := cssTokens(t)
	colour := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?)\(|:\s*(white|black)\b`)
	for _, line := range strings.Split(rest, "\n") {
		// "#timeline" and other id selectors are not colours
		if m := colour.FindString(line); m != "" {
			t.Errorf("app.css: colour outside the :root blocks: %q in %q", m, strings.TrimSpace(line))
		}
	}
}

// A status background is too pale to be seen as a frame: borders and outlines
// use the status colour itself.
func TestFramesDoNotUseStatusBackgrounds(t *testing.T) {
	frame := regexp.MustCompile(`(?:border|outline)[\w-]*\s*:[^;"{}]*var\(--st-[\w-]+-bg\s*[,)]`)
	fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path, "static/vendor/") || strings.HasSuffix(path, ".png") {
			return err
		}
		b, err := assets.ReadFile(path)
		for _, m := range frame.FindAllString(string(b), -1) {
			t.Errorf("%s: %s", path, m)
		}
		return err
	})
}
