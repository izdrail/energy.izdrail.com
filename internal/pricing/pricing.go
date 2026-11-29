// Package pricing defines electricity price providers. Retail and wholesale prices are different
// types and must never be mixed up in the UI.
package pricing

import (
	"errors"
	"fmt"
	"time"
)

type PriceType string

const (
	Retail    PriceType = "retail"    // what a household pays
	Wholesale PriceType = "wholesale" // day-ahead market price, NOT a household price
	Manual    PriceType = "manual"    // entered by the user
)

type Price struct {
	Country   string  // ISO 3166-1 alpha-2, "GB" for UK
	PerKWh    float64 // major currency units per kWh, e.g. 0.2762 GBP (NOT pence)
	Currency  string  // ISO 4217
	Type      PriceType
	Source    string // human readable source, with URL where there is one
	Effective time.Time
	Updated   time.Time
}

// Validate rejects data that must not reach cost calculations.
func (p Price) Validate() error {
	switch {
	case p.Country == "":
		return errors.New("price: missing country")
	case p.Currency == "" || len(p.Currency) != 3:
		return errors.New("price: invalid currency")
	case p.PerKWh <= 0 || p.PerKWh != p.PerKWh || p.PerKWh > 10:
		return fmt.Errorf("price: implausible value %v per kWh", p.PerKWh)
	case p.Source == "":
		return errors.New("price: missing source")
	case p.Type == "":
		return errors.New("price: missing price type")
	}
	return nil
}

// Provider returns prices it actually knows. It must return ErrNoData instead of inventing values.
type Provider interface {
	Name() string
	Prices() ([]Price, error)
}

var ErrNoData = errors.New("no price data available")

// Rates converts currencies. Provide a source and date; with no rate, GBP equivalents are omitted.
type Rates struct {
	Date   time.Time
	Source string
	PerGBP map[string]float64 // units of currency per 1 GBP
}

// ToGBP converts an amount; ok is false when no reliable rate is known.
func (r *Rates) ToGBP(amount float64, currency string) (float64, bool) {
	if currency == "GBP" {
		return amount, true
	}
	if r == nil {
		return 0, false
	}
	v, ok := r.PerGBP[currency]
	if !ok || v <= 0 {
		return 0, false
	}
	return amount / v, true
}

// Static is a provider backed by user-entered or bundled-with-source data.
type Static struct {
	Label string
	Items []Price
}

func (s *Static) Name() string { return s.Label }
func (s *Static) Prices() ([]Price, error) {
	var out []Price
	for _, p := range s.Items {
		if err := p.Validate(); err == nil {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, ErrNoData
	}
	return out, nil
}

// Tariff is the user's own UK tariff used for cost calculation.
type Tariff struct {
	PencePerKWh         float64
	StandingPencePerDay float64 // shown separately, never attributed to CPU/GPU
	Currency            string
	Effective           time.Time
}

func (t Tariff) Validate() error {
	if t.PencePerKWh <= 0 || t.PencePerKWh > 1000 {
		return fmt.Errorf("tariff: implausible %.2f p/kWh", t.PencePerKWh)
	}
	return nil
}
