package ui

// Pure aggregations behind the analytics charts, kept fyne-free so tests can drive them.

import (
	"fmt"
	"time"

	"energy.izdrail.com/internal/store"
)

// hourlyProfile averages recorded energy per hour of day (0-23) across the days covered
// by samples, in loc. Bars are stacked CPU + GPU Wh.
func hourlyProfile(smp []store.Sample, loc *time.Location) []Bar {
	var cpu, gpu [24]float64
	days := map[string]bool{}
	for _, p := range smp {
		t := p.TS.In(loc)
		cpu[t.Hour()] += p.CPUWh
		gpu[t.Hour()] += p.GPUWh
		days[t.Format("2006-01-02")] = true
	}
	n := len(days)
	if n == 0 {
		return nil
	}
	out := make([]Bar, 24)
	for h := 0; h < 24; h++ {
		c, g := cpu[h]/float64(n), gpu[h]/float64(n)
		out[h] = Bar{Label: fmt.Sprintf("%02d", h), A: c, B: g,
			Detail: fmt.Sprintf("%02d:00 avg  CPU %.1f Wh  GPU %.1f Wh  total %.1f Wh", h, c, g, c+g)}
	}
	return out
}

// cumulativeCost turns per-day cost buckets into a running total in pounds.
func cumulativeCost(days []store.Bucket, loc *time.Location) (labels []string, vals []float64) {
	var sum float64
	for _, d := range days {
		sum += d.CostPence / 100
		labels = append(labels, d.Start.In(loc).Format("02 Jan"))
		vals = append(vals, sum)
	}
	return labels, vals
}

// powerSeries converts energy buckets into average watts per series (Wh / bucket hours).
func powerSeries(buckets []store.Bucket, bucketHours float64, loc *time.Location, lab string) (labels []string, cpuW, gpuW []float64) {
	if bucketHours <= 0 {
		bucketHours = 1
	}
	for _, b := range buckets {
		labels = append(labels, b.Start.In(loc).Format(lab))
		cpuW = append(cpuW, b.CPUWh/bucketHours)
		gpuW = append(gpuW, b.GPUWh/bucketHours)
	}
	return labels, cpuW, gpuW
}

// sessionCostBars is one bar per session, oldest first, at most limit bars (the newest).
func sessionCostBars(ss []*store.Session, loc *time.Location, limit int) []Bar {
	if len(ss) > limit {
		ss = ss[:limit]
	}
	out := make([]Bar, 0, len(ss))
	for i := len(ss) - 1; i >= 0; i-- { // Sessions() is newest-first; draw oldest first
		s := ss[i]
		out = append(out, Bar{Label: s.Started.In(loc).Format("02 Jan"), A: 0, B: s.CostPence / 100,
			Detail: fmt.Sprintf("%s  %s  %s", s.Started.In(loc).Format("Mon 02 Jan 15:04"), gbp(s.CostPence), kwh(s.TotalWh()))})
	}
	return out
}

// totalsSinceStart resolves the counter start: the reset date when set, else the
// first-ever session. ok is false when nothing has ever been recorded.
func totalsSinceStart(cfgSince time.Time, hasReset bool, firstEver time.Time) (time.Time, bool) {
	if hasReset {
		return cfgSince, true
	}
	if firstEver.IsZero() {
		return time.Time{}, false
	}
	return firstEver, true
}
