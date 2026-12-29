package web

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// The row name of the calendar carries the registration number apart, so that
// the page can show it as a plate. Values go as they are: the page puts them in
// as text.
func TestCalendarRowNames(t *testing.T) {
	s := newServer(t)
	postAll(t, s,
		post{"/vehicles", url.Values{"kind": {"Quad"}, "make": {"Marka"}, "model": {"<b>x</b>"}, "reg_number": {"KR 1"}, "active": {"1"}}},
		post{"/vehicles", url.Values{"kind": {"Quad"}, "make": {"Toyota"}, "model": {"Yaris (biały)"}, "active": {"1"}}},
	)
	var d struct {
		Groups []struct{ Content, Reg string } `json:"groups"`
	}
	if err := json.Unmarshal(do(s, "GET", "/api/calendar", nil).Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, g := range d.Groups {
		got[g.Content] = g.Reg
	}
	if len(got) != 2 || got["Marka <b>x</b>"] != "KR 1" || got["Toyota Yaris (biały)"] != "" {
		t.Errorf("rows: %q", got)
	}
}

func TestCalendarPage(t *testing.T) {
	body := do(sampleData(t), "GET", "/calendar", nil).Body.String()
	// each status in the legend has its own icon, and the bars have a symbol to use
	legend := regexp.MustCompile(`<span class="badge st-[\w-]+"><svg class="icon" aria-hidden="true"><use href="#i-([\w-]+)"></use></svg> ([^<]+)</span>`)
	var got []string
	for _, m := range legend.FindAllStringSubmatch(body, -1) {
		got = append(got, m[1]+" "+m[2])
		if !strings.Contains(body, `<symbol id="i-`+m[1]+`"`) {
			t.Errorf("no symbol %q", m[1])
		}
	}
	if want := "clock Rezerwacja,key-round Wydany,triangle-alert Spóźniony zwrot,check Zwrócony,wrench Blokada (serwis)"; strings.Join(got, ",") != want {
		t.Errorf("legend: %q", got)
	}
	wantAll(t, "/calendar", body,
		`>Wcześniej</button>`, `>Później</button>`,
		`role="status">Wczytywanie kalendarza…</div>`,
		`Nie udało się wczytać kalendarza. Odśwież stronę klawiszem F5.`,
		`<a href="/rentals?status=">Lista wypożyczeń</a>`)
	if n := strings.Count(body, `aria-pressed="false"`); n != 4 {
		t.Errorf("%d range buttons with aria-pressed", n)
	}
}

// The link under the calendar opens a list which has the returned rentals too.
func TestCalendarListLinkShowsReturned(t *testing.T) {
	s := sampleData(t)
	m := regexp.MustCompile(`<a href="([^"]*)">Lista wypożyczeń</a>`).FindStringSubmatch(get(t, s, "/calendar"))
	if m == nil {
		t.Fatal("no link")
	}
	list := get(t, s, m[1])
	for _, id := range []string{"1", "2", "3"} {
		if !strings.Contains(list, rental(t, s, id).Number) {
			t.Errorf("GET %s: no rental %s", m[1], id)
		}
	}
}

// Help quotes the screen: each quotation must be what the program shows.
func TestHelpQuotesScreen(t *testing.T) {
	body := do(newServer(t), "GET", "/help", nil).Body.String()
	wantAll(t, "/help", body,
		"Fotelik: chcesz 2 szt., wolnych w tym terminie 1.",
		"Pojazd dostępny w tym terminie.",
		"Popraw zaznaczone pola.",
		"wymagane: wybierz z listy albo wpisz nowego",
		"<b>Wcześniej</b>", "<b>Później</b>",
		"U klientów: 1 · Rezerwacje: 3 · Pojazdy: 4",
		"po terminie",
		"Zapisano klienta.",
	)
	if strings.Contains(body, "brak wyposażenia</b>") {
		t.Error("help quotes a message the screen does not show")
	}
	legend := regexp.MustCompile(`<span class="badge st-[\w-]+"><svg class="icon" aria-hidden="true"><use href="#i-([\w-]+)">`)
	found := map[string]bool{}
	for _, m := range legend.FindAllStringSubmatch(body, -1) {
		found[m[1]] = true
	}
	for _, icon := range []string{"clock", "key-round", "triangle-alert", "check", "wrench"} {
		if !found[icon] {
			t.Errorf("help: no status icon %q", icon)
		}
	}
}
