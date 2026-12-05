package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/hw"
	"energy.izdrail.com/internal/ipc"
	"energy.izdrail.com/internal/pricing"
	"energy.izdrail.com/internal/store"
	"energy.izdrail.com/internal/tracker"
)

// ClientBackend is what the GUI uses in production: live state and controls through the daemon's
// socket, history straight from the SQLite file (WAL allows reading while the daemon writes).
type ClientBackend struct {
	Store    *store.Store
	CfgPath  string
	Sock     string
	Warns    []string
	Provider pricing.Provider

	mu      sync.Mutex
	cfg     config.Config
	cache   []pricing.Price
	cacheAt time.Time
	derr    string
}

func NewClientBackend() (*ClientBackend, error) {
	if err := os.MkdirAll(DataDir(), 0o755); err != nil {
		return nil, err
	}
	st, err := store.Open(DBPath())
	if err != nil {
		return nil, err
	}
	p := filepath.Join(config.Dir(), "config.json")
	cfg, err := config.Load(p)
	if err != nil {
		st.Close()
		return nil, err
	}
	_, w := DiscoverSensors("/sys/class/powercap")
	return &ClientBackend{Store: st, CfgPath: p, Sock: ipc.SocketPath(), cfg: cfg, Warns: w, Provider: &pricing.Eurostat{}}, nil
}

func (b *ClientBackend) Snapshot() (tracker.Snapshot, bool) {
	r, err := ipc.Call(b.Sock, "snapshot")
	if err != nil || r.Snapshot == nil {
		b.mu.Lock()
		if b.derr == "" {
			if err != nil {
				b.derr = "snapshot: " + err.Error()
			} else {
				b.derr = "snapshot: daemon answered without data"
			}
		}
		b.mu.Unlock()
		return tracker.Snapshot{State: tracker.Idle}, false
	}
	b.mu.Lock()
	if strings.HasPrefix(b.derr, "snapshot: ") {
		b.derr = ""
	}
	b.mu.Unlock()
	return *r.Snapshot, true
}

func (b *ClientBackend) Control(cmd string) error {
	r, err := ipc.Call(b.Sock, cmd)
	if err != nil {
		if e := b.ensure(5 * time.Second); e != nil {
			return e
		}
		r, err = ipc.Call(b.Sock, cmd)
		if err != nil {
			return errors.New("background service is not running (systemctl --user start energy-tracker)")
		}
	}
	if !r.OK {
		return errors.New(r.Err)
	}
	return nil
}

func (b *ClientBackend) Samples(from, to time.Time) ([]store.Sample, error) {
	return b.Store.Samples(from, to)
}
func (b *ClientBackend) Sessions(n int) ([]*store.Session, error)     { return b.Store.Sessions(n) }
func (b *ClientBackend) Lifetime() (float64, float64, float64, error) { return b.Store.Lifetime() }
func (b *ClientBackend) Totals(since time.Time) (store.Totals, error) { return b.Store.Totals(since) }
func (b *ClientBackend) Config() config.Config                        { b.mu.Lock(); defer b.mu.Unlock(); return b.cfg }
func (b *ClientBackend) SaveConfig(c config.Config) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cfg = c
	return config.Save(b.CfgPath, c)
}
func (b *ClientBackend) EUPrices() ([]pricing.Price, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Since(b.cacheAt) < 6*time.Hour && b.cache != nil {
		return b.cache, nil
	}
	p, err := b.Provider.Prices()
	if err == nil {
		b.cache, b.cacheAt = p, time.Now()
	}
	return p, err
}
func (b *ClientBackend) Rates() *pricing.Rates {
	r, _ := pricing.SnapshotRates()
	return r
}
func (b *ClientBackend) Warnings() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.Warns...)
}

// StartDaemon starts the background service if it is down (GUI "Start background service").
func (b *ClientBackend) StartDaemon() error { return b.ensure(6 * time.Second) }

// ensure runs EnsureDaemon and remembers the real error so the window can show it.
func (b *ClientBackend) ensure(wait time.Duration) error {
	err := EnsureDaemon(b.Sock, wait)
	b.mu.Lock()
	if err != nil {
		b.derr = err.Error()
	} else {
		b.derr = ""
	}
	b.mu.Unlock()
	return err
}

// DaemonError is the last reason the background service could not be started ("" when fine).
func (b *ClientBackend) DaemonError() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.derr
}

// FixCPUAccess grants this user read access to the RAPL counters (polkit prompt) and restarts the daemon.
func (b *ClientBackend) FixCPUAccess() error {
	if err := FixCPUAccess(b.Sock); err != nil {
		return err
	}
	_, warns := DiscoverSensors("/sys/class/powercap")
	b.mu.Lock()
	b.Warns = warns
	b.mu.Unlock()
	return nil
}

// CPUFixNeeded is true when RAPL zones exist but this user cannot read them.
func (b *ClientBackend) CPUFixNeeded() bool {
	for _, w := range b.Warnings() {
		if strings.HasPrefix(w, "CPU RAPL unreadable") {
			return true
		}
	}
	return false
}
func (b *ClientBackend) Now() time.Time           { return time.Now() }
func (b *ClientBackend) Location() *time.Location { return time.Local }

var _ = hw.CPU
