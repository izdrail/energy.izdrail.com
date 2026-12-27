package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"energy.izdrail.com/internal/ipc"
)

// daemonUp reports whether the daemon answers on its socket.
func daemonUp(sock string) bool {
	_, err := ipc.Call(sock, "snapshot")
	return err == nil
}

// daemonLogPath is where a daemon started by the GUI (the fallback path) writes its output, so a
// startup failure is not lost.
func daemonLogPath() string { return filepath.Join(DataDir(), "daemon.log") }

// run executes a command with a short timeout and returns its trimmed combined output.
func run(timeout time.Duration, name string, args ...string) string {
	if _, err := exec.LookPath(name); err != nil {
		return ""
	}
	cmd := exec.Command(name, args...)
	var buf strings.Builder
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		return err.Error()
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
	}
	return strings.TrimSpace(buf.String())
}

func tailLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// Diagnose collects what a person needs to see why the background service is not answering:
// the socket path, the systemd unit state and its journal, the daemon's own log and SELinux.
func Diagnose(sock string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "socket: %s (answering: %v)\n", sock, daemonUp(sock))
	if _, err := os.Stat(sock); err != nil {
		fmt.Fprintf(&b, "socket file: %v\n", err)
	}
	if st := run(3*time.Second, "systemctl", "--user", "show", "energy-tracker.service", "-p", "LoadState", "-p", "ActiveState", "-p", "SubState", "-p", "Result", "-p", "ExecMainStatus"); st != "" {
		fmt.Fprintf(&b, "systemd user unit:\n%s\n", st)
	} else {
		b.WriteString("systemd user unit: systemctl not available or no user session\n")
	}
	if j := run(4*time.Second, "journalctl", "--user", "-u", "energy-tracker.service", "-n", "12", "--no-pager", "-o", "cat"); j != "" {
		fmt.Fprintf(&b, "journal (last lines):\n%s\n", j)
	}
	if data, err := os.ReadFile(daemonLogPath()); err == nil && len(data) > 0 {
		fmt.Fprintf(&b, "daemon log %s (last lines):\n%s\n", daemonLogPath(), tailLines(string(data), 12))
	}
	if g := run(2*time.Second, "getenforce"); g != "" {
		fmt.Fprintf(&b, "SELinux: %s\n", g)
		if strings.EqualFold(g, "Enforcing") {
			b.WriteString("If the service keeps failing, check: sudo ausearch -m avc -ts recent | grep energy\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// EnsureDaemon starts the background daemon when it is not answering, so the GUI works out of the
// box. It tries the systemd user service first (so the service manager owns it), then falls back to
// a detached `energy-tracker daemon` child whose output goes to daemon.log. It waits up to wait for
// the socket to answer. On failure the error carries the real reason, not a generic message.
func EnsureDaemon(sock string, wait time.Duration) error {
	if daemonUp(sock) {
		return nil
	}
	started := false
	var sysErr string
	if _, err := exec.LookPath("systemctl"); err == nil {
		if out, err := exec.Command("systemctl", "--user", "start", "energy-tracker.service").CombinedOutput(); err == nil {
			started = true
		} else {
			sysErr = strings.TrimSpace(string(out))
			if sysErr == "" {
				sysErr = err.Error()
			}
		}
	}
	if !started || !waitUp(sock, wait) {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cmd := exec.Command(exe, "daemon")
		cmd.Stdin = nil
		if err := os.MkdirAll(DataDir(), 0o755); err == nil {
			if f, err := os.OpenFile(daemonLogPath(), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
				cmd.Stdout, cmd.Stderr = f, f
				defer f.Close()
			}
		}
		detach(cmd)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start daemon: %w\n%s", err, Diagnose(sock))
		}
		go cmd.Wait()
	}
	if !waitUp(sock, wait) {
		msg := "background service did not start"
		if sysErr != "" {
			msg += "; systemctl --user start: " + sysErr
		}
		return errors.New(msg + "\n" + Diagnose(sock))
	}
	return nil
}

func waitUp(sock string, wait time.Duration) bool {
	end := time.Now().Add(wait)
	for {
		if daemonUp(sock) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// RAPLRule builds the tmpfiles.d rule that makes the package-level RAPL counters readable by uid.
// This is the only permission mechanism the project has: an explicit per-user opt-in, never
// something the package applies at install time. The counters become owned by that user
// (mode 0400), which takes effect immediately and needs no re-login or group membership.
// Only top-level intel-rapl:N / amd-rapl:N energy counters are touched.
func RAPLRule(powercap string, uid int) (string, int) {
	var b strings.Builder
	b.WriteString("# Written by `energy-tracker rapl-setup` at the user's request. Lets one user read CPU package energy counters.\n")
	b.WriteString("# Linux restricts these to root (PLATYPUS power side-channel); this relaxes that for this uid only.\n")
	b.WriteString("# Delete this file and reboot to undo.\n")
	n := 0
	for _, pat := range []string{"intel-rapl:*", "amd-rapl:*"} {
		m, _ := filepath.Glob(filepath.Join(powercap, pat))
		for _, d := range m {
			if strings.Count(filepath.Base(d), ":") != 1 {
				continue
			}
			p := filepath.Join(d, "energy_uj")
			if _, err := os.Stat(p); err != nil {
				continue
			}
			fmt.Fprintf(&b, "z %s 0400 %d root - -\n", p, uid)
			n++
		}
	}
	return b.String(), n
}

const raplRulePath = "/etc/tmpfiles.d/energy-tracker-rapl.conf"

// RAPLSetup runs as root (via pkexec): writes the rule and applies it now.
func RAPLSetup(uid int) error {
	if os.Geteuid() != 0 {
		return errors.New("rapl-setup must run as root (the app starts it with pkexec)")
	}
	if uid <= 0 {
		return errors.New("refusing to grant access to root or an invalid uid")
	}
	rule, n := RAPLRule("/sys/class/powercap", uid)
	if n == 0 {
		return errors.New("no RAPL energy counters found on this machine")
	}
	if err := os.WriteFile(raplRulePath, []byte(rule), 0o644); err != nil {
		return err
	}
	out, err := exec.Command("systemd-tmpfiles", "--create", raplRulePath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-tmpfiles: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// FixCPUAccess asks polkit (pkexec) for permission to run RAPLSetup for the current user, then
// restarts the daemon so it rediscovers the sensors.
func FixCPUAccess(sock string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return errors.New("pkexec not found; run: sudo " + exe + " rapl-setup " + strconv.Itoa(os.Getuid()))
	}
	out, err := exec.Command("pkexec", exe, "rapl-setup", strconv.Itoa(os.Getuid())).CombinedOutput()
	if err != nil {
		return fmt.Errorf("permission not granted: %s", strings.TrimSpace(string(out)))
	}
	if _, e := exec.LookPath("systemctl"); e == nil {
		_ = exec.Command("systemctl", "--user", "restart", "energy-tracker.service").Run()
	}
	return EnsureDaemon(sock, 8*time.Second)
}
