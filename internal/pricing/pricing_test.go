package pricing

import (
	"errors"
	"testing"
	"time"
)

func good() Price {
	return Price{Country: "DE", PerKWh: 0.39, Currency: "EUR", Type: Retail, Source: "manual entry", Effective: time.Now()}
}

func TestValidate(t *testing.T) {
	if good().Validate() != nil {
		t.Fatal("good price rejected")
	}
	for _, mut := range []func(*Price){
		func(p *Price) { p.PerKWh = 0 }, func(p *Price) { p.PerKWh = -1 },
		func(p *Price) { p.PerKWh = 39 }, // pence entered as pounds
		func(p *Price) { p.Currency = "" }, func(p *Price) { p.Source = "" }, func(p *Price) { p.Type = "" },
	} {
		p := good()
		mut(&p)
		if p.Validate() == nil {
			t.Fatalf("accepted bad price %+v", p)
		}
	}
}

func TestStaticNoInvention(t *testing.T) {
	bad := good()
	bad.PerKWh = 0
	if _, err := (&Static{Items: []Price{bad}}).Prices(); !errors.Is(err, ErrNoData) {
		t.Fatal("invalid data must yield ErrNoData")
	}
	p, err := (&Static{Items: []Price{bad, good()}}).Prices()
	if err != nil || len(p) != 1 {
		t.Fatal(p, err)
	}
}

func TestToGBP(t *testing.T) {
	r := &Rates{PerGBP: map[string]float64{"EUR": 1.16}}
	v, ok := r.ToGBP(0.58, "EUR")
	if !ok || v < 0.4999 || v > 0.5001 {
		t.Fatal(v, ok)
	}
	if _, ok := r.ToGBP(1, "PLN"); ok {
		t.Fatal("missing rate must not convert")
	}
	if _, ok := (*Rates)(nil).ToGBP(1, "EUR"); ok {
		t.Fatal("nil rates")
	}
	if v, ok := (*Rates)(nil).ToGBP(2, "GBP"); !ok || v != 2 {
		t.Fatal("gbp passthrough")
	}
}

func TestTariff(t *testing.T) {
	if (Tariff{PencePerKWh: 0}).Validate() == nil || (Tariff{PencePerKWh: 27.5}).Validate() != nil {
		t.Fatal("tariff validation")
	}
}

func TestUKReference(t *testing.T) {
	p, ok := UKReference(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC))
	if !ok || p.PencePerKWh != 26.32 || p.StandingPence != 54.83 {
		t.Fatal(p, ok)
	}
	p, ok = UKReference(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if !ok || p.PencePerKWh != 32.69 {
		t.Fatal("period boundary", p)
	}
	if _, ok := UKReference(time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)); ok {
		t.Fatal("unknown period must not guess")
	}
}

func TestEurostatSnapshot(t *testing.T) {
	ps, period, err := ParseEurostat(eurostatSnapshot, time.Time{})
	if err != nil || period != "2026-S1" || len(ps) < 20 {
		t.Fatal(len(ps), period, err)
	}
	seen := map[string]Price{}
	for _, p := range ps {
		if p.Type != Retail || p.Currency != "EUR" || p.Validate() != nil {
			t.Fatalf("bad %+v", p)
		}
		seen[p.Country] = p
	}
	if _, ok := seen["EL"]; ok {
		t.Fatal("Greece must use ISO GR")
	}
	if _, ok := seen["GR"]; !ok {
		t.Fatal("Greece missing")
	}
	for _, agg := range []string{"EU27_2020", "EA", "UK", "NO"} {
		if _, ok := seen[agg]; ok {
			t.Fatal("non-EU27 entry leaked:", agg)
		}
	}
	if seen["DE"].PerKWh < 0.1 || seen["DE"].PerKWh > 1 {
		t.Fatal("DE implausible", seen["DE"].PerKWh)
	}
	if !seen["DE"].Effective.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal(seen["DE"].Effective)
	}
}

func TestEurostatRejectsMultiDimension(t *testing.T) {
	bad := `{"id":["geo","time"],"size":[2,3],"dimension":{"geo":{"category":{"index":{"DE":0}}}},"value":{}}`
	if _, _, err := ParseEurostat([]byte(bad), time.Time{}); err == nil {
		t.Fatal("must reject ambiguous data")
	}
}

func TestSnapshotRates(t *testing.T) {
	r, err := SnapshotRates()
	if err != nil || r.PerGBP["EUR"] < 1 || r.PerGBP["EUR"] > 2 {
		t.Fatal(r, err)
	}
	if _, err := ParseRates([]byte(`{"base":"EUR","date":"2026-01-01","rates":{"GBP":0.8}}`)); err == nil {
		t.Fatal("wrong base must be rejected")
	}
}
