package hw

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Runner lets tests replace the nvidia-smi call.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// NVIDIA reads one GPU's board power through nvidia-smi (no cgo). Power is instantaneous, so
// energy is Integrated, not Measured. One sensor per GPU index.
type NVIDIA struct {
	Index int
	Run   Runner
}

func (n *NVIDIA) ID() string     { return "nvidia:" + strconv.Itoa(n.Index) }
func (n *NVIDIA) Domain() Domain { return GPU }

func (n *NVIDIA) Read(now time.Time) (Reading, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := n.Run(ctx, "nvidia-smi", "-i", strconv.Itoa(n.Index),
		"--query-gpu=power.draw", "--format=csv,noheader,nounits")
	if err != nil {
		return Reading{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	s := strings.TrimSpace(string(out))
	w, err := strconv.ParseFloat(s, 64)
	if err != nil { // "[N/A]" or "[Not Supported]"
		return Reading{}, fmt.Errorf("%w: power.draw=%q", ErrUnavailable, s)
	}
	return Reading{At: now, PowerW: &w}, nil
}

// DiscoverNVIDIA lists GPU indexes via nvidia-smi -L.
func DiscoverNVIDIA(run Runner) []Sensor {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := run(ctx, "nvidia-smi", "-L")
	if err != nil {
		return nil
	}
	var s []Sensor
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "GPU ") {
			if i, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(l, "GPU "), ":", 2)[0]); err == nil {
				s = append(s, &NVIDIA{Index: i, Run: run})
			}
		}
	}
	return s
}
