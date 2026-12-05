package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Bar is one chart column, stacked from A (bottom) and B (top).
type Bar struct {
	Label  string // x axis label
	Detail string // shown on hover
	A, B   float64
}

var (
	colA = color.NRGBA{R: 0x4f, G: 0x9d, B: 0xff, A: 0xff} // CPU
	colB = color.NRGBA{R: 0x3d, G: 0xd6, B: 0x8c, A: 0xff} // GPU
)

// BarChart is a stacked bar chart with hover details. Values are plain numbers; Unit labels the axis.
type BarChart struct {
	widget.BaseWidget
	Title        string
	Unit         string
	NameA, NameB string
	bars         []Bar
	hover        int
}

func NewBarChart(title, unit, nameA, nameB string) *BarChart {
	c := &BarChart{Title: title, Unit: unit, NameA: nameA, NameB: nameB, hover: -1}
	c.ExtendBaseWidget(c)
	return c
}

func (c *BarChart) SetBars(b []Bar) { c.bars = b; c.hover = -1; c.Refresh() }

// Bars returns the current bars (tests).
func (c *BarChart) Bars() []Bar { return c.bars }

func (c *BarChart) MinSize() fyne.Size { return fyne.NewSize(320, 200) }

func (c *BarChart) MouseIn(*desktop.MouseEvent) {}
func (c *BarChart) MouseOut()                   { c.hover = -1; c.Refresh() }
func (c *BarChart) MouseMoved(e *desktop.MouseEvent) {
	c.hover = c.indexAt(e.Position.X)
	c.Refresh()
}

const padL, padR, padT, padB = 52, 12, 46, 24

func (c *BarChart) indexAt(x float32) int {
	n := len(c.bars)
	w := c.Size().Width - padL - padR
	if n == 0 || w <= 0 || x < padL || x > padL+w {
		return -1
	}
	return int((x - padL) / (w / float32(n)))
}

func (c *BarChart) CreateRenderer() fyne.WidgetRenderer { return &chartRenderer{c: c} }

type chartRenderer struct {
	c    *BarChart
	objs []fyne.CanvasObject
}

func (r *chartRenderer) Destroy()                     {}
func (r *chartRenderer) MinSize() fyne.Size           { return r.c.MinSize() }
func (r *chartRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *chartRenderer) Layout(fyne.Size)             {}

func text(s string, x, y float32, col color.Color, size float32, bold bool) *canvas.Text {
	t := canvas.NewText(s, col)
	t.TextSize = size
	t.TextStyle.Bold = bold
	t.Move(fyne.NewPos(x, y))
	return t
}

func niceMax(v float64) float64 {
	if v <= 0 {
		return 1
	}
	m := 1.0
	for m < v {
		m *= 10
	}
	for _, f := range []float64{0.2, 0.25, 0.5, 1} {
		if m*f >= v {
			return m * f
		}
	}
	return m
}

func (r *chartRenderer) Refresh() {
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
	lx := sz.Width - 150
	for i, n := range []string{c.NameA, c.NameB} {
		if n == "" {
			continue
		}
		col := []color.Color{colA, colB}[i]
		sw := canvas.NewRectangle(col)
		sw.Move(fyne.NewPos(lx, 12))
		sw.Resize(fyne.NewSize(10, 10))
		r.objs = append(r.objs, sw, text(n, lx+14, 8, muted, 12, false))
		lx += 62
	}
	plotW, plotH := sz.Width-padL-padR, sz.Height-padT-padB
	if plotW <= 0 || plotH <= 0 {
		return
	}
	var mx float64
	for _, b := range c.bars {
		if b.A+b.B > mx {
			mx = b.A + b.B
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
	n := len(c.bars)
	if n == 0 {
		r.objs = append(r.objs, text("No data recorded for this range yet", padL+20, padT+plotH/2-8, muted, 13, false))
		canvas.Refresh(c)
		return
	}
	slot := plotW / float32(n)
	bw := slot * 0.7
	every := 1
	for float32(every)*slot < 44 {
		every++
	}
	for i, b := range c.bars {
		x := padL + slot*float32(i) + (slot-bw)/2
		ha := float32(b.A/top) * plotH
		hb := float32(b.B/top) * plotH
		a := canvas.NewRectangle(colA)
		a.Move(fyne.NewPos(x, padT+plotH-ha))
		a.Resize(fyne.NewSize(bw, ha))
		bb := canvas.NewRectangle(colB)
		bb.Move(fyne.NewPos(x, padT+plotH-ha-hb))
		bb.Resize(fyne.NewSize(bw, hb))
		if i == c.hover {
			hl := canvas.NewRectangle(color.NRGBA{R: 255, G: 255, B: 255, A: 0x18})
			hl.Move(fyne.NewPos(padL+slot*float32(i), padT))
			hl.Resize(fyne.NewSize(slot, plotH))
			r.objs = append(r.objs, hl)
		}
		r.objs = append(r.objs, a, bb)
		if i%every == 0 {
			r.objs = append(r.objs, text(b.Label, x-4, padT+plotH+4, muted, 11, false))
		}
	}
	if c.hover >= 0 && c.hover < n {
		tip := c.bars[c.hover].Detail
		tw := float32(len(tip))*6.6 + 16
		tx := padL + slot*float32(c.hover) + slot/2 - tw/2
		if tx < 4 {
			tx = 4
		}
		if tx+tw > sz.Width-4 {
			tx = sz.Width - 4 - tw
		}
		box := canvas.NewRectangle(color.NRGBA{R: 0x0c, G: 0x0e, B: 0x12, A: 0xf0})
		box.CornerRadius = 6
		box.Move(fyne.NewPos(tx, padT+2))
		box.Resize(fyne.NewSize(tw, 24))
		r.objs = append(r.objs, box, text(tip, tx+8, padT+6, white, 12, false))
	}
	canvas.Refresh(c)
}
