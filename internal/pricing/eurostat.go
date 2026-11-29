package pricing

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

//go:embed data/eurostat_2026S1.json
var eurostatSnapshot []byte

//go:embed data/ecb_rates.json
var ratesSnapshot []byte

// Eurostat nrg_pc_204: household electricity prices, band 2,500-4,999 kWh/yr, all taxes and levies
// included, EUR. These are RETAIL prices (bi-annual averages), published roughly 3-4 months late.
const EurostatURL = "https://ec.europa.eu/eurostat/api/dissemination/statistics/1.0/data/nrg_pc_204?format=JSON&lang=EN&nrg_cons=KWH2500-4999&tax=I_TAX&currency=EUR&unit=KWH&freq=S"
const eurostatSource = "Eurostat nrg_pc_204, household band 2,500-4,999 kWh/yr, all taxes included (retail average, EUR)"

// EU27 maps Eurostat geo codes to ISO codes and names.
var EU27 = map[string][2]string{
	"AT": {"AT", "Austria"}, "BE": {"BE", "Belgium"}, "BG": {"BG", "Bulgaria"}, "HR": {"HR", "Croatia"},
	"CY": {"CY", "Cyprus"}, "CZ": {"CZ", "Czechia"}, "DK": {"DK", "Denmark"}, "EE": {"EE", "Estonia"},
	"FI": {"FI", "Finland"}, "FR": {"FR", "France"}, "DE": {"DE", "Germany"}, "EL": {"GR", "Greece"},
	"HU": {"HU", "Hungary"}, "IE": {"IE", "Ireland"}, "IT": {"IT", "Italy"}, "LV": {"LV", "Latvia"},
	"LT": {"LT", "Lithuania"}, "LU": {"LU", "Luxembourg"}, "MT": {"MT", "Malta"}, "NL": {"NL", "Netherlands"},
	"PL": {"PL", "Poland"}, "PT": {"PT", "Portugal"}, "RO": {"RO", "Romania"}, "SK": {"SK", "Slovakia"},
	"SI": {"SI", "Slovenia"}, "ES": {"ES", "Spain"}, "SE": {"SE", "Sweden"},
}

type jsonstat struct {
	Updated   string `json:"updated"`
	ID        []string
	Size      []int
	Dimension map[string]struct {
		Category struct {
			Index map[string]int    `json:"index"`
			Label map[string]string `json:"label"`
		} `json:"category"`
	} `json:"dimension"`
	Value map[string]float64 `json:"value"`
}

// ParseEurostat turns a JSON-stat response (one time period requested) into retail prices.
// Countries with no value are omitted, never filled in.
func ParseEurostat(raw []byte, fetched time.Time) ([]Price, string, error) {
	var d jsonstat
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, "", err
	}
	// every dimension except geo must have a single value so value index == geo index
	for i, id := range d.ID {
		if id != "geo" && d.Size[i] != 1 {
			return nil, "", fmt.Errorf("eurostat: dimension %s has %d values, expected 1", id, d.Size[i])
		}
	}
	var period string
	for k := range d.Dimension["time"].Category.Index {
		period = k
	}
	updated, _ := time.Parse("2006-01-02T15:04:05-0700", d.Updated)
	var out []Price
	for code, i := range d.Dimension["geo"].Category.Index {
		c, ok := EU27[code]
		if !ok {
			continue
		}
		v, ok := d.Value[fmt.Sprint(i)]
		if !ok || v <= 0 {
			continue
		}
		p := Price{Country: c[0], PerKWh: v, Currency: "EUR", Type: Retail,
			Source: eurostatSource + ", period " + period, Effective: periodStart(period), Updated: updated}
		if p.Validate() == nil {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, period, ErrNoData
	}
	return out, period, nil
}

// periodStart parses "2026-S1" to the first day of that half-year.
func periodStart(p string) time.Time {
	var y int
	var s int
	if _, err := fmt.Sscanf(p, "%d-S%d", &y, &s); err != nil {
		return time.Time{}
	}
	return time.Date(y, time.Month(1+6*(s-1)), 1, 0, 0, 0, 0, time.UTC)
}

type Eurostat struct {
	Client *http.Client // nil => default with timeout
	URL    string
}

func (e *Eurostat) Name() string { return "Eurostat household retail prices" }

// Prices fetches the latest half-year live; on any failure it falls back to the bundled snapshot,
// whose period and update date are carried in each Price so the UI shows its age.
func (e *Eurostat) Prices() ([]Price, error) {
	if p, err := e.live(); err == nil {
		return p, nil
	}
	p, _, err := ParseEurostat(eurostatSnapshot, time.Time{})
	return p, err
}

func (e *Eurostat) live() ([]Price, error) {
	c := e.Client
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	u := e.URL
	if u == "" {
		u = EurostatURL
	}
	// ask for the last period only
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u+"&lastTimePeriod=1", nil)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("eurostat: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	p, _, err := ParseEurostat(b, time.Now())
	return p, err
}

// SnapshotRates parses the bundled ECB reference rates (via frankfurter.dev, base GBP).
func SnapshotRates() (*Rates, error) { return ParseRates(ratesSnapshot) }

func ParseRates(raw []byte) (*Rates, error) {
	var r struct {
		Base  string             `json:"base"`
		Date  string             `json:"date"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || r.Base != "GBP" || len(r.Rates) == 0 {
		return nil, fmt.Errorf("rates: invalid data")
	}
	dt, err := time.Parse("2006-01-02", r.Date)
	if err != nil {
		return nil, err
	}
	return &Rates{Date: dt, Source: "ECB reference rates via frankfurter.dev", PerGBP: r.Rates}, nil
}
