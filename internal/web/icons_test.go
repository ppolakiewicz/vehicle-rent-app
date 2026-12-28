package web

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"vehicle-rent-app/internal/core"
)

// Pictures are SVG icons, not emoji or dingbats (their look depends on the
// Windows version).
func TestNoEmoji(t *testing.T) {
	emoji := regexp.MustCompile(`[\x{21A9}\x{25B8}\x{2600}-\x{27BF}\x{2B00}-\x{2BFF}\x{1F000}-\x{1FAFF}\x{FE0F}\x{FF0B}]`)
	check := func(path string, b []byte) {
		for i, line := range strings.Split(string(b), "\n") {
			if m := emoji.FindString(line); m != "" {
				t.Errorf("%s:%d: %q", path, i+1, m)
			}
		}
	}
	fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path, "static/vendor/") || strings.HasSuffix(path, ".png") {
			return err
		}
		b, err := assets.ReadFile(path)
		check(path, b)
		return err
	})
	sources, _ := filepath.Glob("*.go")
	for _, path := range sources {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		check(path, b)
	}
}

// Every icon used on a page has its symbol on that page and is hidden from
// screen readers.
func TestIconsHaveSymbols(t *testing.T) {
	s := sampleData(t)
	use := regexp.MustCompile(`<svg class="icon"( aria-hidden="true")?><use href="#([\w-]+)">`)
	for _, p := range samplePages {
		body := do(s, "GET", p, nil).Body.String()
		found := use.FindAllStringSubmatch(body, -1)
		if len(found) == 0 {
			t.Errorf("GET %s: no icons", p)
		}
		for _, m := range found {
			if m[1] == "" || !strings.Contains(body, `<symbol id="`+m[2]+`"`) {
				t.Errorf("GET %s: icon %q without aria-hidden or symbol", p, m[2])
			}
		}
	}
}

// At most one primary button on a page (the menu is outside <main>), and the
// importance of a button is not shown by its size or a second colour.
func TestOnePrimaryButtonPerPage(t *testing.T) {
	s := sampleData(t)
	class := regexp.MustCompile(`<(a|button)\b[^>]*?class="([^"]*)"`)
	button := regexp.MustCompile(`<(a|button)\b[^>]*>`)
	for _, p := range samplePages {
		_, main, ok := strings.Cut(do(s, "GET", p, nil).Body.String(), "<main ")
		if !ok {
			t.Fatalf("GET %s: no <main>", p)
		}
		var primary []string
		for _, m := range class.FindAllStringSubmatch(main, -1) {
			for _, c := range strings.Fields(m[2]) {
				switch c {
				case "primary":
					primary = append(primary, m[0])
				case "ok", "big":
					t.Errorf("GET %s: class %q in %s", p, c, m[0])
				}
			}
		}
		if len(primary) > 1 {
			t.Errorf("GET %s: %d primary buttons: %q (of %d controls)", p, len(primary), primary, len(button.FindAllString(main, -1)))
		}
	}
	for path, text := range map[string]string{"/rentals/2": "Wydaj pojazd</a>", "/rentals/3": "Przyjmij zwrot</a>"} {
		re := regexp.MustCompile(`<a class="btn primary" [^>]*>(<svg[^>]*><use[^>]*></use></svg>)? ?` + text)
		if !re.MatchString(do(s, "GET", path, nil).Body.String()) {
			t.Errorf("GET %s: %q is not the primary button", path, text)
		}
	}
}

func TestCalendarBlockLabel(t *testing.T) {
	s := sampleData(t)
	body := do(s, "GET", "/api/calendar", nil).Body.String()
	if !strings.Contains(body, `"content":"Blokada: Wymiana opon"`) {
		t.Errorf("block label: %s", body)
	}
}

func TestHelpDescribesNarrowMenu(t *testing.T) {
	s := newServer(t)
	body := do(s, "GET", "/help", nil).Body.String()
	if !strings.Contains(body, "W wąskim oknie menu otwiera przycisk <b>") {
		t.Error("help does not say how to open the menu in a narrow window")
	}
}

var samplePages = []string{"/", "/calendar", "/search?start=2030-02-01T10:00&end=2030-02-02T10:00&billing=day", "/rentals", "/rentals/1", "/rentals/2", "/rentals/3", "/rentals/new",
	"/rentals/2/issue", "/rentals/3/return", "/customers", "/customers/1", "/customers/1/edit", "/vehicles", "/vehicles/1", "/vehicles/1/edit",
	"/equipment", "/equipment/1/edit", "/prices", "/prices/1/edit", "/settings", "/help"}

// sampleData has a returned (1), a reserved (2) and an issued (3) rental, so
// that the pages show their buttons.
func sampleData(t *testing.T) *Server {
	t.Helper()
	s := newServer(t)
	post := func(path string, form url.Values) {
		t.Helper()
		if w := do(s, "POST", path, form); w.Code != 303 {
			t.Fatalf("POST %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	post("/prices", url.Values{"name": {"Osobowe"}, "day_rate": {"150"}, "hour_rate": {"25"}})
	for range 3 {
		post("/vehicles", url.Values{"kind": {"Quad"}, "make": {"CF Moto"}, "category_id": {"1"}, "active": {"1"}})
	}
	post("/equipment", url.Values{"name": {"Fotelik"}, "stock": {"1"}, "price": {"30"}, "active": {"1"}})
	post("/customers", url.Values{"kind": {"person"}, "first_name": {"Anna"}, "last_name": {"Nowak"}})
	for _, v := range []string{"1", "2", "3"} {
		post("/rentals", url.Values{"customer_id": {"1"}, "vehicle_id": {v}, "start_at": {"2030-01-01T10:00"}, "end_at": {"2030-01-02T10:00"}, "billing": {"day"}, "day_rate": {"150"}})
	}
	for _, id := range []string{"1", "3"} {
		post("/rentals/"+id+"/issue", url.Values{"issued_at": {"2030-01-01T10:00"}, "mileage_out": {"100"}, "fuel_out": {"Pełny"}, "deposit": {"0"}})
	}
	post("/rentals/1/return", url.Values{"returned_at": {"2030-01-02T10:00"}, "mileage_in": {"150"}, "fuel_in": {"Pełny"}, "deposit_returned": {"0"}})
	post("/vehicles/1/blocks", url.Values{"start_at": {core.FormatDT(core.Now().AddDate(0, 0, 1))}, "end_at": {core.FormatDT(core.Now().AddDate(0, 0, 2))}, "reason": {"Wymiana opon"}})
	return s
}
