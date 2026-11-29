// energy-tracker: background daemon, sensor probe and (separately built) GUI entry point.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"energy.izdrail.com/internal/app"
	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/store"
)

func main() {
	cmd := "daemon"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	cfgPath := filepath.Join(config.Dir(), "config.json")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	switch cmd {
	case "daemon":
		sensors, warns := app.DiscoverSensors("/sys/class/powercap")
		for _, w := range warns {
			log.Print("warning: ", w)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := app.Run(ctx, cfg, sensors); err != nil {
			log.Fatal(err)
		}
	case "probe":
		sensors, warns := app.DiscoverSensors("/sys/class/powercap")
		for _, w := range warns {
			fmt.Println("warning:", w)
		}
		for _, s := range sensors {
			r, err := s.Read(time.Now())
			switch {
			case err != nil:
				fmt.Printf("%s (%s): ERROR %v\n", s.ID(), s.Domain(), err)
			case r.CounterUJ != nil:
				fmt.Printf("%s (%s): counter %d uJ (measured)\n", s.ID(), s.Domain(), *r.CounterUJ)
			case r.PowerW != nil:
				fmt.Printf("%s (%s): %.2f W (integrated)\n", s.ID(), s.Domain(), *r.PowerW)
			}
		}
	case "export":
		st, err := store.Open(app.DBPath())
		if err != nil {
			log.Fatal(err)
		}
		defer st.Close()
		if err := st.ExportCSV(os.Stdout); err != nil {
			log.Fatal(err)
		}
	case "gui":
		runGUI()
	default:
		fmt.Fprintln(os.Stderr, "usage: energy-tracker [daemon|gui|probe|export]")
		os.Exit(2)
	}
}
