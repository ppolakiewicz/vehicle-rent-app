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

// "wolny" and "zajęty", "Anulowany" and "Spóźniony zwrot" must not share a
// background; a late rental has st-issued too, so st-overdue has to win.
func TestStatusBadgesDiffer(t *testing.T) {
	themes, rest := cssThemes(t)
	// rule returns the position of the class rule and the token of its background.
	rule := func(class string) (int, string) {
		m := regexp.MustCompile(`(?m)^\.` + class + `\s*\{[^}]*?background:\s*var\((--[\w-]+)\)`).FindStringSubmatchIndex(rest)
		if m == nil {
			t.Fatalf("app.css: no background for .%s", class)
		}
		return m[0], rest[m[2]:m[3]]
	}
	_, free := rule("st-free")
	issuedAt, issued := rule("st-issued")
	_, cancelled := rule("st-cancelled")
	overdueAt, overdue := rule("st-overdue")
	for scheme, tokens := range themes {
		if tokens[free] == tokens[issued] {
			t.Errorf("%s: st-free and st-issued share the background #%s", scheme, tokens[free])
		}
		if tokens[cancelled] == tokens[overdue] {
			t.Errorf("%s: st-cancelled and st-overdue share the background #%s", scheme, tokens[overdue])
		}
	}
	if overdueAt < issuedAt {
		t.Error("st-overdue must come after st-issued")
	}
}

// The dashboard with work for today and the forms for new records also have at
// most one primary button.
func TestOnePrimaryButtonWithWorkForToday(t *testing.T) {
	// The dashboard splits rentals by the current minute and day, so the test
	// runs on the fake clock of a synctest bubble, which stands still.
	synctest.Test(t, testOnePrimaryButtonWithWorkForToday)
}

func testOnePrimaryButtonWithWorkForToday(t *testing.T) {
	// the bubble starts at midnight UTC: move to noon, far from a day boundary
	time.Sleep(time.Until(time.Date(2000, 1, 3, 12, 0, 0, 0, time.Local)))
	s := sampleData(t)
	today := core.Now()
	for _, v := range []string{"1", "2"} {
		form := url.Values{"customer_id": {"1"}, "vehicle_id": {v}, "start_at": {core.FormatDT(today)}, "end_at": {core.FormatDT(today.AddDate(0, 0, 1))}, "billing": {"day"}, "day_rate": {"150"}}
		if w := do(s, "POST", "/rentals", form); w.Code != 303 {
			t.Fatalf("POST /rentals: %d %s", w.Code, w.Body.String())
		}
	}
	// one more vehicle, issued and due back today (the sample rentals are 1-3,
	// the two above 4 and 5)
	for _, st := range []struct {
		path string
		form url.Values
	}{
		{"/vehicles", url.Values{"kind": {"Quad"}, "make": {"CF Moto"}, "category_id": {"1"}, "active": {"1"}}},
		{"/rentals", url.Values{"customer_id": {"1"}, "vehicle_id": {"4"}, "start_at": {core.FormatDT(today.AddDate(0, 0, -1))}, "end_at": {core.FormatDT(today)}, "billing": {"day"}, "day_rate": {"150"}}},
		{"/rentals/6/issue", url.Values{"issued_at": {core.FormatDT(today.AddDate(0, 0, -1))}, "mileage_out": {"100"}, "fuel_out": {"Pełny"}, "deposit": {"0"}}},
	} {
		if w := do(s, "POST", st.path, st.form); w.Code != 303 {
			t.Fatalf("POST %s: %d", st.path, w.Code)
		}
	}
	for _, p := range []string{"/", "/rentals/new", "/customers/new", "/vehicles/new", "/equipment/new", "/prices/new"} {
		_, main, ok := strings.Cut(do(s, "GET", p, nil).Body.String(), "<main ")
		if !ok {
			t.Fatalf("GET %s: no <main>", p)
		}
		if p == "/" && !strings.Contains(main, ">Przyjmij zwrot</a>") {
			t.Fatal("dashboard: no return button for today's rental")
		}
		if p == "/" && !strings.Contains(main, ">Wydaj</a>") {
			t.Fatal("dashboard: no issue button for today's rental")
		}
		n := 0
		for _, m := range regexp.MustCompile(`<(?:a|button)\b[^>]*?class="([^"]*)"`).FindAllStringSubmatch(main, -1) {
			for _, c := range strings.Fields(m[1]) {
				switch c {
				case "primary":
					n++
				case "ok", "big":
					t.Errorf("GET %s: class %q", p, c)
				}
			}
		}
		if n > 1 {
			t.Errorf("GET %s: %d primary buttons", p, n)
		}
	}
}

// The Help promises a red frame around the late returns on the dashboard.
func TestOverdueCardHasRedFrame(t *testing.T) {
	s := sampleData(t)
	for _, st := range []struct {
		path string
		form url.Values
	}{
		{"/vehicles", url.Values{"kind": {"Quad"}, "make": {"CF Moto"}, "category_id": {"1"}, "active": {"1"}}},
		{"/rentals", url.Values{"customer_id": {"1"}, "vehicle_id": {"4"}, "start_at": {"2020-01-01T10:00"}, "end_at": {"2020-01-02T10:00"}, "billing": {"day"}, "day_rate": {"150"}}},
		{"/rentals/4/issue", url.Values{"issued_at": {"2020-01-01T10:00"}, "mileage_out": {"100"}, "fuel_out": {"Pełny"}, "deposit": {"0"}}},
	} {
		if w := do(s, "POST", st.path, st.form); w.Code != 303 {
			t.Fatalf("POST %s: %d", st.path, w.Code)
		}
	}
	body := do(s, "GET", "/", nil).Body.String()
	if !regexp.MustCompile(`<div class="card" style="border-color:var\(--st-overdue\)">\s*<h2 class="late">.*Spóźnione zwroty</h2>`).MatchString(body) {
		t.Error("dashboard: the late returns card has no frame in the overdue colour")
	}
}
