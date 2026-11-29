package hw

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRAPLDiscoveryNoDoubleCounting(t *testing.T) {
	root := t.TempDir()
	for _, z := range []struct{ dir, name string }{
		{"intel-rapl:0", "package-0"}, {"intel-rapl:0:0", "core"}, {"intel-rapl:0:1", "uncore"},
		{"intel-rapl:1", "psys"}, {"intel-rapl-mmio:0", "package-0"},
	} {
		write(t, filepath.Join(root, z.dir, "name"), z.name+"\n")
		write(t, filepath.Join(root, z.dir, "energy_uj"), "1000\n")
		write(t, filepath.Join(root, z.dir, "max_energy_range_uj"), "262143328850\n")
	}
	s, bad := DiscoverRAPL(root)
	if len(s) != 1 || len(bad) != 0 {
		t.Fatalf("want exactly the one package zone, got %d (%v)", len(s), bad)
	}
	r, err := s[0].Read(time.Now())
	if err != nil || *r.CounterUJ != 1000 || r.MaxUJ != 262143328850 || r.Kind().String() != "measured" {
		t.Fatal(r, err)
	}
}

func TestRAPLUnreadableReported(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "intel-rapl:0", "name"), "package-0\n")
	// no energy_uj => unreadable
	s, bad := DiscoverRAPL(root)
	if len(s) != 0 || len(bad) != 1 {
		t.Fatal(len(s), bad)
	}
}

func TestNVIDIA(t *testing.T) {
	ok := func(ctx context.Context, n string, a ...string) ([]byte, error) { return []byte("6.55\n"), nil }
	g := &NVIDIA{Index: 0, Run: ok}
	r, err := g.Read(time.Now())
	if err != nil || *r.PowerW != 6.55 || r.Kind().String() != "integrated" {
		t.Fatal(r, err)
	}
	na := func(ctx context.Context, n string, a ...string) ([]byte, error) { return []byte("[N/A]\n"), nil }
	if _, err := (&NVIDIA{Run: na}).Read(time.Now()); !errors.Is(err, ErrUnavailable) {
		t.Fatal("N/A must be unavailable, not zero watts")
	}
	missing := func(ctx context.Context, n string, a ...string) ([]byte, error) { return nil, errors.New("not found") }
	if len(DiscoverNVIDIA(missing)) != 0 {
		t.Fatal("no gpus expected")
	}
	list := func(ctx context.Context, n string, a ...string) ([]byte, error) {
		return []byte("GPU 0: NVIDIA RTX (UUID: x)\nGPU 1: NVIDIA RTX (UUID: y)\n"), nil
	}
	if len(DiscoverNVIDIA(list)) != 2 {
		t.Fatal("two gpus")
	}
}
