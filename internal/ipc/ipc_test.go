package ipc

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"energy.izdrail.com/internal/store"
	"energy.izdrail.com/internal/tracker"
)

func TestRoundTrip(t *testing.T) {
	st, _ := store.Open(filepath.Join(t.TempDir(), "i.db"))
	defer st.Close()
	tr := tracker.New(tracker.Config{Store: st, TariffFn: func() float64 { return 25 }})
	p := filepath.Join(t.TempDir(), "s.sock")
	l, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go Serve(l, tr, time.Now)
	r, err := Call(p, "start")
	if err != nil || !r.OK || r.Snapshot.State != tracker.Running {
		t.Fatal(r, err)
	}
	if r, _ = Call(p, "start"); r.OK || r.Err == "" {
		t.Fatal("double start must fail")
	}
	if r, _ = Call(p, "pause"); !r.OK || r.Snapshot.State != tracker.Paused {
		t.Fatal(r)
	}
	if r, _ = Call(p, "bogus"); r.OK {
		t.Fatal("unknown")
	}
	if _, err := Call(filepath.Join(t.TempDir(), "none.sock"), "snapshot"); err == nil {
		t.Fatal("expected dial error")
	}
}
