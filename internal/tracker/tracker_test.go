package tracker

import (
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"

	"energy.izdrail.com/internal/hw"
	"energy.izdrail.com/internal/store"
)

type fake struct {
	id      string
	dom     hw.Domain
	counter uint64
	max     uint64
	power   float64
	useCtr  bool
	fail    bool
}

func (f *fake) ID() string        { return f.id }
func (f *fake) Domain() hw.Domain { return f.dom }
func (f *fake) Read(now time.Time) (hw.Reading, error) {
	if f.fail {
		return hw.Reading{}, hw.ErrUnavailable
	}
	r := hw.Reading{At: now}
	if f.useCtr {
		c := f.counter
		r.CounterUJ, r.MaxUJ = &c, f.max
	} else {
		p := f.power
		r.PowerW = &p
	}
	return r, nil
}

var t0 = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

func setup(t *testing.T, tariff *float64, ss ...hw.Sensor) (*Tracker, *store.Store) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(Config{Sensors: ss, Store: st, TariffFn: func() float64 { return *tariff }, MaxGap: 30 * time.Second, FlushEvery: 3}), st
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestCPUGPUAggregationAndCost(t *testing.T) {
	tar := 30.0
	cpu := &fake{id: "cpu", dom: hw.CPU, useCtr: true, max: 1 << 40}
	gpu := &fake{id: "gpu", dom: hw.GPU, power: 100}
	tr, _ := setup(t, &tar, cpu, gpu)
	tr.Start(t0)
	tr.Tick(t0) // baseline
	// 10 s later: CPU counter +50 J-equivalent 50W*10s = 500 J = 5e8 uJ; GPU constant 100 W
	cpu.counter += 500_000_000
	tr.Tick(t0.Add(10 * time.Second))
	s := tr.Snapshot()
	if !near(s.CPUWatts, 50) || !near(s.GPUWatts, 100) {
		t.Fatal(s.CPUWatts, s.GPUWatts)
	}
	wantCPU, wantGPU := 500.0/3600, 1000.0/3600
	if !near(s.CPUWh, wantCPU) || !near(s.GPUWh, wantGPU) {
		t.Fatal(s.CPUWh, s.GPUWh)
	}
	if !near(s.CostPence, (wantCPU+wantGPU)/1000*30) {
		t.Fatal(s.CostPence)
	}
	if s.CPUKind.String() != "measured" || s.GPUKind.String() != "integrated" {
		t.Fatal("kinds", s.CPUKind, s.GPUKind)
	}
}

func TestPauseResumeDoesNotCountPausedTime(t *testing.T) {
	tar := 30.0
	g := &fake{id: "gpu", dom: hw.GPU, power: 360}
	tr, st := setup(t, &tar, g)
	tr.Start(t0)
	tr.Tick(t0)
	tr.Tick(t0.Add(10 * time.Second)) // 360W*10s = 1 Wh
	if err := tr.Pause(t0.Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// an hour paused: Tick must be a no-op
	tr.Tick(t0.Add(time.Hour))
	if err := tr.Resume(t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	tr.Tick(t0.Add(time.Hour)) // baseline only
	tr.Tick(t0.Add(time.Hour + 10*time.Second))
	snap := tr.Snapshot()
	if !near(snap.GPUWh, 2) || !near(snap.ActiveSeconds, 20) {
		t.Fatal(snap.GPUWh, snap.ActiveSeconds)
	}
	if err := tr.Stop(t0.Add(time.Hour + 10*time.Second)); err != nil {
		t.Fatal(err)
	}
	got, _ := st.Session(snap.SessionID)
	if got.Ended == nil || got.State != "stopped" || !near(got.GPUWh, 2) {
		t.Fatalf("%+v", got)
	}
	if tr.Pause(t0) == nil || tr.Resume(t0) == nil || tr.Stop(t0) == nil {
		t.Fatal("actions on idle tracker must error")
	}
}

func TestCounterWraparound(t *testing.T) {
	tar := 10.0
	cpu := &fake{id: "cpu", dom: hw.CPU, useCtr: true, max: 1_000_000_000, counter: 900_000_000}
	tr, _ := setup(t, &tar, cpu)
	tr.Start(t0)
	tr.Tick(t0)
	cpu.counter = 100_000_000 // wrapped: delta = 200e6 uJ
	tr.Tick(t0.Add(5 * time.Second))
	if !near(tr.Snapshot().CPUWh, 200.0/3600) {
		t.Fatal(tr.Snapshot().CPUWh)
	}
}

func TestMissingSensorKeepsTrackingAndFlagsIt(t *testing.T) {
	tar := 10.0
	cpu := &fake{id: "cpu", dom: hw.CPU, power: 60}
	gpu := &fake{id: "gpu", dom: hw.GPU, power: 100, fail: true}
	tr, _ := setup(t, &tar, cpu, gpu)
	tr.Start(t0)
	tr.Tick(t0)
	tr.Tick(t0.Add(10 * time.Second))
	s := tr.Snapshot()
	if s.GPUWh != 0 || s.GPUWatts != 0 || s.GPUKind.String() != "unavailable" || !near(s.CPUWh, 600.0/3600) {
		t.Fatalf("%+v", s)
	}
	var bad *SensorStatus
	for i := range s.Sensors {
		if s.Sensors[i].ID == "gpu" {
			bad = &s.Sensors[i]
		}
	}
	if bad == nil || bad.OK || bad.Err == "" {
		t.Fatal("unavailable sensor must be reported")
	}
}

func TestSensorRecoveryDoesNotBridgeOutage(t *testing.T) {
	tar := 10.0
	cpu := &fake{id: "cpu", dom: hw.CPU, useCtr: true, max: 1 << 40}
	tr, _ := setup(t, &tar, cpu)
	tr.Start(t0)
	tr.Tick(t0)
	cpu.fail = true
	tr.Tick(t0.Add(5 * time.Second))
	cpu.fail = false
	cpu.counter = 9_000_000_000       // huge jump while it was gone
	tr.Tick(t0.Add(10 * time.Second)) // re-baseline, nothing counted
	if tr.Snapshot().CPUWh != 0 {
		t.Fatal("outage must not be bridged")
	}
	cpu.counter += 36_000_000 // 0.01 Wh
	tr.Tick(t0.Add(15 * time.Second))
	if !near(tr.Snapshot().CPUWh, 0.01) {
		t.Fatal(tr.Snapshot().CPUWh)
	}
}

func TestSleepAndClockChange(t *testing.T) {
	tar := 10.0
	g := &fake{id: "gpu", dom: hw.GPU, power: 360}
	tr, _ := setup(t, &tar, g)
	tr.Start(t0)
	tr.Tick(t0)
	tr.Tick(t0.Add(10 * time.Second)) // 1 Wh
	tr.Tick(t0.Add(8 * time.Hour))    // slept: gap > MaxGap, not counted
	if !near(tr.Snapshot().GPUWh, 1) {
		t.Fatal("sleep gap counted:", tr.Snapshot().GPUWh)
	}
	tr.Tick(t0.Add(8*time.Hour + 10*time.Second)) // normal again
	tr.Tick(t0.Add(time.Hour))                    // clock stepped backwards
	if !near(tr.Snapshot().GPUWh, 2) {
		t.Fatal(tr.Snapshot().GPUWh)
	}
}

func TestTariffChangeApplied(t *testing.T) {
	tar := 20.0
	g := &fake{id: "gpu", dom: hw.GPU, power: 3600} // 1 Wh per second
	tr, _ := setup(t, &tar, g)
	tr.Start(t0)
	tr.Tick(t0)
	tr.Tick(t0.Add(10 * time.Second)) // 10 Wh @20
	tar = 40
	tr.Tick(t0.Add(20 * time.Second)) // 10 Wh @40
	want := 10.0/1000*20 + 10.0/1000*40
	if !near(tr.Snapshot().CostPence, want) {
		t.Fatal(tr.Snapshot().CostPence, want)
	}
}

func TestBatchedFlushPersistsAndSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.Open(filepath.Join(dir, "x.db"))
	tar := 25.0
	g := &fake{id: "gpu", dom: hw.GPU, power: 3600}
	tr := New(Config{Sensors: []hw.Sensor{g}, Store: st, TariffFn: func() float64 { return tar }, FlushEvery: 3})
	tr.Start(t0)
	for i := 0; i <= 6; i++ {
		tr.Tick(t0.Add(time.Duration(i) * 5 * time.Second))
	}
	st.Close() // crash without Stop; last unflushed batch is allowed to be lost, flushed data is not
	st2, _ := store.Open(filepath.Join(dir, "x.db"))
	defer st2.Close()
	if n, _ := st2.RecoverOpen(); n != 1 {
		t.Fatal("expected one recovered session")
	}
	_, gpu, _, _ := st2.Lifetime()
	if gpu < 25-1e-6 || gpu > 30+1e-6 { // 6 intervals * 5 Wh, flushed in batches of 3
		t.Fatal("persisted gpu wh", gpu)
	}
}

var _ = errors.New
