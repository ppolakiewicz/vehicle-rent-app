package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"vehicle-rent-app/internal/core"
)

// Each of the three vehicle dates says "po terminie" only when it is past, on
// the page of the vehicle and (inspection and OC) on the list.
func TestEveryPastDateSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2000, 1, 3, 12, 0, 0, 0, time.Local)))
		day := func(days int) string { return core.Today().AddDate(0, 0, days).Format(core.DateLayout) }
		for _, field := range []string{"inspection_due", "oc_due", "ac_due"} {
			for _, days := range []int{-400, -1, 0, 1} {
				s := newServer(t)
				postAll(t, s, post{"/vehicles", url.Values{"kind": {"Quad"}, "make": {"M"}, "active": {"1"}, field: {day(days)}}})
				shown := core.HumanDate(day(days))
				for _, path := range []string{"/vehicles", "/vehicles/1"} {
					if path == "/vehicles" && field == "ac_due" {
						continue // the list has no AC column
					}
					body := get(t, s, path)
					want := 0
					if days < 0 {
						want = 1
						wantAll(t, path, body, shown+` <span class="nowrap">po terminie</span>`)
					}
					if n := strings.Count(body, "po terminie"); n != want {
						t.Errorf("%s, %s in %d days: %d × po terminie, want %d", path, field, days, n, want)
					}
				}
			}
		}
	})
}

// Every refusal of an operation is shown as a refusal, not as a confirmation.
func TestEveryRefusalIsRed(t *testing.T) {
	s := sampleData(t) // 1 returned, 2 reserved, 3 issued
	s.opt.OpenFolder = func(string) error { return errors.New("brak programu") }
	refused := func(method, path, text string) {
		t.Helper()
		var form url.Values
		if method == "POST" {
			form = url.Values{}
		}
		w := do(s, method, path, form)
		if w.Code != 303 {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+w.Header().Get("Location"), nil)
		for _, c := range w.Result().Cookies() {
			req.AddCookie(c)
		}
		page := httptest.NewRecorder()
		s.ServeHTTP(page, req)
		want := `<div class="alert"><svg class="icon" aria-hidden="true"><use href="#i-triangle-alert"></use></svg> ` + text
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("%s %s: no red message %q", method, path, text)
		}
	}
	refused("GET", "/rentals/1/edit", "Zakończonego lub anulowanego")
	refused("POST", "/rentals/1", "Tego wypożyczenia nie można już zmieniać.")
	refused("GET", "/rentals/3/issue", "Pojazd został już wydany")
	refused("POST", "/rentals/3/issue", "Pojazd został już wydany")
	refused("GET", "/rentals/2/return", "Zwrot jest możliwy tylko")
	refused("POST", "/rentals/2/return", "Zwrot jest możliwy tylko")
	refused("POST", "/rentals/3/cancel", "Anulować można tylko rezerwację")
	refused("POST", "/customers/1/delete", "Nie można usunąć – klient")
	refused("POST", "/vehicles/1/delete", "Nie można usunąć – pojazd")
	postAll(t, s, post{"/rentals", rentalForm(url.Values{"eq_1": {"1"}})}) // the child seat is now in use
	refused("POST", "/equipment/1/delete", "Nie można usunąć – to wyposażenie")
	refused("POST", "/settings/backup", "Kopie zapasowe nie są dostępne.")
	refused("POST", "/settings/open-folder", "Nie udało się otworzyć folderu: brak programu")

	postAll(t, s, post{"/rentals/2/cancel", url.Values{}},
		post{"/vehicles/2/blocks", url.Values{"start_at": {"2030-01-01T10:00"}, "end_at": {"2030-01-02T10:00"}}})
	refused("POST", "/rentals/2/restore", "Nie można przywrócić")
}

// The message comes from a cookie: its text is never HTML and an unknown kind
// shows nothing.
func TestMessageCookieCannotInjectHTML(t *testing.T) {
	s := newServer(t)
	for cookie, want := range map[string]string{
		"done:%3Cimg+src%3Dx%3E":    `<div class="flash">&lt;img src=x&gt;</div>`,
		"refused:%22%3E%3Cimg+x%3E": `&#34;&gt;&lt;img x&gt;</div>`,
		"warning:%3Cimg+x%3E":       `&lt;img x&gt;</div>`,
		"<img>:tekst":               "",
		"nieznany:tekst":            "",
		"tekst":                     "",
	} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/equipment", nil)
		req.Header.Set("Cookie", "flash="+cookie)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		body := w.Body.String()
		if strings.Contains(body, "<img") {
			t.Errorf("cookie %q: HTML on the page", cookie)
		}
		if want != "" {
			wantAll(t, cookie, body, want)
		} else if strings.Contains(body, "tekst</div>") {
			t.Errorf("cookie %q: message shown", cookie)
		}
	}
}

// The quotations in Help are what the screens really show (the counterpart of
// TestHelpQuotesScreen, which reads Help only).
func TestScreensShowWhatHelpQuotes(t *testing.T) {
	s := sampleData(t)
	postAll(t, s, post{"/equipment/1", url.Values{"name": {"Fotelik"}, "stock": {"1"}, "price": {"30"}, "active": {"1"}}})
	quote := do(s, "POST", "/rentals/quote", rentalForm(url.Values{"eq_1": {"2"}})).Body.String()
	wantAll(t, "quote", quote, "Fotelik: chcesz 2 szt., wolnych w tym terminie 1.")
	wantAll(t, "quote", do(s, "POST", "/rentals/quote", rentalForm(nil)).Body.String(), "Pojazd dostępny w tym terminie.")
	wantAll(t, "/rentals/new", get(t, s, "/rentals/new"), "wymagane: wybierz z listy albo wpisz nowego")
	wantAll(t, "form with errors", do(s, "POST", "/customers", url.Values{}).Body.String(), "Popraw zaznaczone pola.")
}

// prices_typed only tells the script what to do with the prices: whatever the
// request carries, the stored rental is the same and the page holds no HTML.
func TestPricesTypedIsNotSavedNorInjected(t *testing.T) {
	s := sampleData(t)
	values := []string{"", "1", "0", "true", `"><script>alert(1)</script>`, strings.Repeat("9", 10000)}
	save := func(path, v string) int {
		t.Helper()
		return do(s, "POST", path, url.Values{"customer_id": {"1"}, "vehicle_id": {"2"}, "start_at": {"2031-01-01T10:00"},
			"end_at": {"2031-01-02T10:00"}, "billing": {"day"}, "day_rate": {"77"}, "prices_typed": {v}}).Code
	}
	if code := save("/rentals", ""); code != 303 {
		t.Fatalf("new rental: %d", code)
	}
	want, err := s.st.Rental(4)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range values {
		if code := save("/rentals/4", v); code != 303 {
			t.Errorf("prices_typed %.20q: %d", v, code)
		}
		got, err := s.st.Rental(4)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("prices_typed %.20q changed the rental: %+v, want %+v", v, got, want)
		}
		if body := do(s, "POST", "/rentals", url.Values{"prices_typed": {v}}).Body.String(); strings.Contains(body, "<script>alert") {
			t.Errorf("prices_typed %.20q: HTML on the page", v)
		}
	}
}
