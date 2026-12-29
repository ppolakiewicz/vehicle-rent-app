package web

import (
	"math/rand"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"vehicle-rent-app/internal/store"
)

// Equipment 1 (the child seat of sampleData) as the owner leaves it when it is
// no longer offered.
func withdraw(t *testing.T, s *Server, stock string) {
	t.Helper()
	postAll(t, s, post{"/equipment/1", url.Values{"name": {"Fotelik"}, "stock": {stock}, "price": {"30"}}})
}

func setStock(t *testing.T, s *Server, stock string) {
	t.Helper()
	postAll(t, s, post{"/equipment/1", url.Values{"name": {"Fotelik"}, "stock": {stock}, "price": {"30"}, "active": {"1"}}})
}

var eqInput = regexp.MustCompile(`name="(eqp?_\d+)" value="([^"]*)"`)

// sent is the edit form of a rental as the browser would send it back.
func sent(t *testing.T, s *Server, id string, change url.Values) url.Values {
	t.Helper()
	body := get(t, s, "/rentals/"+id+"/edit")
	rt := rental(t, s, id)
	f := url.Values{"id": {id}, "customer_id": {"1"}, "vehicle_id": {strconv.FormatInt(rt.VehicleID, 10)},
		"start_at": {rt.StartAt}, "end_at": {rt.EndAt}, "billing": {rt.Billing}, "day_rate": {"150"}, "hour_rate": {"25"}, "km_rate": {"0"}, "deposit": {"0"}}
	for _, m := range eqInput.FindAllStringSubmatch(body, -1) {
		f.Set(m[1], m[2])
	}
	for k, v := range change {
		f[k] = v
	}
	return f
}

func rental(t *testing.T, s *Server, id string) store.Rental {
	t.Helper()
	n, _ := strconv.ParseInt(id, 10, 64)
	rt, err := s.st.Rental(n)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

// seats is "quantity x unit price" of the rental's equipment.
func seats(t *testing.T, s *Server, id string) []string {
	t.Helper()
	var out []string
	for _, e := range rental(t, s, id).Equipment {
		out = append(out, strconv.FormatInt(e.Quantity, 10)+"x"+strconv.FormatInt(e.UnitPrice, 10))
	}
	return out
}

// seatsAt books two child seats at 45 zł on the new rental 4.
func seatsAt(t *testing.T) *Server {
	t.Helper()
	s := sampleData(t)
	setStock(t, s, "2")
	postAll(t, s, post{"/rentals", rentalForm(url.Values{"eq_1": {"2"}, "eqp_1": {"45"}})})
	return s
}

const mark = `<span class="name">Fotelik <span class="muted">(wycofane)`

// The item is withdrawn while the form is open: the message keeps its field.
func TestWithdrawnWhileTheFormIsOpen(t *testing.T) {
	for _, stock := range []string{"0", "1"} {
		s := sampleData(t)
		withdraw(t, s, stock)
		if stock == "0" {
			body := rejected(t, s, "/rentals", rentalForm(url.Values{"eq_1": {"1"}, "eqp_1": {"30,00"}}), "eq_1")
			wantAll(t, "shortage", body, mark, "Brakuje wyposażenia w tym terminie.")
			keeps(t, body, map[string]string{"eq_1": "1", "eqp_1": "30,00"})
		}
		for name, form := range map[string]url.Values{
			"eqp_1": {"eq_1": {"1"}, "eqp_1": {"tanio"}},
			"eq_1":  {"eq_1": {"1e0"}, "eqp_1": {""}},
		} {
			fields := []string{name}
			if name == "eqp_1" && stock == "0" {
				fields = append(fields, "eq_1") // and there is none left
			}
			body := rejected(t, s, "/rentals", rentalForm(form), fields...)
			wantAll(t, name, body, mark)
		}
		// a price alone is data of the form too
		body := rejected(t, s, "/rentals", rentalForm(url.Values{"eq_1": {"0"}, "eqp_1": {"30,00"}, "km_limit": {"0"}}), "km_limit")
		wantAll(t, "price only", body, mark)
	}
}

func TestNewRentalDoesNotOfferWithdrawn(t *testing.T) {
	s := sampleData(t)
	withdraw(t, s, "1")
	if body := get(t, s, "/rentals/new"); strings.Contains(body, "Fotelik") {
		t.Error("a new rental offers the withdrawn item")
	}
	// nor does the edit of a rental which never had it
	if body := get(t, s, "/rentals/2/edit"); strings.Contains(body, "Fotelik") {
		t.Error("a rental without it offers the withdrawn item")
	}
}

func TestEditKeepsWithdrawnEquipment(t *testing.T) {
	for _, stock := range []string{"2", "0"} {
		for _, issued := range []bool{false, true} {
			s := seatsAt(t)
			if issued {
				postAll(t, s, post{"/rentals/4/issue", url.Values{"issued_at": {"2031-01-01T10:00"}, "mileage_out": {"1"}, "deposit": {"0"}}})
			}
			withdraw(t, s, stock)

			body := get(t, s, "/rentals/4/edit")
			wantAll(t, "edit", body, mark, `name="eq_1" value="2"`, `name="eqp_1" value="45,00"`,
				"Fotelik<br>", "2 szt. × 45,00 zł", "Pojazd dostępny w tym terminie.")
			if strings.Contains(body, `max="`+stock+`" name="eq_1"`) {
				t.Error("the browser would block saving what the rental has")
			}
			quote := do(s, "POST", "/rentals/quote", sent(t, s, "4", nil)).Body.String()
			wantAll(t, "live quote", quote, "Fotelik", "2 szt. × 45,00 zł")
			if strings.Contains(quote, "chcesz") {
				t.Errorf("stock %s: live quote reports a shortage: %s", stock, quote)
			}

			postAll(t, s, post{"/rentals/4", sent(t, s, "4", url.Values{"notes": {"uwaga"}})})
			if got := seats(t, s, "4"); !slices.Equal(got, []string{"2x4500"}) {
				t.Errorf("stock %s issued %v: saved without changes: %v", stock, issued, got)
			}

			// an error elsewhere must not lose a typed zero
			body = rejected(t, s, "/rentals/4", sent(t, s, "4", url.Values{"eq_1": {"0"}, "km_limit": {"0"}}), "km_limit")
			wantAll(t, "zero", body, mark, `name="eq_1" value="0"`)

			postAll(t, s, post{"/rentals/4", sent(t, s, "4", url.Values{"eq_1": {"0"}})})
			if got := seats(t, s, "4"); got != nil {
				t.Errorf("stock %s issued %v: zero kept %v", stock, issued, got)
			}
			if strings.Contains(get(t, s, "/rentals/4/edit"), "Fotelik") {
				t.Error("the removed item is offered again")
			}
		}
	}
}

// What the rental has stays saveable; anything more is checked as usual.
// The fake clock keeps the rentals in the future whenever the test runs.
func TestWithdrawnEquipmentLimits(t *testing.T) { synctest.Test(t, testWithdrawnEquipmentLimits) }

func testWithdrawnEquipmentLimits(t *testing.T) {
	other := url.Values{"vehicle_id": {"3"}, "start_at": {"2031-01-02T12:00"}, "end_at": {"2031-01-03T10:00"}, "eq_1": {"2"}}

	s := seatsAt(t)
	postAll(t, s, post{"/rentals", rentalForm(other)})
	withdraw(t, s, "0")
	// more pieces than it has
	rejected(t, s, "/rentals/4", sent(t, s, "4", url.Values{"eq_1": {"3"}}), "eq_1")
	// a longer period into the time when another rental has them
	body := rejected(t, s, "/rentals/4", sent(t, s, "4", url.Values{"end_at": {"2031-01-02T18:00"}}), "eq_1")
	wantAll(t, "extension", body, "Fotelik: chcesz 2 szt., wolnych w tym terminie 0.")
	// a longer period into free time, fewer pieces
	postAll(t, s,
		post{"/rentals/4", sent(t, s, "4", url.Values{"end_at": {"2031-01-02T11:00"}})},
		post{"/rentals/4", sent(t, s, "4", url.Values{"eq_1": {"1"}})},
	)
	if got := seats(t, s, "4"); !slices.Equal(got, []string{"1x4500"}) {
		t.Errorf("after the changes: %v", got)
	}

	// offered again: the ordinary rule
	setStock(t, s, "0")
	rejected(t, s, "/rentals/4", sent(t, s, "4", nil), "eq_1")
}

// Random edits of two rentals: a save never gives a rental more pieces than it
// had or than are in stock, and newly claimed time stays within them too.
// The fake clock keeps the rentals in the future whenever the test runs.
func TestWithdrawnEquipmentNeverGrows(t *testing.T) {
	synctest.Test(t, testWithdrawnEquipmentNeverGrows)
}

func testWithdrawnEquipmentNeverGrows(t *testing.T) {
	at := func(h int) string { return "2031-01-0" + strconv.Itoa(1+h/24) + "T" + pad2(h%24) + ":00" }
	for seed := range int64(20) {
		rnd := rand.New(rand.NewSource(seed))
		s := seatsAt(t)
		postAll(t, s, post{"/rentals", rentalForm(url.Values{"vehicle_id": {"3"}, "start_at": {"2031-01-03T10:00"}, "end_at": {"2031-01-04T10:00"}, "eq_1": {"2"}})})
		stock := rnd.Intn(3)
		withdraw(t, s, strconv.Itoa(stock))
		qty := func(rt store.Rental) int64 {
			if len(rt.Equipment) == 0 {
				return 0
			}
			return rt.Equipment[0].Quantity
		}
		for step := range 40 {
			id, otherID := "4", "5"
			if rnd.Intn(2) == 0 {
				id, otherID = otherID, id
			}
			from := rnd.Intn(90)
			before, other := rental(t, s, id), rental(t, s, otherID)
			do(s, "POST", "/rentals/"+id, sent(t, s, id, url.Values{"start_at": {at(from)}, "end_at": {at(from + 1 + rnd.Intn(50))},
				"eq_1": {strconv.Itoa(rnd.Intn(4))}}))
			after := rental(t, s, id)
			limit := max(qty(before), int64(stock))
			if qty(after) > limit {
				t.Fatalf("seed %d step %d: %d pieces, had %d, stock %d", seed, step, qty(after), qty(before), stock)
			}
			widened := after.StartAt < before.StartAt || after.EndAt > before.EndAt
			overlap := after.StartAt < other.EndAt && other.StartAt < after.EndAt
			if widened && overlap && qty(after) > 0 && qty(after)+qty(other) > limit {
				t.Fatalf("seed %d step %d: new time with %d+%d pieces, limit %d", seed, step, qty(after), qty(other), limit)
			}
		}
	}
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
