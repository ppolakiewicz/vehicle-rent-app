package web

import (
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

var (
	controlTag = regexp.MustCompile(`<(?:input|select|textarea)\b(?:\{\{|[^>])*>`)
	attrID     = regexp.MustCompile(`\sid="([^"]*)"`)
	attrName   = regexp.MustCompile(`\sname="([^"]*)"`)
	scripts    = regexp.MustCompile(`(?s)<script\b.*?</script>`)
)

func attr(re *regexp.Regexp, tag string) string {
	if m := re.FindStringSubmatch(tag); m != nil {
		return m[1]
	}
	return ""
}

// formPages are the sample pages and the forms which are not among them.
func formPages() []string {
	return append(slices.Clone(samplePages), "/customers/new", "/vehicles/new", "/equipment/new", "/prices/new",
		"/rentals/2/edit", "/rentals/3/edit", "/rentals/1/return")
}

func TestControlsHaveNamesAndIDsAreUnique(t *testing.T) {
	s := sampleData(t)
	for _, p := range formPages() {
		body := scripts.ReplaceAllString(do(s, "GET", p, nil).Body.String(), "")
		seen := map[string]bool{}
		for _, m := range attrID.FindAllStringSubmatch(body, -1) {
			if seen[m[1]] {
				t.Errorf("GET %s: id %q twice", p, m[1])
			}
			seen[m[1]] = true
		}
		for _, loc := range controlTag.FindAllStringIndex(body, -1) {
			tag, before := body[loc[0]:loc[1]], body[:loc[0]]
			if strings.Contains(tag, `type="hidden"`) || strings.Contains(tag, "aria-label") {
				continue
			}
			if id := attr(attrID, tag); id != "" && strings.Contains(body, `<label for="`+id+`"`) {
				continue
			}
			if strings.LastIndex(before, "<label") > strings.LastIndex(before, "</label>") {
				continue
			}
			t.Errorf("GET %s: control without a name: %s", p, tag)
		}
		for _, m := range regexp.MustCompile(`<label for="([^"]*)"`).FindAllStringSubmatch(body, -1) {
			if !seen[m[1]] {
				t.Errorf("GET %s: label for missing id %q", p, m[1])
			}
		}
	}
}

func TestRadioGroupsHaveNames(t *testing.T) {
	s := sampleData(t)
	for p, names := range map[string][]string{
		"/customers/new": {"Rodzaj klienta"},
		"/rentals/new":   {"Rodzaj klienta", "Rozliczenie"},
	} {
		body := get(t, s, p)
		for _, name := range names {
			labelled := regexp.MustCompile(`role="group" aria-labelledby="([^"]+)">\s*<span class="group-label" id="([^"]+)">` + name + `</span>`)
			m := labelled.FindStringSubmatch(body)
			if m == nil || m[1] != m[2] {
				t.Errorf("GET %s: no group %q", p, name)
			}
		}
	}
}

// required lists the fields of a page whose label says "wymagane"; a mark shown
// only for one choice of a radio has that choice after the name, and "(ukryte)"
// when the page comes with the other choice picked.
func required(body string) []string {
	var out []string
	label := regexp.MustCompile(`(?s)<label for="f-([^"]+)"[^>]*>.*?</label>`)
	mark := regexp.MustCompile(`<span class="req"(?: data-show-when="([^"]+)")?( hidden)?>(wymagane[^<]*)</span>`)
	for _, l := range label.FindAllStringSubmatch(body, -1) {
		if m := mark.FindStringSubmatch(l[0]); m != nil {
			name := l[1]
			if m[1] != "" {
				name += " " + m[1]
			}
			if m[3] != "wymagane" {
				name += ": " + m[3]
			}
			if m[2] != "" {
				name += " (ukryte)"
			}
			out = append(out, name)
		}
	}
	// the customer's select keeps its own id
	for _, l := range regexp.MustCompile(`<label for="customer_id">[^<]*<span class="req">([^<]*)</span>`).FindAllStringSubmatch(body, -1) {
		out = append(out, "customer_id: "+l[1])
	}
	slices.Sort(out)
	return out
}

func TestRequiredMarks(t *testing.T) {
	s := sampleData(t)
	customer := []string{"company_name kind=company (ukryte)", "last_name kind=person"}
	rental := []string{"customer_id: wymagane: wybierz z listy albo wpisz nowego", "end_at", "new_company new_kind=company (ukryte)", "new_last new_kind=person", "start_at", "vehicle_id"}
	for p, want := range map[string][]string{
		"/customers/new":    customer,
		"/customers/1/edit": customer,
		"/vehicles/new":     {"make"},
		"/equipment/new":    {"name"},
		"/prices/new":       {"name"},
		"/settings":         {"company_name", "number_prefix"},
		"/rentals/new":      rental,
		"/rentals/2/edit":   rental,
		"/rentals/3/edit":   {"end_at"}, // issued
		"/rentals/2/issue":  {"issued_at"},
		"/rentals/3/return": {"mileage_in", "returned_at"},
	} {
		want := slices.Sorted(slices.Values(want))
		if got := required(get(t, s, p)); !slices.Equal(got, want) {
			t.Errorf("GET %s: required %q, want %q", p, got, want)
		}
	}
}

// A page which comes back with a company picked marks the company name only.
func TestRequiredMarksFollowTheKindSent(t *testing.T) {
	s := sampleData(t)
	for _, c := range []struct {
		path string
		form url.Values
		want []string
	}{
		{"/customers", url.Values{"kind": {"company"}}, []string{"company_name kind=company", "last_name kind=person (ukryte)"}},
		{"/rentals", url.Values{"new_kind": {"company"}}, []string{"new_company new_kind=company", "new_last new_kind=person (ukryte)"}},
	} {
		got := required(do(s, "POST", c.path, c.form).Body.String())
		got = slices.DeleteFunc(got, func(m string) bool { return !strings.Contains(m, "kind=") })
		if !slices.Equal(got, c.want) {
			t.Errorf("POST %s: required %q, want %q", c.path, got, c.want)
		}
	}
}

// Whether a price was typed by hand survives a rejected save, so the script
// does not overwrite it when another vehicle is picked.
func TestRejectedRentalRemembersTypedPrices(t *testing.T) {
	s := sampleData(t)
	field := func(body, v string) {
		t.Helper()
		if want := `<input type="hidden" name="prices_typed" value="` + v + `">`; !strings.Contains(body, want) {
			t.Errorf("form without %s", want)
		}
	}
	field(get(t, s, "/rentals/new"), "")
	field(do(s, "POST", "/rentals", url.Values{"prices_typed": {"1"}, "day_rate": {"77"}}).Body.String(), "1")
	field(do(s, "POST", "/rentals", url.Values{"prices_typed": {""}}).Body.String(), "")
}

// fieldErrors maps the name of a field to the message shown at it: the message
// names its field or belongs to the first control of its .field, as app.js
// reads it.
func fieldErrors(t *testing.T, body string) map[string]string {
	t.Helper()
	out := map[string]string{}
	field := regexp.MustCompile(`class="field(?: [^"]*)?"`)
	for _, m := range regexp.MustCompile(`<div class="field-error"(?: data-field="([^"]*)")?>([^<]*)</div>`).FindAllStringSubmatchIndex(body, -1) {
		name, msg := "", html.UnescapeString(body[m[4]:m[5]])
		if m[2] >= 0 {
			name = body[m[2]:m[3]]
		} else if starts := field.FindAllStringIndex(body[:m[0]], -1); starts != nil {
			for _, tag := range controlTag.FindAllString(body[starts[len(starts)-1][1]:m[0]], -1) {
				if name = attr(attrName, tag); name != "" && !strings.Contains(tag, `type="hidden"`) {
					break
				}
			}
		}
		if name == "" {
			t.Errorf("message %q belongs to no field", msg)
		}
		out[name] = msg
	}
	return out
}

// rejected sends a form which must come back with exactly these fields marked,
// each with its message, and a message at the top.
func rejected(t *testing.T, s *Server, path string, form url.Values, fields ...string) string {
	t.Helper()
	w := do(s, "POST", path, form)
	body := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("POST %s: %d %s", path, w.Code, body)
	}
	if !strings.Contains(body, `<div class="alert form-errors" tabindex="-1">Popraw zaznaczone pola.</div>`) {
		t.Errorf("POST %s: no message at the top of the form", path)
	}
	got := fieldErrors(t, body)
	var names []string
	for n := range got {
		names = append(names, n)
	}
	slices.Sort(names)
	slices.Sort(fields)
	if !slices.Equal(names, fields) {
		t.Errorf("POST %s: messages at %q, want at %q (%v)", path, names, fields, got)
	}
	return body
}

// keeps checks that the typed values are in the form again.
func keeps(t *testing.T, body string, typed map[string]string) {
	t.Helper()
	for name, v := range typed {
		found := false
		for _, tag := range controlTag.FindAllString(body, -1) {
			found = found || attr(attrName, tag) == name && strings.Contains(tag, ` value="`+v+`"`)
		}
		if !found {
			t.Errorf("field %q lost the typed %q", name, v)
		}
	}
}

func TestCatalogFormErrors(t *testing.T) {
	s := sampleData(t)

	rejected(t, s, "/customers", url.Values{"kind": {"company"}, "license_expiry": {"x"}}, "company_name", "license_expiry")
	rejected(t, s, "/customers", url.Values{"kind": {"person"}}, "last_name")

	body := rejected(t, s, "/vehicles", url.Values{"make": {""}, "year": {"1e3"}, "mileage": {"2e3"}, "inspection_due": {"a"}, "oc_due": {"b"}, "ac_due": {"c"}},
		"kind", "make", "year", "mileage", "inspection_due", "oc_due", "ac_due")
	keeps(t, body, map[string]string{"year": "1e3", "mileage": "2e3"})

	body = rejected(t, s, "/equipment", url.Values{"stock": {"1e0"}, "price": {"abc"}}, "name", "stock", "price")
	keeps(t, body, map[string]string{"stock": "1e0", "price": "abc"})

	money := map[string]string{"day_rate": "a", "hour_rate": "b", "km_rate": "c", "deposit": "-5"}
	form := url.Values{}
	for k, v := range money {
		form.Set(k, v)
	}
	body = rejected(t, s, "/prices", form, "name", "day_rate", "hour_rate", "km_rate", "deposit")
	keeps(t, body, money)

	typed := map[string]string{"vat_rate": "dużo", "tolerance_minutes": "1e1", "buffer_minutes": "2e1", "reminder_days": "3e1"}
	form = url.Values{}
	for k, v := range typed {
		form.Set(k, v)
	}
	body = rejected(t, s, "/settings", form, "company_name", "number_prefix", "vat_rate", "tolerance_minutes", "buffer_minutes", "reminder_days")
	keeps(t, body, typed)
}

func TestIssueAndReturnFormErrors(t *testing.T) {
	s := sampleData(t)
	body := rejected(t, s, "/rentals/2/issue", url.Values{"mileage_out": {"1e2"}, "deposit": {"dwieście"}}, "issued_at", "mileage_out", "deposit")
	keeps(t, body, map[string]string{"mileage_out": "1e2", "deposit": "dwieście"})

	body = rejected(t, s, "/rentals/3/return", url.Values{"returned_at": {""}, "mileage_in": {"1e3"}, "deposit_returned": {"0"}}, "returned_at", "mileage_in")
	keeps(t, body, map[string]string{"mileage_in": "1e3"})
}

// rentalForm is a correct form for a new rental, with some fields replaced.
func rentalForm(extra url.Values) url.Values {
	f := url.Values{"customer_id": {"1"}, "vehicle_id": {"2"}, "start_at": {"2031-01-01T10:00"}, "end_at": {"2031-01-02T10:00"}, "billing": {"day"},
		"day_rate": {"150"}, "hour_rate": {"25"}, "km_rate": {"1"}, "deposit": {"0"}}
	for k, v := range extra {
		f[k] = v
	}
	return f
}

// The fake clock keeps the rentals in the future whenever the test runs.
func TestRentalFormErrors(t *testing.T) { synctest.Test(t, testRentalFormErrors) }

func testRentalFormErrors(t *testing.T) {
	s := sampleData(t)
	// the only child seat is taken in 2032
	postAll(t, s, post{"/rentals", rentalForm(url.Values{"start_at": {"2032-01-01T10:00"}, "end_at": {"2032-01-02T10:00"}, "eq_1": {"1"}})})

	body := rejected(t, s, "/rentals", rentalForm(url.Values{"vehicle_id": {"3"}, "start_at": {"2032-01-01T10:00"}, "end_at": {"2032-01-02T10:00"}, "eq_1": {"1"}}), "eq_1")
	if got := fieldErrors(t, body)["eq_1"]; got != "Brakuje wyposażenia w tym terminie." {
		t.Errorf("shortage: %q", got)
	}

	body = rejected(t, s, "/rentals", rentalForm(url.Values{"eq_1": {"1e0"}}), "eq_1")
	keeps(t, body, map[string]string{"eq_1": "1e0"})

	body = rejected(t, s, "/rentals", rentalForm(url.Values{"eq_1": {"1"}, "eqp_1": {"tanio"}}), "eqp_1")
	keeps(t, body, map[string]string{"eqp_1": "tanio"})

	// the price which billing by day hides
	body = rejected(t, s, "/rentals", rentalForm(url.Values{"hour_rate": {"x"}, "km_limit": {"0"}}), "hour_rate", "km_limit")
	keeps(t, body, map[string]string{"hour_rate": "x", "km_limit": "0"})

	rejected(t, s, "/rentals", url.Values{"new_kind": {"company"}}, "customer_id", "new_company", "vehicle_id", "start_at", "end_at")
}

// The disabled fields of an issued rental are not sent, yet stay on the form.
func TestIssuedRentalKeepsDataAfterError(t *testing.T) {
	s := sampleData(t)
	postAll(t, s,
		post{"/rentals", rentalForm(url.Values{"billing": {"hour"}})},
		post{"/rentals/4/issue", url.Values{"issued_at": {"2031-01-01T10:00"}, "mileage_out": {"1"}, "deposit": {"0"}}},
		// a vehicle withdrawn while it is out is still the rental's vehicle
		post{"/vehicles/2", url.Values{"kind": {"Quad"}, "make": {"Wycofany"}}},
	)
	body := rejected(t, s, "/rentals/4", url.Values{"end_at": {"2030-01-01T10:00"}, "hour_rate": {"25"}}, "end_at")
	for _, want := range []string{
		`<option selected>Nowak Anna</option>`,
		`value="2" data-cat="0" selected`,
		`name="start_at" value="2031-01-01T10:00" disabled`,
		`value="hour" checked disabled`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestPriceFragmentsAreAnnounced(t *testing.T) {
	s := sampleData(t)
	for p, id := range map[string]string{"/rentals/new": "quote", "/rentals/3/return": "settlement"} {
		if !strings.Contains(get(t, s, p), `id="`+id+`" aria-live="polite"`) {
			t.Errorf("GET %s: #%s is not announced", p, id)
		}
	}
}
