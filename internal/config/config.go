// Package config loads and saves settings as JSON under XDG_CONFIG_HOME.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Config struct {
	SampleSeconds   int           `json:"sample_seconds"`
	TariffPence     float64       `json:"tariff_pence_per_kwh"`
	StandingPence   float64       `json:"standing_charge_pence_per_day"`
	Currency        string        `json:"currency"`
	TariffEffective string        `json:"tariff_effective"` // YYYY-MM-DD, set by the user
	Country         string        `json:"country"`
	AutoStart       bool          `json:"autostart_on_login"`
	AutoTrack       bool          `json:"start_tracking_on_launch"`
	RetentionDays   int           `json:"retention_days"` // 0 = keep forever
	ManualPrices    []ManualPrice `json:"manual_prices,omitempty"`
	// TotalsSince resets the dashboard "total cost since tracking started" counter:
	// when set (YYYY-MM-DD), totals count from that date instead of the first-ever session.
	TotalsSince string `json:"totals_since,omitempty"`
}

// TotalsFrom parses TotalsSince. ok is false when unset or unparseable (totals then
// cover everything since the first-ever session).
func (c Config) TotalsFrom() (time.Time, bool) {
	if c.TotalsSince == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", c.TotalsSince, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// Default has NO invented tariff: TariffPence is 0 until the user sets one, and the UI says so.
// ManualPrice is a retail price the user typed in for a country (major currency units per kWh).
type ManualPrice struct {
	Country  string  `json:"country"`
	PerKWh   float64 `json:"per_kwh"`
	Currency string  `json:"currency"`
	Date     string  `json:"date"`
}

func Default() Config {
	return Config{SampleSeconds: 2, Currency: "GBP", Country: "GB", AutoTrack: true}
}

func Dir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "energy-tracker")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "energy-tracker")
}

func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return Default(), err
	}
	if c.SampleSeconds < 1 {
		c.SampleSeconds = 2
	}
	return c, nil
}

func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
