// Package energy holds pure power/energy/cost maths with no I/O.
package energy

import (
	"errors"
	"time"
)

// Kind says how an energy value was obtained. Never present Estimated as Measured.
type Kind int

const (
	Unavailable Kind = iota
	Measured         // hardware cumulative energy counter
	Integrated       // sampled power readings integrated over time
	Estimated        // model based; not a hardware reading
)

func (k Kind) String() string {
	return [...]string{"unavailable", "measured", "integrated", "estimated"}[k]
}

// Weaker returns the less trustworthy of two kinds (Unavailable is ignored when the other is set).
func Weaker(a, b Kind) Kind {
	if a == Unavailable {
		return b
	}
	if b == Unavailable {
		return a
	}
	if a > b {
		return a
	}
	return b
}

const uJPerWh = 3.6e9

// CounterDeltaUJ returns the energy in microjoules between two counter reads,
// handling a single wraparound at maxUJ. If maxUJ is 0 a decrease is reported as a reset.
func CounterDeltaUJ(prev, cur, maxUJ uint64) (uint64, error) {
	if cur >= prev {
		return cur - prev, nil
	}
	if maxUJ == 0 || prev > maxUJ {
		return 0, errors.New("energy counter went backwards (reset)")
	}
	return (maxUJ - prev) + cur, nil
}

// UJToWh converts microjoules to watt-hours.
func UJToWh(uj uint64) float64 { return float64(uj) / uJPerWh }

// WhFromPower integrates constant power over dt (trapezoid when called with the mean of two samples).
func WhFromPower(watts float64, dt time.Duration) float64 {
	if watts < 0 || dt <= 0 {
		return 0
	}
	return watts * dt.Hours()
}

// AvgPowerW is the average power for energy over a duration.
func AvgPowerW(wh float64, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return wh / d.Hours()
}

// CostPence is energy (Wh) times a tariff in pence per kWh.
func CostPence(wh, pencePerKWh float64) float64 { return wh / 1000 * pencePerKWh }
