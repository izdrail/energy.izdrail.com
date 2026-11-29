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
