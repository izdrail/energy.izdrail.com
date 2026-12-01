package app

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/ipc"
)

// TestMain lets the test binary act as `energy-tracker daemon`, so EnsureDaemon's fallback
// (spawn os.Executable() daemon) is exercised end to end.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "daemon" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := Run(ctx, config.Default(), nil); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestEnsureDaemonStartsAndIsIdempotent(t *testing.T) {
	dir, _ := os.MkdirTemp("", "et") // short path: unix socket limit
	defer os.RemoveAll(dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "d"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "c"))
	t.Setenv("PATH", dir) // no systemctl: forces the direct-spawn fallback
	sock := ipc.SocketPath()
	t.Cleanup(func() { exe, _ := os.Executable(); exec.Command("pkill", "-f", exe+" daemon").Run() })
	if daemonUp(sock) {
		t.Fatal("daemon should not be up yet")
	}
	if err := EnsureDaemon(sock, 8*time.Second); err != nil {
		t.Fatal(err)
	}
	if !daemonUp(sock) {
		t.Fatal("daemon not answering after EnsureDaemon")
	}
	if err := EnsureDaemon(sock, time.Second); err != nil {
		t.Fatal(err)
	}
	r, err := ipc.Call(sock, "snapshot")
	if err != nil || !r.OK || r.Snapshot == nil {
		t.Fatalf("snapshot via daemon failed: %v %+v", err, r)
	}
	ipc.Call(sock, "stop")
}

func TestRAPLRule(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"intel-rapl:0", "intel-rapl:0:0", "intel-rapl:1", "amd-rapl:0", "intel-rapl-mmio:0"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "energy_uj"), []byte("1"), 0o444)
	}
	os.MkdirAll(filepath.Join(root, "intel-rapl:9"), 0o755) // no energy_uj: skipped
	rule, n := RAPLRule(root, 1000)
	if n != 3 {
		t.Fatalf("want 3 zones got %d:\n%s", n, rule)
	}
	if strings.Contains(rule, "intel-rapl:0:0") || strings.Contains(rule, "mmio") || strings.Contains(rule, "rapl:9") {
		t.Fatalf("subzone/mmio/missing counter included:\n%s", rule)
	}
	if !strings.Contains(rule, "z "+filepath.Join(root, "intel-rapl:0", "energy_uj")+" 0400 1000 root - -") {
		t.Fatalf("bad rule:\n%s", rule)
	}
}

func TestRAPLSetupRefusesNonRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	if err := RAPLSetup(1000); err == nil {
		t.Fatal("expected refusal when not root")
	}
}

func TestEnsureDaemonFailureCarriesRealReason(t *testing.T) {
	dir, _ := os.MkdirTemp("", "et")
	defer os.RemoveAll(dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "d"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "c"))
	t.Setenv("PATH", dir)
	// A data dir that is a file makes the spawned daemon fail at startup with a clear error.
	if err := os.WriteFile(filepath.Join(dir, "d"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := EnsureDaemon(ipc.SocketPath(), 1500*time.Millisecond)
	if err == nil {
		t.Fatal("expected failure")
	}
	if !strings.Contains(err.Error(), "did not start") || !strings.Contains(err.Error(), "socket:") {
		t.Fatalf("error lacks diagnostics: %v", err)
	}
}

func TestDiagnoseMentionsSocket(t *testing.T) {
	d := Diagnose("/nonexistent/energy.sock")
	if !strings.Contains(d, "/nonexistent/energy.sock") || !strings.Contains(d, "answering: false") {
		t.Fatalf("diagnose output: %s", d)
	}
}
