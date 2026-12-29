package web

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"vehicle-rent-app/internal/core"
)

func TestVehicleName(t *testing.T) {
	for _, c := range []struct{ name, reg, want string }{
		{"Toyota Yaris (KR 12345)", "KR 12345", `Toyota Yaris <span class="plate">KR 12345</span>`},
		{"Toyota Yaris (biały)", "", `Toyota Yaris (biały)`},
		{"Toyota Yaris (biały) (KR 1)", "KR 1", `Toyota Yaris (biały) <span class="plate">KR 1</span>`},
		{" (KR 1)", "KR 1", `<span class="plate">KR 1</span>`},
		{"<b>x</b> (<i>)", "<i>", `&lt;b&gt;x&lt;/b&gt; <span class="plate">&lt;i&gt;</span>`},
		{"<b>x</b>", "", `&lt;b&gt;x&lt;/b&gt;`},
	} {
		if got := string(vehicleName(c.name, c.reg)); got != c.want {
			t.Errorf("vehicleName(%q, %q) = %q, want %q", c.name, c.reg, got, c.want)
		}
	}
}

// postAll sends forms which must all be accepted.
func postAll(t *testing.T, s *Server, steps ...struct {
	path string
	form url.Values
}) {
	t.Helper()
	for _, st := range steps {
		if w := do(s, "POST", st.path, st.form); w.Code != 303 {
			t.Fatalf("POST %s: %d %s", st.path, w.Code, w.Body.String())
		}
	}
}

type post = struct {
	path string
	form url.Values
}

// workDay has a vehicle with a plate in every section of the dashboard: 1 late
// return, 2 pickup today, 3 return today, 4 upcoming; vehicle 1 has a past
// inspection, an OC due today and an AC due tomorrow. It must run on the fake
// clock of a synctest bubble.
func workDay(t *testing.T) *Server {
	t.Helper()
	// the bubble starts at midnight UTC: move to noon, far from a day boundary
	time.Sleep(time.Until(time.Date(2000, 1, 3, 12, 0, 0, 0, time.Local)))
	s := newServer(t)
	now := core.Now()
	at := func(days int) string { return core.FormatDT(now.AddDate(0, 0, days)) }
	day := func(days int) string { return now.AddDate(0, 0, days).Format(core.DateLayout) }
	postAll(t, s, post{"/customers", url.Values{"kind": {"person"}, "last_name": {"<b>x</b>"}}})
	for i, reg := range []string{"KR 1", "KR 2", "KR 3", "KR 4"} {
		f := url.Values{"kind": {"Quad"}, "make": {"Marka"}, "model": {"<b>x</b>"}, "reg_number": {reg}, "active": {"1"}}
		if i == 0 {
			f.Set("inspection_due", day(-1))
			f.Set("oc_due", day(0))
			f.Set("ac_due", day(1))
		}
		postAll(t, s, post{"/vehicles", f})
	}
	rent := func(vehicle string, from, to int) post {
		return post{"/rentals", url.Values{"customer_id": {"1"}, "vehicle_id": {vehicle}, "start_at": {at(from)}, "end_at": {at(to)}, "billing": {"day"}, "day_rate": {"150"}}}
	}
	issue := func(id string, when int) post {
		return post{"/rentals/" + id + "/issue", url.Values{"issued_at": {at(when)}, "mileage_out": {"100"}, "fuel_out": {"Pełny"}, "deposit": {"0"}}}
	}
	postAll(t, s,
		rent("1", -3, -1), issue("1", -3),
		rent("2", 0, 2),
		rent("3", -1, 0), issue("3", -1),
		rent("4", 2, 3),
	)
	return s
}

func get(t *testing.T, s *Server, path string) string {
	t.Helper()
	w := do(s, "GET", path, nil)
	if w.Code != 200 {
		t.Fatalf("GET %s: %d", path, w.Code)
	}
	_, main, ok := strings.Cut(w.Body.String(), "<main ")
	if !ok {
		t.Fatalf("GET %s: no <main>", path)
	}
	return main
}

func wantAll(t *testing.T, where, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("%s: missing %q", where, w)
		}
	}
}

func TestPlatesAndEscaping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := workDay(t)
		for path, regs := range map[string][]string{
			"/":            {"KR 1", "KR 2", "KR 3", "KR 4"},
			"/rentals":     {"KR 1", "KR 2", "KR 3", "KR 4"},
			"/vehicles":    {"KR 1", "KR 4"},
			"/vehicles/1":  {"KR 1"},
			"/rentals/1":   {"KR 1"},
			"/customers/1": {"KR 1", "KR 4"},
			"/search?start=2030-02-01T10:00&end=2030-02-02T10:00&billing=day": {"KR 2"},
		} {
			body := get(t, s, path)
			for _, reg := range regs {
				wantAll(t, path, body, `Marka &lt;b&gt;x&lt;/b&gt; <span class="plate">`+reg+`</span>`)
			}
			if strings.Contains(body, "<b>x</b>") {
				t.Errorf("%s: unescaped name", path)
			}
		}
		if body := get(t, s, "/customers"); strings.Contains(body, "<b>x</b>") {
			t.Error("/customers: unescaped name")
		}
		// each dashboard section on its own, so that one plate cannot stand for another
		body := get(t, s, "/")
		parts := regexp.MustCompile(`<h2[ >]`).Split(body, -1)
		if len(parts) != 6 {
			t.Fatalf("dashboard: %d sections", len(parts)-1)
		}
		for i, reg := range []string{"KR 1", "KR 2", "KR 3", "KR 4", "KR 1"} {
			wantAll(t, "dashboard section "+reg, parts[i+1], `<span class="plate">`+reg+`</span>`)
		}
	})
}

func TestDashboardOrderAndSummary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		body := get(t, workDay(t), "/")
		last := -1
		for _, want := range []string{
			`<a href="/rentals?status=issued">U klientów: 2</a> · <a href="/rentals?status=reserved">Rezerwacje: 2</a> · <a href="/vehicles">Pojazdy: 4</a>`,
			"Spóźnione zwroty", "Do wydania dziś", "Zwroty dziś", "Najbliższe rezerwacje", "Przeglądy i ubezpieczenia",
		} {
			i := strings.Index(body, want)
			if i < 0 || i < last {
				t.Errorf("dashboard: %q missing or out of order", want)
			}
			last = i
		}
	})
}

func TestPastDatesSaySo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := workDay(t)
		past := core.HumanDate(core.Today().AddDate(0, 0, -1).Format(core.DateLayout))
		for _, path := range []string{"/vehicles", "/vehicles/1"} {
			body := get(t, s, path)
			wantAll(t, path, body, past+` <span class="nowrap">po terminie</span>`)
			// today and tomorrow are not past
			if n := strings.Count(body, "po terminie"); n != 1 {
				t.Errorf("%s: %d × po terminie", path, n)
			}
		}
	})
}

// Every control of the pages with lists and cards has an accessible name, and
// fields the server requires say so.
func TestListPagesLabels(t *testing.T) {
	s := sampleData(t)
	label := regexp.MustCompile(`<label for="([\w-]+)">([^<]*)(<span class="req">wymagane</span>)?`)
	control := regexp.MustCompile(`<(?:input|select|textarea)\b[^>]*>`)
	for path, required := range map[string]string{
		"/rentals": "", "/customers": "", "/vehicles/1": "f-start_at f-end_at", "/search": "f-start f-end",
	} {
		body := get(t, s, path)
		labels := map[string]bool{}
		var req []string
		for _, m := range label.FindAllStringSubmatch(body, -1) {
			labels[m[1]] = true
			if m[3] != "" {
				req = append(req, m[1])
			}
		}
		if got := strings.Join(req, " "); got != required {
			t.Errorf("%s: required %q, want %q", path, got, required)
		}
		for _, c := range control.FindAllString(body, -1) {
			if strings.Contains(c, `type="hidden"`) || strings.Contains(c, `type="radio"`) || strings.Contains(c, "aria-label=") {
				continue
			}
			m := regexp.MustCompile(` id="([\w-]+)"`).FindStringSubmatch(c)
			if m == nil || !labels[m[1]] {
				t.Errorf("%s: no name for %s", path, c)
			}
		}
	}
	wantAll(t, "/search", get(t, s, "/search"), `role="group" aria-labelledby="f-billing-label"`, `id="f-billing-label">Rozliczenie<`)
}

func TestTablesScrollAndNameColumns(t *testing.T) {
	s := sampleData(t)
	for _, path := range []string{"/rentals", "/rentals/1", "/customers", "/customers/1", "/vehicles", "/vehicles/1", "/equipment", "/prices",
		"/search?start=2030-02-01T10:00&end=2030-02-02T10:00&billing=day"} {
		body := get(t, s, path)
		tables := strings.Count(body, `<table class="list">`)
		wrapped := len(regexp.MustCompile(`<div class="table-scroll" tabindex="0" role="region" aria-label="[^"]+">\s*<table class="list">`).FindAllString(body, -1))
		if tables != wrapped {
			t.Errorf("%s: %d tables, %d in a scroll region", path, tables, wrapped)
		}
		if strings.Contains(body, "<th></th>") || regexp.MustCompile(`<thead><tr><th>|</th><th>`).MatchString(body) {
			t.Errorf("%s: column header without scope or name", path)
		}
	}
}
