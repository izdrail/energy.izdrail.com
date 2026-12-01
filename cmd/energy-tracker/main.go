// energy-tracker: background daemon, sensor probe and (separately built) GUI entry point.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"energy.izdrail.com/internal/app"
	"energy.izdrail.com/internal/config"
	"energy.izdrail.com/internal/ipc"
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
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) && cmd != "rapl-setup" {
		_ = config.Save(cfgPath, cfg) // first run: persist the UK defaults (GBP, Ofgem price cap reference)
	}
	switch cmd {
	case "rapl-setup": // run as root by the GUI through pkexec
		uid := -1
		if len(os.Args) > 2 {
			uid, _ = strconv.Atoi(os.Args[2])
		}
		if err := app.RAPLSetup(uid); err != nil {
			log.Fatal(err)
		}
		fmt.Println("CPU energy counters are now readable by uid", uid)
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
	case "doctor": // why is the background service not running? prints the real reason
		fmt.Println(app.Diagnose(ipc.SocketPath()))
		if err := app.EnsureDaemon(ipc.SocketPath(), 6*time.Second); err != nil {
			fmt.Println("\nstart attempt failed:\n" + err.Error())
			os.Exit(1)
		}
		fmt.Println("\nbackground service is running")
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
		fmt.Fprintln(os.Stderr, "usage: energy-tracker [daemon|gui|doctor|probe|export|rapl-setup UID]")
		os.Exit(2)
	}
}
