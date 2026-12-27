// Package app wires sensors, store, tracker and the sampling loop together for the daemon.
package app

import (
	"context"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/hw"
	"energy.izdrail.com/internal/ipc"
	"energy.izdrail.com/internal/pricing"
	"energy.izdrail.com/internal/store"
	"energy.izdrail.com/internal/tracker"
)

func DataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "energy-tracker")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "energy-tracker")
}

func DBPath() string { return filepath.Join(DataDir(), "energy.db") }

// DiscoverSensors finds real hardware sensors. warnings explain anything not usable.
func DiscoverSensors(powercap string) (s []hw.Sensor, warnings []string) {
	rapl, bad := hw.DiscoverRAPL(powercap)
	s = append(s, rapl...)
	for _, b := range bad {
		warnings = append(warnings, "CPU RAPL unreadable ("+b+"). Use Fix CPU access, or run: sudo energy-tracker rapl-setup $(id -u).")
	}
	if len(rapl) == 0 && len(bad) == 0 {
		warnings = append(warnings, "No RAPL powercap zones found: CPU energy is unavailable on this machine.")
	}
	gpus := hw.DiscoverNVIDIA(hw.ExecRunner)
	s = append(s, gpus...)
	if len(gpus) == 0 {
		warnings = append(warnings, "No NVIDIA GPU via nvidia-smi: GPU energy is unavailable (AMD/Intel GPU not yet supported).")
	}
	return
}

// Run starts the daemon: recover, open socket, sample until ctx ends.
func Run(ctx context.Context, cfg config.Config, sensors []hw.Sensor) error {
	if err := os.MkdirAll(DataDir(), 0o755); err != nil {
		return err
	}
	st, err := store.Open(DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	if n, err := st.RecoverOpen(); err == nil && n > 0 {
		log.Printf("recovered %d unfinished session(s)", n)
	}
	if cfg.RetentionDays > 0 {
		if n, err := st.Prune(time.Now().AddDate(0, 0, -cfg.RetentionDays)); err == nil && n > 0 {
			log.Printf("retention: removed %d old session(s)", n)
		}
	}
	tr := tracker.New(tracker.Config{
		Sensors: sensors, Store: st,
		TariffFn: func() float64 { return EffectiveTariff(cfg, time.Now()) },
		MaxGap:   time.Duration(cfg.SampleSeconds*5) * time.Second,
	})
	sock := ipc.SocketPath()
	os.Remove(sock)
	l, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	defer os.Remove(sock)
	defer l.Close()
	go ipc.Serve(l, tr, time.Now)
	if cfg.AutoTrack {
		_ = tr.Start(time.Now())
	}
	t := time.NewTicker(time.Duration(cfg.SampleSeconds) * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = tr.Stop(time.Now()) // flushes
			return nil
		case now := <-t.C:
			if err := tr.Tick(now); err != nil {
				log.Printf("flush error (will retry): %v", err)
			}
		}
	}
}

// EffectiveTariff is the user's own tariff, or the Ofgem price-cap reference for today when none
// is set (UK default). It returns 0, never a guess, when neither is available.
func EffectiveTariff(cfg config.Config, now time.Time) float64 {
	if cfg.TariffPence > 0 {
		return cfg.TariffPence
	}
	if ref, ok := pricing.UKReference(now); ok {
		return ref.PencePerKWh
	}
	return 0
}
