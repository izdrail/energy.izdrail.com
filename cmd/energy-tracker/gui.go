//go:build !nogui

package main

import (
	"log"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"

	eapp "energy.izdrail.com/internal/app"
	"energy.izdrail.com/internal/ui"
)

func runGUI() {
	be, err := eapp.NewClientBackend()
	if err != nil {
		log.Fatal(err)
	}
	// Make the GUI work out of the box: start the background service if it is not running.
	go func() { _ = eapp.EnsureDaemon(be.Sock, 6*time.Second) }()
	a := app.NewWithID("com.izdrail.energytracker")
	w := ui.New(a, be)
	// Closing the window hides it; tracking continues in the background service.
	if desk, ok := a.(desktop.App); ok {
		show := fyne.NewMenuItem("Show Energy Tracker", func() { w.Window().Show() })
		desk.SetSystemTrayMenu(fyne.NewMenu("Energy Tracker", show))
		w.Window().SetCloseIntercept(func() { w.Window().Hide() })
	}
	go func() {
		for range time.Tick(2 * time.Second) {
			fyne.Do(w.Refresh)
		}
	}()
	w.Window().ShowAndRun()
}
