package ui

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/hw"
	"energy.izdrail.com/internal/pricing"
	"energy.izdrail.com/internal/store"
	"energy.izdrail.com/internal/tracker"
)

// sim drives the REAL tracker and store with SIMULATED sensors. Screenshots from it are PREVIEW,
// not hardware measurements.
type simSensor struct {
	id   string
	dom  hw.Domain
	f    func(t time.Time) float64 // watts
	now  *time.Time
	cum  float64
	last time.Time
	ctr  bool
}

func (s *simSensor) ID() string        { return s.id }
func (s *simSensor) Domain() hw.Domain { return s.dom }
func (s *simSensor) Read(now time.Time) (hw.Reading, error) {
	if s.ctr {
		if !s.last.IsZero() {
			s.cum += s.f(now) * now.Sub(s.last).Seconds() * 1e6
		}
		s.last = now
		c := uint64(s.cum)
		return hw.Reading{At: now, CounterUJ: &c, MaxUJ: 1 << 50}, nil
	}
	w := s.f(now)
	return hw.Reading{At: now, PowerW: &w}, nil
}

type preview struct {
	st  *store.Store
	tr  *tracker.Tracker
	cfg config.Config
	now time.Time
	loc *time.Location
}

func cpuW(t time.Time) float64 {
	h := float64(t.Hour()) + float64(t.Minute())/60
	return 14 + 22*math.Max(0, math.Sin((h-8)/10*math.Pi)) + 4*math.Sin(float64(t.Unix()%600)/95)
}
func gpuW(t time.Time) float64 {
	h := float64(t.Hour()) + float64(t.Minute())/60
	base := 6.5
	if h > 13 && h < 17 {
		base = 95 + 40*math.Sin(float64(t.Unix()%900)/140)
	} else if h > 9 && h < 12 {
		base = 25
	}
	return base
}

func newPreview(t *testing.T) *preview {
	loc, _ := time.LoadLocation("Europe/London")
	st, err := store.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	p := &preview{st: st, loc: loc, cfg: config.Default()}
	p.cfg.TariffPence, p.cfg.StandingPence, p.cfg.TariffEffective = 26.32, 54.83, "2026-10-01"
	var nowp time.Time
	cpu := &simSensor{id: "rapl:intel-rapl:0:package-0", dom: hw.CPU, f: cpuW, ctr: true}
	gpu := &simSensor{id: "nvidia:0", dom: hw.GPU, f: gpuW}
	p.tr = tracker.New(tracker.Config{Sensors: []hw.Sensor{cpu, gpu}, Store: st, TariffFn: func() float64 { return p.cfg.TariffPence }, MaxGap: 3 * time.Minute, FlushEvery: 30})
	_ = nowp
	// 7 days of weekday sessions, 09:00-12:30 and 13:00-18:00 local, one minute resolution
	end := time.Date(2026, 11, 29, 10, 15, 0, 0, loc)
	for d := 7; d >= 1; d-- {
		day := end.AddDate(0, 0, -d)
		for _, blk := range [][2]int{{9, 12}, {13, 18}} {
			s := time.Date(day.Year(), day.Month(), day.Day(), blk[0], 0, 0, 0, loc)
			e := time.Date(day.Year(), day.Month(), day.Day(), blk[1], 0, 0, 0, loc)
			p.tr.Start(s)
			for ts := s; !ts.After(e); ts = ts.Add(time.Minute) {
				p.tr.Tick(ts)
			}
			p.tr.Stop(e)
		}
	}
	// live session this morning
	s := time.Date(2026, 11, 29, 9, 0, 0, 0, loc)
	p.tr.Start(s)
	for ts := s; !ts.After(end); ts = ts.Add(time.Minute) {
		p.tr.Tick(ts)
	}
	p.now = end
	return p
}

func (p *preview) Snapshot() (tracker.Snapshot, bool) { return p.tr.Snapshot(), true }
func (p *preview) Control(cmd string) error {
	switch cmd {
	case "pause":
		return p.tr.Pause(p.now)
	case "resume":
		return p.tr.Resume(p.now)
	case "stop":
		return p.tr.Stop(p.now)
	}
	return p.tr.Start(p.now)
}
func (p *preview) Samples(a, b time.Time) ([]store.Sample, error) {
	p.tr.Flush()
	return p.st.Samples(a, b)
}
func (p *preview) Sessions(n int) ([]*store.Session, error)     { p.tr.Flush(); return p.st.Sessions(n) }
func (p *preview) Lifetime() (float64, float64, float64, error) { p.tr.Flush(); return p.st.Lifetime() }
func (p *preview) Totals(since time.Time) (store.Totals, error) {
	p.tr.Flush()
	return p.st.Totals(since)
}
func (p *preview) Config() config.Config            { return p.cfg }
func (p *preview) SaveConfig(c config.Config) error { p.cfg = c; return nil }
func (p *preview) EUPrices() ([]pricing.Price, error) {
	return (&pricing.Eurostat{URL: "http://127.0.0.1:1/unreachable?x=1"}).Prices() // bundled snapshot path
}
func (p *preview) Rates() *pricing.Rates { r, _ := pricing.SnapshotRates(); return r }
func (p *preview) Warnings() []string {
	return []string{"PREVIEW: simulated sensors, not hardware readings"}
}
func (p *preview) Now() time.Time           { return p.now }
func (p *preview) Location() *time.Location { return p.loc }

func shot(t *testing.T, w fyne.Window, name string) {
	t.Helper()
	img := w.Canvas().Capture()
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	os.MkdirAll(dir, 0o755)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func TestPreviewScreens(t *testing.T) {
	p := newPreview(t)
	a := test.NewApp()
	defer a.Quit()
	w := New(a, p)
	w.Window().Resize(fyne.NewSize(980, 1000))
	for i, name := range []string{"dashboard", "analytics", "prices", "settings"} {
		w.SelectTab(i)
		w.Refresh()
		shot(t, w.Window(), name)
	}
	// full-length analytics capture so every chart gets visual review
	w.SelectTab(1)
	w.Window().Resize(fyne.NewSize(980, 2600))
	w.Refresh()
	shot(t, w.Window(), "analytics_full")
	w.Window().Resize(fyne.NewSize(980, 1000))
	s, _ := p.Snapshot()
	if s.CPUWh <= 0 || s.GPUWh <= 0 || s.CostPence <= 0 || s.State != tracker.Running {
		t.Fatalf("preview pipeline produced no data: %+v", s)
	}
	// the totals card totals all sessions and shows the standing charge as its own line
	w.SelectTab(0)
	w.Refresh()
	if tot := w.dash.tot.Text; tot == "" || tot == "0.00p" || tot == "-" {
		t.Fatalf("totals card must show the simulated lifetime cost, got %q", tot)
	}
	if !strings.Contains(w.dash.totLines.Text, "Standing charge") || !strings.Contains(w.dash.totLines.Text, "Since") {
		t.Fatalf("totals card lines missing standing charge / since date: %q", w.dash.totLines.Text)
	}
	// the new analytics charts render data from the same samples
	w.SelectTab(1)
	w.Refresh()
	if len(w.ana.power.Lines) != 2 || len(w.ana.power.XLabels) == 0 {
		t.Fatal("power chart must carry CPU and GPU series")
	}
	if len(w.ana.cum.Lines) != 1 || len(w.ana.cum.XLabels) == 0 {
		t.Fatal("cumulative cost chart must carry one series")
	}
	if len(w.ana.profile.Bars()) != 24 {
		t.Fatal("hourly profile must have 24 bars")
	}
	if len(w.ana.sessCost.Bars()) == 0 {
		t.Fatal("cost-per-session chart must have bars")
	}
	if len(w.ana.split.Bars()) != 1 {
		t.Fatal("cpu/gpu split must be one stacked bar")
	}
	// pause via the dashboard button path
	if err := p.Control("pause"); err != nil {
		t.Fatal(err)
	}
	w.Refresh()
	if s, _ = p.Snapshot(); s.State != tracker.Paused {
		t.Fatal("not paused")
	}
}

func TestChartHoverTooltip(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	c := NewBarChart("Energy per hour", "Wh", "CPU", "GPU")
	c.SetBars([]Bar{{Label: "10:00", Detail: "Sun 10:00  CPU 20.0  GPU 30.0", A: 20, B: 30}, {Label: "11:00", Detail: "x", A: 5, B: 5}})
	w := test.NewWindow(c)
	w.Resize(fyne.NewSize(500, 260))
	if c.indexAt(60) != 0 || c.indexAt(c.Size().Width-padR-5) != 1 || c.indexAt(2) != -1 {
		t.Fatal("hit testing", c.indexAt(60), c.indexAt(c.Size().Width-padR-5), c.indexAt(2))
	}
	c.MouseMoved(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(100, 120)}})
	if c.hover != 0 {
		t.Fatal("hover index", c.hover)
	}
	shot(t, w, "chart_hover")
	c.MouseOut()
	if c.hover != -1 {
		t.Fatal("hover must clear")
	}
	empty := NewBarChart("e", "Wh", "", "")
	empty.SetBars(nil)
	if empty.indexAt(100) != -1 {
		t.Fatal("empty chart hit")
	}
}
