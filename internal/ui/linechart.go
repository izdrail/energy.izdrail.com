package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"
)

// Series is one named line on a LineChart. Values align with the chart's XLabels.
type Series struct {
	Name   string
	Color  color.Color
	Values []float64
}

// LineChart is a multi-series line chart in the same dark style as BarChart.
type LineChart struct {
	widget.BaseWidget
	Title, Unit string
	XLabels     []string
	Lines       []Series
}

func NewLineChart(title, unit string) *LineChart {
	c := &LineChart{Title: title, Unit: unit}
	c.ExtendBaseWidget(c)
	return c
}

// SetData replaces the chart data. Every series should have len(XLabels) values;
// shorter series are drawn over the leading points, longer ones truncated.
func (c *LineChart) SetData(x []string, lines ...Series) { c.XLabels = x; c.Lines = lines; c.Refresh() }

func (c *LineChart) MinSize() fyne.Size { return fyne.NewSize(320, 200) }

func (c *LineChart) CreateRenderer() fyne.WidgetRenderer { return &lineRenderer{c: c} }

type lineRenderer struct {
	c    *LineChart
	objs []fyne.CanvasObject
}

func (r *lineRenderer) Destroy()                     {}
func (r *lineRenderer) MinSize() fyne.Size           { return r.c.MinSize() }
func (r *lineRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *lineRenderer) Layout(fyne.Size)             {}

func (r *lineRenderer) Refresh() {
	c := r.c
	sz := c.Size()
	grid := color.NRGBA{R: 255, G: 255, B: 255, A: 0x26}
	muted := color.NRGBA{R: 0xa0, G: 0xa8, B: 0xb8, A: 0xff}
	white := color.NRGBA{R: 0xee, G: 0xf1, B: 0xf6, A: 0xff}
	r.objs = r.objs[:0]
	bg := canvas.NewRectangle(color.NRGBA{R: 0x1b, G: 0x1f, B: 0x27, A: 0xff})
	bg.CornerRadius = 10
	bg.Resize(sz)
	r.objs = append(r.objs, bg, text(c.Title, 14, 8, white, 14, true))
	// legend
	lx := sz.Width - float32(60+len(c.Lines)*70)
	for _, s := range c.Lines {
		if s.Name == "" {
			continue
		}
		sw := canvas.NewRectangle(s.Color)
		sw.Move(fyne.NewPos(lx, 12))
		sw.Resize(fyne.NewSize(10, 10))
		r.objs = append(r.objs, sw, text(s.Name, lx+14, 8, muted, 12, false))
		lx += 70
	}
	plotW, plotH := sz.Width-padL-padR, sz.Height-padT-padB
	if plotW <= 0 || plotH <= 0 {
		return
	}
	var mx float64
	n := len(c.XLabels)
	for _, s := range c.Lines {
		if len(s.Values) > n {
			n = len(s.Values)
		}
		for _, v := range s.Values {
			if v > mx {
				mx = v
			}
		}
	}
	top := niceMax(mx)
	for i := 0; i <= 4; i++ {
		y := padT + plotH - plotH*float32(i)/4
		ln := canvas.NewLine(grid)
		ln.Position1, ln.Position2 = fyne.NewPos(padL, y), fyne.NewPos(padL+plotW, y)
		r.objs = append(r.objs, ln, text(fmt.Sprintf("%.3g", top*float64(i)/4), 6, y-8, muted, 11, false))
	}
	r.objs = append(r.objs, text(c.Unit, 6, padT-20, muted, 11, false))
	if n == 0 {
		r.objs = append(r.objs, text("No data recorded for this range yet", padL+20, padT+plotH/2-8, muted, 13, false))
		canvas.Refresh(c)
		return
	}
	// x labels, thinned to fit
	slot := plotW / float32(n)
	every := 1
	for float32(every)*slot < 44 {
		every++
	}
	for i, lab := range c.XLabels {
		if i%every == 0 {
			r.objs = append(r.objs, text(lab, padL+slot*float32(i), padT+plotH+4, muted, 11, false))
		}
	}
	// series
	for _, s := range c.Lines {
		pts := s.Values
		if len(pts) > n {
			pts = pts[:n]
		}
		if len(pts) == 0 {
			continue
		}
		col := s.Color
		if col == nil {
			col = colA
		}
		step := 1 // decimate to at most ~600 segments
		for len(pts)/step > 600 {
			step++
		}
		px := func(i int) (float32, float32) {
			x := padL + slot*(float32(i)+0.5)
			y := padT + plotH - float32(pts[i]/top)*plotH
			return x, y
		}
		var lastX, lastY float32
		for i := 0; i < len(pts); i += step {
			j := i
			if i+step >= len(pts) && i != len(pts)-1 {
				j = len(pts) - 1 // always land on the true last point
			}
			x, y := px(j)
			if i > 0 {
				ln := canvas.NewLine(col)
				ln.Position1, ln.Position2 = fyne.NewPos(lastX, lastY), fyne.NewPos(x, y)
				ln.StrokeWidth = 2
				r.objs = append(r.objs, ln)
			}
			lastX, lastY = x, y
		}
	}
	canvas.Refresh(c)
}
