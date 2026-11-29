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

// EnsureDaemon starts the background daemon when it is not answering, so the GUI works out of the
// box. It tries the systemd user service first (so the service manager owns it), then falls back to
// a detached `energy-tracker daemon` child. It waits up to wait for the socket to answer.
func EnsureDaemon(sock string, wait time.Duration) error {
	if daemonUp(sock) {
		return nil
	}
	started := false
	if _, err := exec.LookPath("systemctl"); err == nil {
		if exec.Command("systemctl", "--user", "start", "energy-tracker.service").Run() == nil {
			started = true
		}
	}
	if !started || !waitUp(sock, wait) {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cmd := exec.Command(exe, "daemon")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
		detach(cmd)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start daemon: %w", err)
		}
		go cmd.Wait()
	}
	if !waitUp(sock, wait) {
		return errors.New("background service did not start; check: journalctl --user -u energy-tracker")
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
// The counters become owned by that user (mode 0400), which takes effect immediately and needs no
// re-login. Only top-level intel-rapl:N / amd-rapl:N energy counters are touched.
func RAPLRule(powercap string, uid int) (string, int) {
	var b strings.Builder
	b.WriteString("# Written by `energy-tracker rapl-setup`. Lets one user read CPU package energy counters.\n")
	b.WriteString("# Linux restricts these to root (PLATYPUS power side-channel). Delete this file and reboot to undo.\n")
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
