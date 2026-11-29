// Package hw reads CPU and GPU telemetry behind a small Sensor interface.
package hw

import (
	"errors"
	"time"

	"energy.izdrail.com/internal/energy"
)

type Domain string

const (
	CPU Domain = "cpu"
	GPU Domain = "gpu"
)

// Reading is one sample. Exactly one of CounterUJ / PowerW is normally set.
// CounterUJ is a cumulative counter (preferred, Measured). PowerW is instantaneous (Integrated).
type Reading struct {
	At        time.Time
	CounterUJ *uint64
	MaxUJ     uint64
	PowerW    *float64
}

// Sensor is one physical measurement source. Sensors of the same Domain must not overlap
// (no package + core of the same CPU, no two views of one GPU) so totals are not double counted.
type Sensor interface {
	ID() string
	Domain() Domain
	Read(now time.Time) (Reading, error)
}

var ErrUnavailable = errors.New("sensor unavailable")

func (r Reading) Kind() energy.Kind {
	switch {
	case r.CounterUJ != nil:
		return energy.Measured
	case r.PowerW != nil:
		return energy.Integrated
	}
	return energy.Unavailable
}
