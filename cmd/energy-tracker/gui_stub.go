//go:build nogui

package main

import "log"

func runGUI() { log.Fatal("this binary was built with -tags nogui (daemon only)") }
