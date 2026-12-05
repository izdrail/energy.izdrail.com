package ui

import (
	"testing"
	"time"

	"energy.izdrail.com/internal/store"
)

func TestHourlyProfile(t *testing.T) {
	loc := time.UTC
	var smp []store.Sample
	// two days: 10:00 and 11:00 buckets each day
	for d := 0; d < 2; d++ {
		day := time.Date(2026, 11, 20+d, 0, 0, 0, 0, loc)
		smp = append(smp,
			store.Sample{TS: day.Add(10*time.Hour + 30*time.Minute), Seconds: 1800, CPUWh: 20, GPUWh: 10, TariffPence: 26},
			store.Sample{TS: day.Add(11*time.Hour + 30*time.Minute), Seconds: 1800, CPUWh: 40, GPUWh: 20, TariffPence: 26})
	}
	bars := hourlyProfile(smp, loc)
	if len(bars) != 24 {
		t.Fatalf("want 24 bars, got %d", len(bars))
	}
	if bars[10].A != 20 || bars[10].B != 10 {
		t.Fatalf("10:00 avg = %v/%v, want 20/10", bars[10].A, bars[10].B)
	}
	if bars[11].A != 40 || bars[0].A != 0 {
		t.Fatalf("11:00 avg %v, midnight %v", bars[11].A, bars[0].A)
	}
	if hourlyProfile(nil, loc) != nil {
		t.Fatal("no samples must give no bars")
	}
}

func TestCumulativeCost(t *testing.T) {
	loc := time.UTC
	days := []store.Bucket{
		{Start: time.Date(2026, 11, 20, 0, 0, 0, 0, loc), CostPence: 100},
		{Start: time.Date(2026, 11, 21, 0, 0, 0, 0, loc), CostPence: 250},
	}
	labels, vals := cumulativeCost(days, loc)
	if len(labels) != 2 || vals[0] != 1.0 || vals[1] != 3.5 {
		t.Fatalf("cumulative = %v %v", labels, vals)
	}
}

func TestPowerSeries(t *testing.T) {
	loc := time.UTC
	b := []store.Bucket{{Start: time.Date(2026, 11, 20, 10, 0, 0, 0, loc), CPUWh: 20, GPUWh: 10}}
	_, cpuW, gpuW := powerSeries(b, 1, loc, "15:04")
	if cpuW[0] != 20 || gpuW[0] != 10 {
		t.Fatalf("hourly avg W = %v/%v", cpuW, gpuW)
	}
	_, cpuW, _ = powerSeries(b, 24, loc, "02 Jan")
	if cpuW[0] != 20.0/24 {
		t.Fatalf("daily avg W = %v", cpuW)
	}
}

func TestSessionCostBars(t *testing.T) {
	loc := time.UTC
	mk := func(day int, pence float64) *store.Session {
		return &store.Session{Started: time.Date(2026, 11, day, 9, 0, 0, 0, loc), CostPence: pence}
	}
	rows := []*store.Session{mk(21, 200), mk(20, 100)} // Sessions() is newest-first
	bars := sessionCostBars(rows, loc, 40)
	if len(bars) != 2 || bars[0].B != 1.0 || bars[1].B != 2.0 {
		t.Fatalf("bars = %+v", bars)
	}
}

func TestTotalsSinceStart(t *testing.T) {
	first := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	reset := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	if s, ok := totalsSinceStart(time.Time{}, false, first); !ok || !s.Equal(first) {
		t.Fatal("default must be first-ever", s, ok)
	}
	if s, ok := totalsSinceStart(reset, true, first); !ok || !s.Equal(reset) {
		t.Fatal("reset wins", s, ok)
	}
	if _, ok := totalsSinceStart(time.Time{}, false, time.Time{}); ok {
		t.Fatal("no data must not be ok")
	}
}
