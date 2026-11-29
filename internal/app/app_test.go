package app

import (
	"testing"
	"time"

	"energy.izdrail.com/internal/config"
)

func TestEffectiveTariff(t *testing.T) {
	c := config.Default()
	if v := EffectiveTariff(c, time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)); v != 26.32 {
		t.Fatal("ofgem reference expected", v)
	}
	if v := EffectiveTariff(c, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)); v != 0 {
		t.Fatal("must not guess outside known periods", v)
	}
	c.TariffPence = 31.5
	if v := EffectiveTariff(c, time.Now()); v != 31.5 {
		t.Fatal("user tariff wins", v)
	}
}

func TestDiscoverSensorsWarnsWhenNothing(t *testing.T) {
	_, w := DiscoverSensors(t.TempDir())
	if len(w) == 0 {
		t.Fatal("limitations must be reported")
	}
}
