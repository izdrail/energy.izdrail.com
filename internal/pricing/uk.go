package pricing

import "time"

// OfgemPeriod is one published price cap period: average across England, Scotland and Wales,
// default (standard variable) tariff, paid by Direct Debit, electricity. It is a reference
// for typical households, NOT the user's own contract: users on a fixed deal enter their rate.
type OfgemPeriod struct {
	From, To      time.Time // From inclusive, To exclusive
	PencePerKWh   float64
	StandingPence float64 // per day
	IncludesVAT   bool
	Source        string
}

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

// Figures read from the Ofgem pages cited in Source on 2026-11-29.
// 1 Oct 2026 - 31 Mar 2027: government removed VAT from electricity bills, so unit rates exclude VAT
// ("does not currently include VAT" for Jan 2027, which is a statement about the 5% VAT removal period).
var OfgemCap = []OfgemPeriod{
	{d(2026, 10, 1), d(2027, 1, 1), 26.32, 54.83, false, "https://www.ofgem.gov.uk/news/changes-energy-price-cap-between-1-october-and-31-december-2026"},
	{d(2027, 1, 1), d(2027, 4, 1), 32.69, 54.77, false, "https://www.ofgem.gov.uk/news/changes-energy-price-cap-between-1-january-and-31-march-2027"},
}

// UKReference returns the cap period covering t. ok is false outside the known periods:
// the app then requires a manual tariff rather than guessing.
func UKReference(t time.Time) (OfgemPeriod, bool) {
	for _, p := range OfgemCap {
		if !t.Before(p.From) && t.Before(p.To) {
			return p, true
		}
	}
	return OfgemPeriod{}, false
}
