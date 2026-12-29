package web

import (
	"math/rand"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"vehicle-rent-app/internal/core"
	"vehicle-rent-app/internal/store"
)

// Random saves, issues, returns, cancels, withdrawals and stock changes of
// several items, compared after every step with an independent model of the
// availability rule:
//   - a piece is given out when it is free in the whole period, or
//   - the item is withdrawn and the rental already has that many, and in newly
//     claimed time they fit in max(stock, what it has) together with the others.
//
// Issue, return and cancel must not change the equipment, and the edit form must
// show every item of the rental with its quantity and price.
// The fake clock keeps the rentals in the future whenever the test runs.
func TestEquipmentRuleModel(t *testing.T) { synctest.Test(t, testEquipmentRuleModel) }

func testEquipmentRuleModel(t *testing.T) {
	const items, rentals = 3, 4
	at := func(h int) string {
		return "2031-01-" + pad2(1+h/24) + "T" + pad2(h%24) + ":00"
	}
	saves, refusals, exceptions := 0, 0, 0
	for seed := range int64(25) {
		rnd := rand.New(rand.NewSource(seed))
		s := sampleData(t)
		stock := [items + 1]int64{}
		active := [items + 1]bool{}
		equip := func(id int, st int64, on bool) {
			f := url.Values{"name": {"Rzecz " + strconv.Itoa(id)}, "stock": {strconv.FormatInt(st, 10)}, "price": {"30"}}
			if on {
				f.Set("active", "1")
			}
			postAll(t, s, post{"/equipment/" + strconv.Itoa(id), f})
			stock[id], active[id] = st, on
		}
		for id := 2; id <= items; id++ {
			postAll(t, s, post{"/equipment", url.Values{"name": {"x"}, "stock": {"1"}, "price": {"30"}, "active": {"1"}}})
		}
		for id := 1; id <= items; id++ {
			equip(id, 4, true)
		}
		var ids []string
		for i := range rentals {
			postAll(t, s,
				post{"/vehicles", url.Values{"kind": {"Quad"}, "make": {"M"}, "active": {"1"}}},
				post{"/rentals", rentalForm(url.Values{"vehicle_id": {strconv.Itoa(4 + i)}, "start_at": {at(30 * i)}, "end_at": {at(30*i + 40)},
					"eq_1": {"1"}, "eqp_1": {"45"}, "eq_2": {"1"}, "eqp_2": {"0"}, "eq_3": {strconv.Itoa(i % 2)}, "eqp_3": {"1 234,50"}})})
			ids = append(ids, strconv.Itoa(4+i))
		}

		have := func(rt store.Rental, id int) store.RentalEquipment {
			for _, e := range rt.Equipment {
				if e.EquipmentID == int64(id) {
					return e
				}
			}
			return store.RentalEquipment{}
		}
		peak := func(id int, except string, from, to string) int64 {
			var others []store.Rental
			for _, o := range ids {
				if rt := rental(t, s, o); o != except && rt.Active() && rt.StartAt < to && rt.EndAt > from {
					others = append(others, rt)
				}
			}
			points := []string{from}
			for _, o := range others {
				if o.StartAt > from {
					points = append(points, o.StartAt)
				}
			}
			var most int64
			for _, p := range points {
				var sum int64
				for _, o := range others {
					if o.StartAt <= p && o.EndAt > p {
						sum += have(o, id).Quantity
					}
				}
				most = max(most, sum)
			}
			return most
		}

		for step := range 120 {
			id := ids[rnd.Intn(len(ids))]
			before := rental(t, s, id)
			where := "seed " + strconv.Itoa(int(seed)) + " step " + strconv.Itoa(step) + " rental " + id
			switch op := rnd.Intn(10); {
			case op == 0:
				equip(1+rnd.Intn(items), int64(rnd.Intn(5)), rnd.Intn(3) == 0)
				continue
			case op == 1 && before.Status == store.StatusReserved:
				do(s, "POST", "/rentals/"+id+"/issue", url.Values{"issued_at": {before.StartAt}, "mileage_out": {"1"}, "deposit": {"0"}})
			case op == 2 && before.Status == store.StatusIssued && rnd.Intn(3) == 0:
				do(s, "POST", "/rentals/"+id+"/return", url.Values{"returned_at": {before.EndAt}, "mileage_in": {"200"}, "deposit_returned": {"0"}})
			case op == 3 && before.Status == store.StatusReserved && rnd.Intn(3) == 0:
				do(s, "POST", "/rentals/"+id+"/cancel", url.Values{})
			case op >= 4 && before.Active():
				change := url.Values{}
				from, to := before.StartAt, before.EndAt
				if rnd.Intn(2) == 0 {
					h := rnd.Intn(150)
					to = at(h + 1 + rnd.Intn(60))
					if before.Status == store.StatusReserved {
						from = at(h)
						change.Set("start_at", from)
					} else if to <= from {
						to = before.EndAt
					}
					change.Set("end_at", to)
				}
				f := sent(t, s, id, change)
				if before.Status == store.StatusIssued {
					for _, k := range []string{"customer_id", "vehicle_id", "start_at", "billing"} {
						f.Del(k) // disabled in the browser
					}
				}
				want := map[int]store.RentalEquipment{}
				var short []string
				for e := 1; e <= items; e++ {
					name, price := "eq_"+strconv.Itoa(e), "eqp_"+strconv.Itoa(e)
					if rnd.Intn(3) == 0 {
						f.Set(name, strconv.Itoa(rnd.Intn(5)))
					}
					q, _ := strconv.ParseInt(f.Get(name), 10, 64)
					if q == 0 {
						continue
					}
					if f.Get(price) == "" {
						f.Set(price, "12,34")
					}
					p, err := core.ParseMoney(f.Get(price))
					if err != nil {
						t.Fatalf("%s: price %q", where, f.Get(price))
					}
					want[e] = store.RentalEquipment{Quantity: q, UnitPrice: p}
					others, saved := peak(e, id, from, to), have(before, e).Quantity
					widened := from < before.StartAt || to > before.EndAt
					free := q <= stock[e]-others
					kept := !active[e] && q <= saved && (!widened || q+others <= max(stock[e], saved))
					if !free && !kept {
						short = append(short, name)
					}
					if !free && kept {
						exceptions++
					}
				}
				w := do(s, "POST", "/rentals/"+id, f)
				after := rental(t, s, id)
				if len(short) > 0 {
					refusals++
					if w.Code != 200 {
						t.Fatalf("%s: saved (%d) though short of %v", where, w.Code, short)
					}
					for _, name := range short {
						if !strings.Contains(w.Body.String(), `data-field="`+name+`">Brakuje`) {
							t.Fatalf("%s: no message at %s", where, name)
						}
					}
					if !slices.Equal(after.Equipment, before.Equipment) {
						t.Fatalf("%s: refused save changed the equipment", where)
					}
					continue
				}
				saves++
				if w.Code != 303 {
					t.Fatalf("%s: refused (%d), stock %v active %v had %v sent %v", where, w.Code, stock, active, before.Equipment, f)
				}
				for e := 1; e <= items; e++ {
					got := have(after, e)
					if got.Quantity != want[e].Quantity || got.UnitPrice != want[e].UnitPrice {
						t.Fatalf("%s: item %d saved as %+v, want %+v", where, e, got, want[e])
					}
				}
				continue
			default:
				continue
			}
			// issue, return, cancel
			after := rental(t, s, id)
			if !slices.Equal(after.Equipment, before.Equipment) {
				t.Fatalf("%s: %s -> %s changed the equipment %v -> %v", where, before.Status, after.Status, before.Equipment, after.Equipment)
			}
			if after.Active() {
				body := get(t, s, "/rentals/"+id+"/edit")
				for _, e := range after.Equipment {
					n := strconv.FormatInt(e.EquipmentID, 10)
					wantAll(t, where, body, `name="eq_`+n+`" value="`+strconv.FormatInt(e.Quantity, 10)+`"`,
						`name="eqp_`+n+`" value="`+core.FormatAmountInput(e.UnitPrice)+`"`)
				}
			}
		}
	}
	// the run must have reached all three outcomes
	if saves < 100 || refusals < 100 || exceptions < 30 {
		t.Errorf("weak run: %d saves, %d refusals, %d kept beyond the free stock", saves, refusals, exceptions)
	}
	t.Logf("%d saves, %d refusals, %d kept beyond the free stock", saves, refusals, exceptions)
}

// A withdrawn item keeps its row whatever is left of its data in a rejected
// form: a quantity without a price, or the emptied fields of a saved item.
func TestWithdrawnRowSurvivesEmptiedFields(t *testing.T) {
	s := sampleData(t)
	withdraw(t, s, "1")
	body := rejected(t, s, "/rentals", rentalForm(url.Values{"eq_1": {"1"}, "eqp_1": {""}, "km_limit": {"0"}}), "km_limit")
	wantAll(t, "quantity without price", body, mark, `name="eq_1" value="1"`)

	s = seatsAt(t)
	withdraw(t, s, "0")
	body = rejected(t, s, "/rentals/4", sent(t, s, "4", url.Values{"eq_1": {""}, "eqp_1": {""}, "km_limit": {"0"}}), "km_limit")
	wantAll(t, "saved item, fields emptied", body, mark, `name="eq_1"`, `name="eqp_1"`)

	// Help quotes the mark of the form
	wantAll(t, "help", get(t, s, "/help"), "<b>(wycofane)</b>")
}

// Several withdrawn items at once: saved, issued and returned with the same
// quantities and prices; a zero removes only its own item.
func TestSeveralWithdrawnItems(t *testing.T) { synctest.Test(t, testSeveralWithdrawnItems) }

func testSeveralWithdrawnItems(t *testing.T) {
	s := sampleData(t)
	setStock(t, s, "2")
	for _, name := range []string{"Kask", "Kufer"} {
		postAll(t, s, post{"/equipment", url.Values{"name": {name}, "stock": {"3"}, "price": {"10"}, "active": {"1"}}})
	}
	postAll(t, s, post{"/rentals", rentalForm(url.Values{"eq_1": {"2"}, "eqp_1": {"45"}, "eq_2": {"3"}, "eqp_2": {"0"}, "eq_3": {"1"}, "eqp_3": {"1 234,50"}})})
	withdraw(t, s, "0")
	for i, name := range []string{"Kask", "Kufer"} {
		postAll(t, s, post{"/equipment/" + strconv.Itoa(i+2), url.Values{"name": {name}, "stock": {"0"}, "price": {"99"}}})
	}
	want := []string{"2x4500", "3x0", "1x123450"}
	same := func(step string) {
		t.Helper()
		if got := seats(t, s, "4"); !slices.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", step, got, want)
		}
	}
	postAll(t, s, post{"/rentals/4", sent(t, s, "4", url.Values{"notes": {"uwaga"}})})
	same("edit")
	postAll(t, s, post{"/rentals/4/issue", url.Values{"issued_at": {"2031-01-01T10:00"}, "mileage_out": {"1"}, "deposit": {"0"}}})
	same("issue")
	postAll(t, s, post{"/rentals/4", sent(t, s, "4", nil)})
	same("edit of the issued rental")
	postAll(t, s, post{"/rentals/4", sent(t, s, "4", url.Values{"eq_2": {"0"}})})
	want = []string{"2x4500", "1x123450"}
	same("zero")
	postAll(t, s, post{"/rentals/4/return", url.Values{"returned_at": {"2031-01-02T10:00"}, "mileage_in": {"2"}, "deposit_returned": {"0"}}})
	same("return")
}
