package store

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T, p string) *Store {
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPersistAndRecoverAfterCrash(t *testing.T) {
	p := filepath.Join(t.TempDir(), "e.db")
	s := open(t, p)
	t0 := time.Unix(1_700_000_000, 0)
	id, _ := s.NewSession(t0, 25)
	ss := &Session{ID: id, Started: t0, LastSeen: t0.Add(10 * time.Second), ActiveSeconds: 10, CPUWh: 1, GPUWh: 2, CostPence: 0.075, TariffPence: 25, CPUKind: "measured", GPUKind: "integrated", State: "running"}
	if err := s.Flush(ss, []Sample{{SessionID: id, TS: t0.Add(10 * time.Second), Seconds: 10, CPUWh: 1, GPUWh: 2, TariffPence: 25}}); err != nil {
		t.Fatal(err)
	}
	s.Close() // simulate crash: session never ended
	s = open(t, p)
	defer s.Close()
	n, err := s.RecoverOpen()
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	got, _ := s.Session(id)
	if got.Ended == nil || !got.Ended.Equal(ss.LastSeen) || got.State != "recovered" || got.CPUWh != 1 || got.GPUWh != 2 {
		t.Fatalf("%+v", got)
	}
	cpu, gpu, cost, _ := s.Lifetime()
	if cpu != 1 || gpu != 2 || math.Abs(cost-0.075) > 1e-12 {
		t.Fatal(cpu, gpu, cost)
	}
	if n, _ := s.RecoverOpen(); n != 0 {
		t.Fatal("recovery must be idempotent")
	}
}

func TestAggregateHourlySplitsBoundary(t *testing.T) {
	loc := time.UTC
	// 60s interval ending 10:00:30 => 30s in the 09:00 hour, 30s in the 10:00 hour
	end := time.Date(2026, 3, 1, 10, 0, 30, 0, loc)
	b := Aggregate([]Sample{{TS: end, Seconds: 60, CPUWh: 2, GPUWh: 4, TariffPence: 30}}, loc, false)
	if len(b) != 2 || b[0].Start.Hour() != 9 || math.Abs(b[0].TotalWh()-3) > 1e-9 || math.Abs(b[1].TotalWh()-3) > 1e-9 {
		t.Fatalf("%+v", b)
	}
	if math.Abs(b[0].CostPence+b[1].CostPence-6.0/1000*30) > 1e-12 {
		t.Fatal("cost must be conserved")
	}
}

func TestAggregateDailyAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("no tzdata")
	}
	// UK clocks go forward 2026-03-29 01:00 UTC. Sample ending 00:30 UTC on the 29th belongs to the 29th (local midnight = 00:00 UTC).
	// Sample ending 23:30 UTC on the 29th is 00:30 BST on the 30th.
	a := Sample{TS: time.Date(2026, 3, 29, 0, 30, 0, 0, time.UTC), Seconds: 1800, CPUWh: 1, TariffPence: 10}
	b := Sample{TS: time.Date(2026, 3, 29, 23, 30, 0, 0, time.UTC), Seconds: 1800, CPUWh: 1, TariffPence: 10}
	out := Aggregate([]Sample{a, b}, loc, true)
	if len(out) != 2 || out[0].Start.Day() != 29 || out[1].Start.Day() != 30 || out[0].CPUWh != 1 || out[1].CPUWh != 1 {
		t.Fatalf("%+v", out)
	}
	// the transition day is 23h long
	if d := out[1].Start.Sub(out[0].Start); d != 23*time.Hour {
		t.Fatal(d)
	}
}

func TestAggregateTariffChange(t *testing.T) {
	loc := time.UTC
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, loc)
	b := Aggregate([]Sample{
		{TS: t0.Add(10 * time.Minute), Seconds: 600, CPUWh: 1000, TariffPence: 20},
		{TS: t0.Add(20 * time.Minute), Seconds: 600, CPUWh: 1000, TariffPence: 30},
	}, loc, false)
	if len(b) != 1 || math.Abs(b[0].CostPence-50) > 1e-9 {
		t.Fatalf("%+v", b)
	}
}

func TestPruneAndExport(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "p.db"))
	defer s.Close()
	old := time.Unix(1_600_000_000, 0)
	recent := time.Unix(1_700_000_000, 0)
	for _, st := range []time.Time{old, recent} {
		id, _ := s.NewSession(st, 20)
		e := st.Add(time.Hour)
		s.Flush(&Session{ID: id, Started: st, Ended: &e, LastSeen: e, CPUWh: 1, TariffPence: 20, CPUKind: "measured", GPUKind: "unavailable", State: "stopped"},
			[]Sample{{SessionID: id, TS: e, Seconds: 3600, CPUWh: 1, TariffPence: 20}})
	}
	n, err := s.Prune(time.Unix(1_650_000_000, 0))
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	ss, _ := s.Sessions(10)
	if len(ss) != 1 || !ss[0].Started.Equal(recent) {
		t.Fatal("wrong session survived")
	}
	smp, _ := s.Samples(time.Unix(0, 0), time.Unix(2_000_000_000, 0))
	if len(smp) != 1 {
		t.Fatal("orphan samples", len(smp))
	}
	var b strings.Builder
	if err := s.ExportCSV(&b); err != nil || strings.Count(b.String(), "\n") != 2 || !strings.Contains(b.String(), "cpu_wh") {
		t.Fatal(b.String(), err)
	}
}

func TestTotals(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	day1 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	day2 := day1.AddDate(0, 0, 5)
	for i, start := range []time.Time{day1, day2} {
		id, err := st.NewSession(start, 26.32)
		if err != nil {
			t.Fatal(err)
		}
		s := &Session{ID: id, Started: start, LastSeen: start.Add(time.Hour), ActiveSeconds: 3600,
			CPUWh: 100 * float64(i+1), GPUWh: 50 * float64(i+1), CostPence: 150 * float64(i+1) * 26.32 / 1000 * 10, TariffPence: 26.32, State: "closed"}
		end := start.Add(time.Hour)
		s.Ended = &end
		if err := st.Flush(s, []Sample{
			{SessionID: id, TS: start.Add(30 * time.Minute), Seconds: 1800, CPUWh: 50 * float64(i+1), GPUWh: 25 * float64(i+1), TariffPence: 26.32},
			{SessionID: id, TS: start.Add(time.Hour), Seconds: 1800, CPUWh: 50 * float64(i+1), GPUWh: 25 * float64(i+1), TariffPence: 26.32},
		}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := st.Totals(time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if all.Samples != 4 {
		t.Fatalf("samples = %d, want 4", all.Samples)
	}
	if all.CPUWh != 300 || all.GPUWh != 150 {
		t.Fatalf("energy = %v/%v Wh, want 300/150", all.CPUWh, all.GPUWh)
	}
	wantCost := 450.0 / 1000 * 26.32 // 300+150 Wh at 26.32 p/kWh
	if d := all.CostPence - wantCost; d > 0.001 || d < -0.001 {
		t.Fatalf("cost = %v pence, want %v", all.CostPence, wantCost)
	}
	if !all.FirstEver.Equal(day1) {
		t.Fatalf("first ever = %v, want %v", all.FirstEver, day1)
	}
	if !all.FirstInRange.Equal(day1.Add(30 * time.Minute)) {
		t.Fatalf("first in range = %v", all.FirstInRange)
	}
	// since filter: only the second session's samples
	part, err := st.Totals(day2.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if part.Samples != 2 || part.CPUWh != 200 {
		t.Fatalf("filtered: samples=%d cpu=%v, want 2/200", part.Samples, part.CPUWh)
	}
	if !part.FirstEver.Equal(day1) {
		t.Fatalf("first ever must ignore the since filter: %v", part.FirstEver)
	}
	// empty db
	st2, _ := Open(filepath.Join(t.TempDir(), "e.db"))
	defer st2.Close()
	zero, err := st2.Totals(time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if zero.Samples != 0 || !zero.FirstEver.IsZero() {
		t.Fatalf("empty db totals = %+v", zero)
	}
}
