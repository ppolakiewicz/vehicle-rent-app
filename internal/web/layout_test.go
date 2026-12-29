package web

import (
	"regexp"
	"strings"
	"testing"
)

func TestMenuMarksCurrentPage(t *testing.T) {
	s := newServer(t)
	current := regexp.MustCompile(`<a [^>]*aria-current="page"[^>]*>(.*?)</a>`)
	for path, want := range map[string]string{
		"/": "Pulpit", "/calendar": "Kalendarz", "/search": "Wolne pojazdy",
		"/rentals": "Wypożyczenia", "/rentals/new": "Wypożyczenia", "/customers": "Klienci",
		"/vehicles": "Pojazdy", "/vehicles/new": "Pojazdy", "/equipment": "Wyposażenie",
		"/prices": "Cennik", "/settings": "Ustawienia", "/help": "Pomoc",
	} {
		body := do(s, "GET", path, nil).Body.String()
		found := current.FindAllStringSubmatch(body, -1)
		if len(found) != 1 || !strings.HasSuffix(found[0][1], want) {
			t.Errorf("GET %s: want one current menu item %q, got %q", path, want, found)
		}
	}
}

func TestLayoutSkipLinkAndVersionedAssets(t *testing.T) {
	s := newServer(t)
	body := do(s, "GET", "/", nil).Body.String()
	for _, want := range []string{
		`href="#main">Przejdź do treści</a>`,
		`<main id="main" tabindex="-1">`,
		`<nav class="side" aria-label="Menu główne">`,
		`href="/static/app.css?v=test"`,
		`src="/static/app.js?v=test"`,
		`aria-expanded="false" aria-controls="menu"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /: missing %s", want)
		}
	}
	for _, p := range []string{"/static/app.css?v=test", "/static/app.js?v=test"} {
		if w := do(s, "GET", p, nil); w.Code != 200 {
			t.Errorf("GET %s: %d", p, w.Code)
		}
	}
}

// The program follows the colour mode of Windows: the help says where to set
// it, in one entry, which the search then finds by "ciemny".
func TestHelpExplainsDarkMode(t *testing.T) {
	_, entry, ok := strings.Cut(do(newServer(t), "GET", "/help", nil).Body.String(), "<summary>Uruchamianie i zamykanie programu</summary>")
	if !ok {
		t.Fatal("help: no entry about starting the program")
	}
	entry, _, _ = strings.Cut(entry, "</details>")
	for _, want := range []string{"ciemny", "ustawień Windows", "Ustawienia → Personalizacja → Kolory"} {
		if !strings.Contains(entry, want) {
			t.Errorf("help: entry about starting the program lacks %q", want)
		}
	}
}
