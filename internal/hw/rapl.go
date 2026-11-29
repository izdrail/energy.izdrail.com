package hw

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// RAPL reads one package-level powercap zone (Intel intel-rapl or AMD amd-rapl).
type RAPL struct {
	dir  string
	name string
	max  uint64
}

func (r *RAPL) ID() string     { return "rapl:" + filepath.Base(r.dir) + ":" + r.name }
func (r *RAPL) Domain() Domain { return CPU }

func readUint(p string) (uint64, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
}

func (r *RAPL) Read(now time.Time) (Reading, error) {
	v, err := readUint(filepath.Join(r.dir, "energy_uj"))
	if err != nil {
		return Reading{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return Reading{At: now, CounterUJ: &v, MaxUJ: r.max}, nil
}

// DiscoverRAPL finds package zones under root (normally /sys/class/powercap).
// Only top-level zones named "package-N" are used. Sub-zones (core, uncore, dram) and
// "psys" overlap with or sit outside the package figure and are skipped to avoid double counting.
// Zones that cannot be read (permissions) are returned in unreadable so the UI can explain.
func DiscoverRAPL(root string) (sensors []Sensor, unreadable []string) {
	var dirs []string
	for _, pat := range []string{"intel-rapl:*", "amd-rapl:*"} {
		m, _ := filepath.Glob(filepath.Join(root, pat))
		dirs = append(dirs, m...)
	}
	for _, d := range dirs {
		base := filepath.Base(d)
		if strings.Count(base, ":") != 1 { // intel-rapl:0:0 is a subzone
			continue
		}
		nb, err := os.ReadFile(filepath.Join(d, "name"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(nb))
		if !strings.HasPrefix(name, "package") {
			continue
		}
		max, _ := readUint(filepath.Join(d, "max_energy_range_uj"))
		s := &RAPL{dir: d, name: name, max: max}
		if _, err := s.Read(time.Now()); err != nil {
			unreadable = append(unreadable, d+": "+err.Error())
			continue
		}
		sensors = append(sensors, s)
	}
	return
}
