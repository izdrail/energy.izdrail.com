package store

import "time"

type Bucket struct {
	Start        time.Time
	CPUWh, GPUWh float64
	CostPence    float64
}

func (b Bucket) TotalWh() float64 { return b.CPUWh + b.GPUWh }

// Aggregate groups samples into buckets in loc. Each sample belongs to the bucket containing
// the START of its interval (ts - seconds), and intervals crossing a boundary are split
// proportionally so hour/day totals are correct. DST days are 23/25 hours long in loc.
func Aggregate(samples []Sample, loc *time.Location, daily bool) []Bucket {
	idx := map[int64]*Bucket{}
	var order []int64
	trunc := func(t time.Time) time.Time {
		t = t.In(loc)
		if daily {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		}
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, loc)
	}
	next := func(t time.Time) time.Time {
		if daily {
			return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
		}
		return t.Add(time.Hour)
	}
	add := func(start time.Time, frac float64, p Sample) {
		k := start.Unix()
		b, ok := idx[k]
		if !ok {
			b = &Bucket{Start: start}
			idx[k] = b
			order = append(order, k)
		}
		b.CPUWh += p.CPUWh * frac
		b.GPUWh += p.GPUWh * frac
		b.CostPence += (p.CPUWh + p.GPUWh) * frac / 1000 * p.TariffPence
	}
	for _, p := range samples {
		end := p.TS
		dur := time.Duration(p.Seconds * float64(time.Second))
		if dur <= 0 {
			add(trunc(end), 1, p)
			continue
		}
		start := end.Add(-dur)
		cur := start
		for cur.Before(end) {
			b := trunc(cur)
			be := next(b)
			if be.After(end) {
				be = end
			}
			add(b, float64(be.Sub(cur))/float64(dur), p)
			cur = be
		}
	}
	// sort by start
	out := make([]Bucket, 0, len(order))
	for _, k := range order {
		out = append(out, *idx[k])
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Start.Before(out[j-1].Start); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
