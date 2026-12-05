// Package ui is the Fyne desktop interface. It only talks to a Backend, so it can be
// driven by the real daemon (production) or an in-process tracker (tests, screenshots).
package ui

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/energy"
	"energy.izdrail.com/internal/pricing"
	"energy.izdrail.com/internal/store"
	"energy.izdrail.com/internal/tracker"
)

type Backend interface {
	Snapshot() (snap tracker.Snapshot, daemonUp bool)
	Control(cmd string) error // start|pause|resume|stop
	Samples(from, to time.Time) ([]store.Sample, error)
	Sessions(limit int) ([]*store.Session, error)
	Lifetime() (cpuWh, gpuWh, costPence float64, err error)
	Totals(since time.Time) (store.Totals, error)
	Config() config.Config
	SaveConfig(config.Config) error
	EUPrices() ([]pricing.Price, error)
	Rates() *pricing.Rates
	Warnings() []string
	Now() time.Time
	Location() *time.Location
}

type darkTheme struct{ fyne.Theme }

func (d darkTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return d.Theme.Color(n, theme.VariantDark)
}

// Theme returns the app theme (dark, readable).
func Theme() fyne.Theme { return darkTheme{theme.DefaultTheme()} }

func kwh(wh float64) string {
	if wh >= 1000 {
		return fmt.Sprintf("%.3f kWh", wh/1000)
	}
	return fmt.Sprintf("%.2f Wh", wh)
}
func gbp(pence float64) string {
	if pence >= 100 {
		return fmt.Sprintf("£%.2f", pence/100)
	}
	return fmt.Sprintf("%.2fp", pence)
}
func dur(s float64) string {
	d := time.Duration(s) * time.Second
	return fmt.Sprintf("%02d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}

type Window struct {
	be   Backend
	w    fyne.Window
	dash *dashboard
	ana  *analytics
	pr   *pricesTab
	set  *settingsTab
	tabs *container.AppTabs
}

func New(a fyne.App, be Backend) *Window {
	a.Settings().SetTheme(Theme())
	w := a.NewWindow("Energy Tracker")
	ui := &Window{be: be, w: w}
	ui.dash = newDashboard(be)
	ui.ana = newAnalytics(be)
	ui.pr = newPrices(be)
	ui.set = newSettings(be, w)
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon("Dashboard", theme.HomeIcon(), ui.dash.content),
		container.NewTabItemWithIcon("Analytics", theme.GridIcon(), ui.ana.content),
		container.NewTabItemWithIcon("Prices", theme.InfoIcon(), ui.pr.content),
		container.NewTabItemWithIcon("Settings", theme.SettingsIcon(), ui.set.content),
	)
	ui.tabs = tabs
	tabs.OnSelected = func(*container.TabItem) { ui.Refresh() }
	w.SetContent(tabs)
	w.Resize(fyne.NewSize(980, 720))
	ui.Refresh()
	return ui
}

func (u *Window) Window() fyne.Window { return u.w }

// Refresh re-reads backend state. Called by a timer in production and directly in tests.
func (u *Window) Refresh() {
	u.dash.refresh()
	u.ana.refresh()
	u.pr.refresh()
}

func card(title string, body fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(color.NRGBA{R: 0x1b, G: 0x1f, B: 0x27, A: 0xff})
	bg.CornerRadius = 10
	t := canvas.NewText(title, color.NRGBA{R: 0xa0, G: 0xa8, B: 0xb8, A: 0xff})
	t.TextSize = 12
	return container.NewStack(bg, container.NewPadded(container.NewVBox(t, body)))
}

func big(s string, size float32, col color.Color) *canvas.Text {
	t := canvas.NewText(s, col)
	t.TextSize = size
	t.TextStyle.Bold = true
	return t
}

// Fixer is optionally implemented by the production backend for one-click repairs.
type Fixer interface {
	StartDaemon() error
	FixCPUAccess() error
	CPUFixNeeded() bool
}

type dashboard struct {
	fixWG                           sync.WaitGroup
	startSvc, fixCPU                *widget.Button
	controls                        *fyne.Container
	be                              Backend
	content                         fyne.CanvasObject
	total, cost, cpuW, gpuW, allW   *canvas.Text
	tot                             *canvas.Text
	totLines                        *widget.Label
	status                          *widget.Label
	cpuE, gpuE, elapsed, life, note *widget.Label
	warn                            *widget.Label
	start, pause, stop              *widget.Button
}

func newDashboard(be Backend) *dashboard {
	white := color.NRGBA{R: 0xee, G: 0xf1, B: 0xf6, A: 0xff}
	d := &dashboard{be: be,
		total: big("0.000 kWh", 54, white), cost: big("0.00p", 30, colB),
		cpuW: big("-", 26, colA), gpuW: big("-", 26, colB), allW: big("-", 26, white),
		status: widget.NewLabelWithStyle("Idle", fyne.TextAlignTrailing, fyne.TextStyle{Bold: true}),
		cpuE:   widget.NewLabel(""), gpuE: widget.NewLabel(""), elapsed: widget.NewLabel(""),
		life: widget.NewLabel(""), note: widget.NewLabel(""), warn: widget.NewLabel(""),
		tot: big("0.00p", 30, white), totLines: widget.NewLabel(""),
	}
	d.totLines.Wrapping = fyne.TextWrapWord
	d.warn.Wrapping = fyne.TextWrapWord
	d.note.Wrapping = fyne.TextWrapWord
	d.start = widget.NewButtonWithIcon("Start", theme.MediaPlayIcon(), func() { d.do("start") })
	d.pause = widget.NewButtonWithIcon("Pause", theme.MediaPauseIcon(), func() {
		s, _ := d.be.Snapshot()
		if s.State == tracker.Paused {
			d.do("resume")
		} else {
			d.do("pause")
		}
	})
	d.stop = widget.NewButtonWithIcon("Stop", theme.MediaStopIcon(), func() { d.do("stop") })
	d.start.Importance = widget.HighImportance
	d.startSvc = widget.NewButtonWithIcon("Start background service", theme.MediaPlayIcon(), func() { d.fix(func(f Fixer) error { return f.StartDaemon() }) })
	d.fixCPU = widget.NewButtonWithIcon("Fix CPU access", theme.WarningIcon(), func() { d.fix(func(f Fixer) error { return f.FixCPUAccess() }) })
	d.startSvc.Hide()
	d.fixCPU.Hide()
	d.controls = container.NewHBox(d.start, d.pause, d.stop, d.startSvc, d.fixCPU, layout.NewSpacer(), d.status)
	controls := d.controls
	power := container.NewGridWithColumns(3,
		card("CPU power", d.cpuW), card("GPU power", d.gpuW), card("CPU + GPU power", d.allW))
	main := container.NewGridWithColumns(2,
		card("Energy this session", container.NewVBox(d.total, d.cpuE, d.gpuE)),
		card("Cost this session", container.NewVBox(d.cost, d.elapsed, d.note)))
	totalsCard := card("Total cost since tracking started", container.NewVBox(d.tot, d.totLines))
	d.content = container.NewVScroll(container.NewVBox(controls, main, totalsCard, power, card("Lifetime", d.life), card("Sensor status", d.warn)))
	return d
}

func (d *dashboard) fix(f func(Fixer) error) {
	fx, ok := d.be.(Fixer)
	if !ok {
		return
	}
	d.warn.SetText("Working...")
	d.fixWG.Add(1)
	go func() {
		err := f(fx)
		fyne.Do(func() {
			defer d.fixWG.Done()
			if err != nil {
				d.warn.SetText("Fix failed: " + err.Error())
				return
			}
			d.refresh()
		})
	}()
}

func (d *dashboard) do(cmd string) {
	if err := d.be.Control(cmd); err != nil {
		d.warn.SetText("Action failed: " + err.Error())
	}
	d.refresh()
}

func kindWord(k energy.Kind) string {
	switch k {
	case energy.Measured:
		return "measured (hardware counter)"
	case energy.Integrated:
		return "measured power, integrated over time"
	case energy.Estimated:
		return "ESTIMATED"
	}
	return "unavailable"
}

func (d *dashboard) refresh() {
	s, up := d.be.Snapshot()
	cfg := d.be.Config()
	d.total.Text = kwh(s.CPUWh + s.GPUWh)
	d.total.Refresh()
	d.cost.Text = gbp(s.CostPence)
	d.cost.Refresh()
	w := func(t *canvas.Text, v float64, k energy.Kind) {
		if k == energy.Unavailable && s.State != tracker.Idle {
			t.Text = "n/a"
		} else {
			t.Text = fmt.Sprintf("%.1f W", v)
		}
		t.Refresh()
	}
	w(d.cpuW, s.CPUWatts, s.CPUKind)
	w(d.gpuW, s.GPUWatts, s.GPUKind)
	d.allW.Text = fmt.Sprintf("%.1f W", s.CPUWatts+s.GPUWatts)
	d.allW.Refresh()
	d.cpuE.SetText("CPU  " + kwh(s.CPUWh) + "  -  " + kindWord(s.CPUKind))
	d.gpuE.SetText("GPU  " + kwh(s.GPUWh) + "  -  " + kindWord(s.GPUKind))
	d.elapsed.SetText("Tracked time " + dur(s.ActiveSeconds))
	switch {
	case !up:
		d.status.SetText("Daemon not running")
	case s.State == tracker.Running:
		d.status.SetText("● Tracking")
	case s.State == tracker.Paused:
		d.status.SetText("⏸ Paused")
	default:
		d.status.SetText("Idle")
	}
	d.pause.SetText("Pause")
	d.pause.SetIcon(theme.MediaPauseIcon())
	if s.State == tracker.Paused {
		d.pause.SetText("Resume")
		d.pause.SetIcon(theme.MediaPlayIcon())
	}
	if cfg.TariffPence > 0 {
		d.note.SetText(fmt.Sprintf("Tariff %.2f p/kWh (energy only, standing charge excluded)", cfg.TariffPence))
	} else if ref, ok := pricing.UKReference(d.be.Now()); ok {
		d.note.SetText(fmt.Sprintf("UK prices set automatically: Ofgem price cap %.2f p/kWh (typical default tariff). Enter your own in Settings.", ref.PencePerKWh))
	} else {
		d.note.SetText("No tariff set: costs show 0. Set your p/kWh in Settings.")
	}
	cw, gw, cp, err := d.be.Lifetime()
	if err == nil {
		d.life.SetText(fmt.Sprintf("All sessions (including the running one):  CPU %s   GPU %s   total %s   cost %s", kwh(cw), kwh(gw), kwh(cw+gw), gbp(cp)))
	}
	since, reset := cfg.TotalsFrom()
	t, terr := d.be.Totals(since)
	start, have := totalsSinceStart(since, reset, t.FirstEver)
	loc := d.be.Location()
	switch {
	case terr != nil:
		d.tot.Text = "-"
		d.totLines.SetText("Could not read totals: " + terr.Error())
	case !have:
		d.tot.Text = gbp(0)
		d.totLines.SetText("Nothing tracked yet. Start tracking and this card totals every session.")
	default:
		d.tot.Text = gbp(t.CostPence)
		days := int(math.Ceil(d.be.Now().Sub(start).Hours() / 24))
		if days < 1 {
			days = 1
		}
		lines := []string{
			fmt.Sprintf("Energy %s (CPU %s, GPU %s)", kwh(t.TotalWh()), kwh(t.CPUWh), kwh(t.GPUWh)),
		}
		if cfg.StandingPence > 0 {
			stand := cfg.StandingPence * float64(days)
			lines = append(lines,
				fmt.Sprintf("Standing charge %s (%d days @ %.2f p/day, never counted as CPU/GPU)", gbp(stand), days, cfg.StandingPence),
				fmt.Sprintf("Total incl. standing charge: %s", gbp(t.CostPence+stand)))
		} else {
			lines = append(lines, "Standing charge not set - add your p/day in Settings.")
		}
		if reset {
			lines = append(lines, fmt.Sprintf("Counter reset %s; tracking started %s.",
				start.In(loc).Format("2 Jan 2006"), t.FirstEver.In(loc).Format("2 Jan 2006")))
		} else {
			lines = append(lines, "Since "+start.In(loc).Format("2 Jan 2006")+" (first session).")
		}
		d.totLines.SetText(joinLines(lines))
	}
	d.tot.Refresh()
	var lines []string
	for _, sn := range s.Sensors {
		if sn.OK {
			lines = append(lines, "OK  "+sn.ID+"  ("+kindWord(sn.Kind)+")")
		} else {
			lines = append(lines, "!!  "+sn.ID+"  unavailable: "+sn.Err)
		}
	}
	lines = append(lines, d.be.Warnings()...)
	if de, ok := d.be.(interface{ DaemonError() string }); ok && !up {
		if e := de.DaemonError(); e != "" {
			lines = append([]string{"!!  background service: " + e}, lines...)
		}
	}
	if len(lines) == 0 {
		lines = []string{"No sensors configured."}
	}
	d.warn.SetText(joinLines(lines))
	if fx, ok := d.be.(Fixer); ok {
		if up {
			d.startSvc.Hide()
		} else {
			d.startSvc.Show()
		}
		if fx.CPUFixNeeded() {
			d.fixCPU.Show()
		} else {
			d.fixCPU.Hide()
		}
		d.controls.Refresh()
	}
	d.start.Disable()
	d.pause.Disable()
	d.stop.Disable()
	if up {
		switch s.State {
		case tracker.Idle:
			d.start.Enable()
		default:
			d.pause.Enable()
			d.stop.Enable()
		}
	}
}

func joinLines(l []string) string {
	out := ""
	for i, s := range l {
		if i > 0 {
			out += "\n"
		}
		out += s
	}
	return out
}

type analytics struct {
	be             Backend
	content        fyne.CanvasObject
	rng            *widget.RadioGroup
	hourly, daily  *BarChart
	costChart      *BarChart
	profile, split *BarChart
	sessCost       *BarChart
	power, cum     *LineChart
	cmp            *widget.Label
	sessions       *widget.Table
	rows           []*store.Session
}

func newAnalytics(be Backend) *analytics {
	a := &analytics{be: be,
		hourly:    NewBarChart("Energy per hour", "Wh", "CPU", "GPU"),
		daily:     NewBarChart("Energy per day", "kWh", "CPU", "GPU"),
		costChart: NewBarChart("Cost per day, last 30 days", "£", "", "Energy cost"),
		profile:   NewBarChart("Typical day: energy by hour of day", "Wh", "CPU", "GPU"),
		split:     NewBarChart("CPU vs GPU in range", "kWh", "CPU", "GPU"),
		sessCost:  NewBarChart("Cost per session", "£", "", "Cost"),
		power:     NewLineChart("Power over time (average W)", "W"),
		cum:       NewLineChart("Cumulative cost over time", "£"),
		cmp:       widget.NewLabel(""),
	}
	a.rng = widget.NewRadioGroup([]string{"24 hours", "7 days", "30 days", "All time"}, func(string) { a.refresh() })
	a.rng.Horizontal = true
	a.sessions = widget.NewTable(
		func() (int, int) { return len(a.rows) + 1, 6 },
		func() fyne.CanvasObject { return widget.NewLabel("wide placeholder text") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			hdr := []string{"Started", "Duration", "CPU", "GPU", "Total", "Cost @ tariff"}
			if id.Row == 0 {
				l.SetText(hdr[id.Col])
				l.TextStyle.Bold = true
				return
			}
			l.TextStyle.Bold = false
			s := a.rows[id.Row-1]
			loc := a.be.Location()
			switch id.Col {
			case 0:
				l.SetText(s.Started.In(loc).Format("02 Jan 15:04"))
			case 1:
				l.SetText(dur(s.ActiveSeconds))
			case 2:
				l.SetText(kwh(s.CPUWh))
			case 3:
				l.SetText(kwh(s.GPUWh))
			case 4:
				l.SetText(kwh(s.TotalWh()))
			case 5:
				l.SetText(fmt.Sprintf("%s @ %.2fp", gbp(s.CostPence), s.TariffPence))
			}
		})
	for i, w := range []float32{130, 90, 100, 100, 100, 150} {
		a.sessions.SetColumnWidth(i, w)
	}
	box := func(c fyne.CanvasObject) fyne.CanvasObject { return container.NewGridWrap(fyne.NewSize(930, 240), c) }
	sess := container.NewVBox(widget.NewLabelWithStyle("Session history", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), container.NewGridWrap(fyne.NewSize(930, 300), a.sessions))
	a.content = container.NewBorder(a.rng, nil, nil, nil, container.NewVScroll(container.NewVBox(a.cmp,
		box(a.power), box(a.hourly), box(a.profile), box(a.daily), box(a.costChart), box(a.cum), box(a.split), box(a.sessCost),
		widget.NewSeparator(), sess)))
	a.rng.SetSelected("7 days")
	return a
}

func (a *analytics) window() (from, to time.Time, daysSpan int) {
	now := a.be.Now()
	to = now.Add(time.Second)
	switch a.rng.Selected {
	case "24 hours":
		return now.Add(-24 * time.Hour), to, 1
	case "30 days":
		return now.AddDate(0, 0, -30), to, 30
	case "All time":
		return time.Unix(0, 0), to, 0
	}
	return now.AddDate(0, 0, -7), to, 7
}

func (a *analytics) refresh() {
	hourLabel := "15:04"
	from, to, daysSpan := a.window()
	smp, err := a.be.Samples(from, to)
	if err != nil {
		a.cmp.SetText("Could not read history: " + err.Error())
		return
	}
	loc := a.be.Location()
	hrs := store.Aggregate(smp, loc, false)
	{
		hours, lab := 24, "15:04"
		a.hourly.Title = "Energy per hour, last 24 hours"
		if a.rng.Selected != "24 hours" {
			hours, lab = 48, "Mon 15h"
			a.hourly.Title = "Energy per hour, last 48 hours"
		}
		hourLabel = lab
		cut := a.be.Now().Add(-time.Duration(hours) * time.Hour)
		var keep []store.Bucket
		for _, h := range hrs {
			if !h.Start.Before(cut) {
				keep = append(keep, h)
			}
		}
		hrs = keep
	}
	a.hourly.SetBars(bars(hrs, hourLabel, "Mon 02 Jan 15:00", 1, loc, "Wh"))
	days := store.Aggregate(smp, loc, true)
	a.daily.SetBars(bars(days, "02 Jan", "Mon 02 Jan", 1000, loc, "kWh"))
	// daily cost bars always cover the last 30 days, whatever the range selector says
	smp30, err30 := a.be.Samples(a.be.Now().AddDate(0, 0, -30), to)
	if err30 == nil {
		days30 := store.Aggregate(smp30, loc, true)
		var cb []Bar
		for _, d := range days30 {
			cb = append(cb, Bar{Label: d.Start.In(loc).Format("02 Jan"), A: 0, B: d.CostPence / 100,
				Detail: fmt.Sprintf("%s  %s", d.Start.In(loc).Format("Mon 02 Jan"), gbp(d.CostPence))})
		}
		a.costChart.SetBars(cb)
	}
	// cumulative cost over the selected range
	cl, cv := cumulativeCost(days, loc)
	a.cum.SetData(cl, Series{Name: "Cost", Color: colB, Values: cv})
	// hourly usage profile across the selected range
	a.profile.SetBars(hourlyProfile(smp, loc))
	// average power over time: hourly resolution up to 7 days, daily beyond
	pwrDaily := daysSpan == 30 || daysSpan == 0
	pl, bh := "15:04", 1.0
	if pwrDaily {
		pl, bh = "02 Jan", 24.0
	}
	px, pcw, pgw := powerSeries(store.Aggregate(smp, loc, pwrDaily), bh, loc, pl)
	a.power.SetData(px, Series{Name: "CPU", Color: colA, Values: pcw}, Series{Name: "GPU", Color: colB, Values: pgw})
	var cw, gw float64
	for _, h := range days {
		cw += h.CPUWh
		gw += h.GPUWh
	}
	if cw+gw > 0 {
		a.cmp.SetText(fmt.Sprintf("CPU vs GPU in range: CPU %s (%.0f%%)   GPU %s (%.0f%%)", kwh(cw), 100*cw/(cw+gw), kwh(gw), 100*gw/(cw+gw)))
		a.split.SetBars([]Bar{{Label: "range", A: cw / 1000, B: gw / 1000,
			Detail: fmt.Sprintf("CPU %s (%.0f%%)  GPU %s (%.0f%%)", kwh(cw), 100*cw/(cw+gw), kwh(gw), 100*gw/(cw+gw))}})
	} else {
		a.cmp.SetText("No energy recorded in this range yet.")
		a.split.SetBars(nil)
	}
	rows, _ := a.be.Sessions(200)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Started.After(rows[j].Started) })
	a.rows = rows
	a.sessCost.SetBars(sessionCostBars(rows, loc, 40))
	a.sessions.Refresh()
}

func bars(b []store.Bucket, lab, tip string, div float64, loc *time.Location, unit string) []Bar {
	out := make([]Bar, 0, len(b))
	for _, x := range b {
		t := x.Start.In(loc)
		fmtv := func(v float64) string { return fmt.Sprintf("%.3f", v/div) }
		out = append(out, Bar{Label: t.Format(lab), A: x.CPUWh / div, B: x.GPUWh / div,
			Detail: fmt.Sprintf("%s  CPU %s  GPU %s  total %s %s", t.Format(tip), fmtv(x.CPUWh), fmtv(x.GPUWh), fmtv(x.TotalWh()), unit)})
	}
	return out
}

// SelectTab switches tab by index (0 dashboard, 1 analytics, 2 prices, 3 settings).
func (u *Window) SelectTab(i int) { u.tabs.SelectIndex(i) }
