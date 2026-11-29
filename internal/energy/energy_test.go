package energy

import (
	"math"
	"testing"
	"time"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCounterDelta(t *testing.T) {
	d, err := CounterDeltaUJ(100, 250, 1000)
	if err != nil || d != 150 {
		t.Fatal(d, err)
	}
	d, err = CounterDeltaUJ(900, 50, 1000) // wrap
	if err != nil || d != 150 {
		t.Fatal(d, err)
	}
	if _, err = CounterDeltaUJ(900, 50, 0); err == nil {
		t.Fatal("expected reset error without max range")
	}
}

func TestPowerToEnergy(t *testing.T) {
	if !near(WhFromPower(100, time.Hour), 100) || !near(WhFromPower(60, 30*time.Minute), 30) {
		t.Fatal("wh")
	}
	if WhFromPower(-5, time.Hour) != 0 || WhFromPower(5, -time.Second) != 0 {
		t.Fatal("negatives must be 0")
	}
	if !near(UJToWh(3_600_000_000), 1) {
		t.Fatal("uj->wh")
	}
	if !near(AvgPowerW(50, 30*time.Minute), 100) {
		t.Fatal("avg")
	}
}

func TestCost(t *testing.T) {
	// 2 kWh at 25.5 p/kWh = 51 p
	if !near(CostPence(2000, 25.5), 51) {
		t.Fatal(CostPence(2000, 25.5))
	}
}

func TestKindWeaker(t *testing.T) {
	if Weaker(Measured, Integrated) != Integrated || Weaker(Unavailable, Measured) != Measured || Weaker(Estimated, Measured) != Estimated {
		t.Fatal("weaker")
	}
}
