package ui

import (
	"sync/atomic"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"energy.izdrail.com/internal/tracker"
)

// broken simulates the user's report: daemon down and CPU counters unreadable, until fixed.
type broken struct {
	*preview
	up, cpuOK atomic.Bool
}

func (b *broken) Snapshot() (tracker.Snapshot, bool) {
	if !b.up.Load() {
		return tracker.Snapshot{State: tracker.Idle}, false
	}
	return b.preview.Snapshot()
}
func (b *broken) StartDaemon() error  { b.up.Store(true); return nil }
func (b *broken) FixCPUAccess() error { b.cpuOK.Store(true); return nil }
func (b *broken) CPUFixNeeded() bool  { return !b.cpuOK.Load() }
func (b *broken) Control(c string) error {
	if !b.up.Load() {
		b.up.Store(true) // production Control auto-starts the daemon
	}
	return b.preview.Control(c)
}

func TestDashboardOneClickFixes(t *testing.T) {
	b := &broken{preview: newPreview(t)}
	a := test.NewApp()
	defer a.Quit()
	w := New(a, b)
	w.Window().Resize(fyne.NewSize(980, 600))
	w.Refresh()
	if !w.dash.startSvc.Visible() || !w.dash.fixCPU.Visible() {
		t.Fatal("fix buttons must show when daemon is down and CPU unreadable")
	}
	if !w.dash.start.Disabled() {
		t.Fatal("start must be disabled while daemon is down")
	}
	shot(t, w.Window(), "fix_before")
	test.Tap(w.dash.startSvc)
	w.dash.fixWG.Wait()
	test.Tap(w.dash.fixCPU)
	w.dash.fixWG.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !(b.up.Load() && b.cpuOK.Load()) {
		time.Sleep(20 * time.Millisecond)
	}
	w.Refresh()
	if w.dash.startSvc.Visible() || w.dash.fixCPU.Visible() {
		t.Fatal("fix buttons must hide once fixed")
	}
	shot(t, w.Window(), "fix_after")
}
