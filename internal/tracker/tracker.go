// Package tracker runs the start/pause/resume/stop state machine and turns sensor reads into stored samples.
package tracker

import (
	"errors"
	"sync"
	"time"

	"energy.izdrail.com/internal/energy"
	"energy.izdrail.com/internal/hw"
	"energy.izdrail.com/internal/store"
)

type State string

const (
	Idle    State = "idle"
	Running State = "running"
	Paused  State = "paused"
)

type SensorStatus struct {
	ID     string
	Domain hw.Domain
	OK     bool
	Err    string
	Kind   energy.Kind
	LastOK time.Time
}

type Snapshot struct {
	State         State
	SessionID     int64
	Started       time.Time
	ActiveSeconds float64
	CPUWatts      float64
	GPUWatts      float64
	CPUWh, GPUWh  float64
	CostPence     float64
	CPUKind       energy.Kind
	GPUKind       energy.Kind
	Sensors       []SensorStatus
}

type Config struct {
	Sensors    []hw.Sensor
	Store      *store.Store
	TariffFn   func() float64 // pence per kWh at call time
	MaxGap     time.Duration  // longer gaps (sleep, stall) are not integrated
	FlushEvery int            // samples per DB batch
}

type base struct {
	at      time.Time
	counter *uint64
	power   *float64
}

type Tracker struct {
	mu    sync.Mutex
	cfg   Config
	state State
	sess  *store.Session
	prev  map[string]base
	stat  map[string]*SensorStatus
	batch []store.Sample
	cpuW  float64
	gpuW  float64
	lastT time.Time
}

func New(cfg Config) *Tracker {
	if cfg.MaxGap == 0 {
		cfg.MaxGap = 30 * time.Second
	}
	if cfg.FlushEvery == 0 {
		cfg.FlushEvery = 10
	}
	t := &Tracker{cfg: cfg, state: Idle, prev: map[string]base{}, stat: map[string]*SensorStatus{}}
	for _, s := range cfg.Sensors {
		t.stat[s.ID()] = &SensorStatus{ID: s.ID(), Domain: s.Domain()}
	}
	return t
}

var ErrState = errors.New("invalid state for this action")

func (t *Tracker) Start(now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state != Idle {
		return ErrState
	}
	tariff := t.cfg.TariffFn()
	id, err := t.cfg.Store.NewSession(now, tariff)
	if err != nil {
		return err
	}
	t.sess = &store.Session{ID: id, Started: now, LastSeen: now, TariffPence: tariff, CPUKind: "unavailable", GPUKind: "unavailable", State: "running"}
	t.state = Running
	t.prev = map[string]base{}
	t.lastT = now
	return nil
}

func (t *Tracker) Pause(now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state != Running {
		return ErrState
	}
	t.tickLocked(now) // capture up to the pause instant
	t.state = Paused
	t.sess.State = "paused"
	t.prev = map[string]base{}
	t.cpuW, t.gpuW = 0, 0
	return t.flushLocked()
}

func (t *Tracker) Resume(now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state != Paused {
		return ErrState
	}
	t.state = Running
	t.sess.State = "running"
	t.prev = map[string]base{} // re-baseline: paused time is never counted
	t.lastT = now
	return nil
}

func (t *Tracker) Stop(now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state == Idle {
		return ErrState
	}
	if t.state == Running {
		t.tickLocked(now)
	}
	end := now
	t.sess.Ended = &end
	t.sess.State = "stopped"
	err := t.flushLocked()
	t.state = Idle
	t.sess = nil
	t.cpuW, t.gpuW = 0, 0
	return err
}

// Tick reads all sensors once. Call every sampling interval while Running.
func (t *Tracker) Tick(now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state != Running {
		return nil
	}
	t.tickLocked(now)
	if len(t.batch) >= t.cfg.FlushEvery {
		return t.flushLocked()
	}
	return nil
}

func (t *Tracker) tickLocked(now time.Time) {
	dt := now.Sub(t.lastT)
	if dt < 0 { // clock stepped back: rebaseline, count nothing
		t.prev = map[string]base{}
		t.lastT = now
		return
	}
	var cpuWh, gpuWh, cpuW, gpuW float64
	var cpuOK, gpuOK bool
	for _, s := range t.cfg.Sensors {
		st := t.stat[s.ID()]
		r, err := s.Read(now)
		if err != nil {
			st.OK, st.Err, st.Kind = false, err.Error(), energy.Unavailable
			delete(t.prev, s.ID()) // never bridge an outage with a fake delta
			continue
		}
		st.OK, st.Err, st.Kind, st.LastOK = true, "", r.Kind(), now
		p, had := t.prev[s.ID()]
		t.prev[s.ID()] = base{at: now, counter: r.CounterUJ, power: r.PowerW}
		if !had {
			continue
		}
		gap := now.Sub(p.at)
		if gap > t.cfg.MaxGap || gap <= 0 {
			continue // sleep/stall: re-baselined, interval not counted
		}
		var wh float64
		switch {
		case r.CounterUJ != nil && p.counter != nil:
			d, err := energy.CounterDeltaUJ(*p.counter, *r.CounterUJ, r.MaxUJ)
			if err != nil {
				continue
			}
			wh = energy.UJToWh(d)
		case r.PowerW != nil && p.power != nil:
			wh = energy.WhFromPower((*r.PowerW+*p.power)/2, gap)
		default:
			continue
		}
		w := energy.AvgPowerW(wh, gap)
		if s.Domain() == hw.CPU {
			cpuWh += wh
			cpuW += w
			cpuOK = true
			t.sess.CPUKind = energy.Weaker(kindOf(t.sess.CPUKind), r.Kind()).String()
		} else {
			gpuWh += wh
			gpuW += w
			gpuOK = true
			t.sess.GPUKind = energy.Weaker(kindOf(t.sess.GPUKind), r.Kind()).String()
		}
	}
	t.lastT = now
	if !cpuOK {
		cpuW = 0
	}
	if !gpuOK {
		gpuW = 0
	}
	t.cpuW, t.gpuW = cpuW, gpuW
	if !cpuOK && !gpuOK {
		return
	}
	tariff := t.cfg.TariffFn()
	t.sess.CPUWh += cpuWh
	t.sess.GPUWh += gpuWh
	t.sess.ActiveSeconds += dt.Seconds()
	t.sess.TariffPence = tariff
	t.sess.CostPence += energy.CostPence(cpuWh+gpuWh, tariff)
	t.sess.LastSeen = now
	t.batch = append(t.batch, store.Sample{SessionID: t.sess.ID, TS: now, Seconds: dt.Seconds(), CPUWh: cpuWh, GPUWh: gpuWh, TariffPence: tariff})
}

func kindOf(s string) energy.Kind {
	switch s {
	case "measured":
		return energy.Measured
	case "integrated":
		return energy.Integrated
	case "estimated":
		return energy.Estimated
	}
	return energy.Unavailable
}

func (t *Tracker) flushLocked() error {
	if t.sess == nil {
		return nil
	}
	if err := t.cfg.Store.Flush(t.sess, t.batch); err != nil {
		return err // keep batch for retry
	}
	t.batch = t.batch[:0]
	return nil
}

// Flush forces pending samples to disk (call on shutdown signals).
func (t *Tracker) Flush() error { t.mu.Lock(); defer t.mu.Unlock(); return t.flushLocked() }

func (t *Tracker) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := Snapshot{State: t.state, CPUWatts: t.cpuW, GPUWatts: t.gpuW}
	if t.sess != nil {
		s.SessionID, s.Started, s.ActiveSeconds = t.sess.ID, t.sess.Started, t.sess.ActiveSeconds
		s.CPUWh, s.GPUWh, s.CostPence = t.sess.CPUWh, t.sess.GPUWh, t.sess.CostPence
		s.CPUKind, s.GPUKind = kindOf(t.sess.CPUKind), kindOf(t.sess.GPUKind)
	}
	for _, sensor := range t.cfg.Sensors {
		s.Sensors = append(s.Sensors, *t.stat[sensor.ID()])
	}
	return s
}
