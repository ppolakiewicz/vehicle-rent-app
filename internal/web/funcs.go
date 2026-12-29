package web

import (
	"html/template"
	"strings"

	"vehicle-rent-app/internal/core"
	"vehicle-rent-app/internal/store"
)

var statusLabels = map[string]string{
	store.StatusReserved:  "Rezerwacja",
	store.StatusIssued:    "Wydany",
	store.StatusReturned:  "Zwrócony",
	store.StatusCancelled: "Anulowany",
}

var funcs = template.FuncMap{
	"money":  core.FormatMoney,
	"amount": core.FormatAmountInput,
	"dt":     core.HumanDT,
	"date":   core.HumanDate,
	"rate":   core.FormatRate,
	"status": func(s string) string { return statusLabels[s] },
	"billing": func(b string) string {
		if b == core.BillingHour {
			return "godzinowe"
		}
		return "dobowe"
	},
	"units": func(billing string, n int64) string { return core.UnitLabel(billing, n) },
	"deref": func(p *int64) any {
		if p == nil {
			return ""
		}
		return *p
	},
	"nl2br": func(s string) template.HTML {
		return template.HTML(strings.ReplaceAll(template.HTMLEscapeString(s), "\n", "<br>"))
	},
	"kinds":       func() []string { return store.VehicleKinds },
	"vehicleName": vehicleName,
	// typed gives a rejected field back as the user wrote it, else its value.
	"typed": func(m map[string]string, name string, value any) any {
		if v, ok := m[name]; ok {
			return v
		}
		return value
	},
	"active": func(path, prefix string) bool {
		if prefix == "/" {
			return path == "/"
		}
		return strings.HasPrefix(path, prefix)
	},
	"today": func() string { return core.Today().Format(core.DateLayout) },
	"sub":   func(a, b int64) int64 { return a - b },
	"km": func(n int64) string {
		return strings.TrimSuffix(core.FormatAmount(n*100), ",00")
	},
	"kmp": func(p *int64) string {
		if p == nil {
			return ""
		}
		return strings.TrimSuffix(core.FormatAmount(*p*100), ",00") + " km"
	},
	"thousands": func(n int64) string { return strings.TrimSuffix(core.FormatAmount(n*100), ",00") },
}

// trimReg cuts the " (<reg>)" ending off a vehicle name. A name without a
// registration number stays as it is, whatever brackets it has.
func trimReg(name, reg string) string {
	if reg == "" {
		return name
	}
	return strings.TrimSuffix(name, " ("+reg+")")
}

// vehicleName shows the registration number of a vehicle name as a plate.
func vehicleName(name, reg string) template.HTML {
	out := template.HTMLEscapeString(trimReg(name, reg))
	if reg != "" {
		if out != "" {
			out += " "
		}
		out += `<span class="plate">` + template.HTMLEscapeString(reg) + `</span>`
	}
	return template.HTML(out)
}
