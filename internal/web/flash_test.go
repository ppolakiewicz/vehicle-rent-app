package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"vehicle-rent-app/internal/core"
)

// after sends the form and returns the message shown on the page it leads to,
// and that page loaded once more.
func after(t *testing.T, s *Server, path string, form url.Values) (class, text, again string) {
	t.Helper()
	w := do(s, "POST", path, form)
	if w.Code != 303 {
		t.Fatalf("POST %s: %d %s", path, w.Code, w.Body.String())
	}
	to := w.Header().Get("Location")
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+to, nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	page := httptest.NewRecorder()
	s.ServeHTTP(page, req)
	_, main, _ := strings.Cut(page.Body.String(), `<main id="main" tabindex="-1">`)
	main = strings.TrimSpace(main)
	rest, ok := strings.CutPrefix(main, `<div class="`)
	if !ok {
		t.Fatalf("POST %s: no message on %s", path, to)
	}
	class, rest, _ = strings.Cut(rest, `">`)
	text, _, _ = strings.Cut(rest, `</div>`)
	cleared := false
	for _, c := range page.Result().Cookies() {
		cleared = cleared || c.Name == "flash" && c.MaxAge < 0
	}
	if !cleared {
		t.Errorf("POST %s: message not removed", path)
	}
	return class, text, do(s, "GET", to, nil).Body.String()
}

func TestMessageKinds(t *testing.T) {
	s := sampleData(t)
	backupErr := errors.New("dysk pełny")
	s.opt.Backup = func() (string, error) { return "kopia.db", backupErr }
	// vehicle 2 has reservation 2; a second reservation of it, issued first,
	// makes it busy
	rent := url.Values{"customer_id": {"1"}, "vehicle_id": {"2"}, "start_at": {"2030-03-01T10:00"}, "end_at": {"2030-03-02T10:00"}, "billing": {"day"}, "day_rate": {"150"}}
	const icon = `<svg class="icon" aria-hidden="true"><use href="#i-triangle-alert"></use></svg> `
	check := func(path string, form url.Values, wantClass, wantText string) {
		t.Helper()
		class, text, again := after(t, s, path, form)
		if class != wantClass || !strings.Contains(text, wantText) {
			t.Errorf("POST %s: %q %q, want %q with %q", path, class, text, wantClass, wantText)
		}
		if got := strings.HasPrefix(text, icon); got != (wantClass != "flash") {
			t.Errorf("POST %s: icon %v", path, got)
		}
		if strings.Contains(again, wantText) {
			t.Errorf("POST %s: message still there on the next page", path)
		}
	}
	check("/customers/1/delete", url.Values{}, "alert", "Nie można usunąć – klient")
	check("/vehicles/1/delete", url.Values{}, "alert", "Nie można usunąć – pojazd")
	check("/vehicles/2/blocks", url.Values{"start_at": {"2030-05-02T10:00"}, "end_at": {"2030-05-01T10:00"}}, "alert", "Koniec musi być po początku.")
	check("/settings/backup", url.Values{}, "alert", "Nie udało się zrobić kopii: dysk pełny")
	backupErr = nil
	check("/settings/backup", url.Values{}, "flash", "Zrobiono kopię zapasową: kopia.db")
	check("/customers/1", url.Values{"kind": {"person"}, "last_name": {"Nowak"}}, "flash", "Zapisano klienta.")
	check("/vehicles/2/blocks", url.Values{"start_at": {"2030-01-01T12:00"}, "end_at": {"2030-01-01T14:00"}}, "warnbox", "w tym czasie jest wypożyczenie")
	check("/vehicles/2/blocks", url.Values{"start_at": {"2030-06-01T10:00"}, "end_at": {"2030-06-02T10:00"}}, "flash", "Dodano blokadę.")
	check("/rentals/3/return", url.Values{"returned_at": {core.FormatDT(core.Now().AddDate(10, 0, 0))}, "mileage_in": {"200"}, "fuel_in": {"Pełny"}, "deposit_returned": {"0"}}, "flash", "Zwrot zapisany.")
	check("/rentals/3/cancel", url.Values{}, "alert", "Anulować można tylko rezerwację")
	check("/rentals/3/issue", url.Values{"issued_at": {"2030-01-01T10:00"}}, "alert", "Pojazd został już wydany")

	// issue of an occupied vehicle
	postAll(t, s, post{"/rentals", rent},
		post{"/rentals/4/issue", url.Values{"issued_at": {"2030-01-01T11:00"}, "mileage_out": {"100"}, "fuel_out": {"Pełny"}, "deposit": {"0"}}})
	check("/rentals/2/issue", url.Values{"issued_at": {"2030-01-01T10:00"}, "mileage_out": {"100"}, "fuel_out": {"Pełny"}, "deposit": {"0"}}, "alert", "Nie można wydać – pojazd jest w tym czasie zajęty")
}
