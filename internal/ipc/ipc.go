// Package ipc lets the GUI control the background daemon over a unix socket (JSON lines).
package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

	"energy.izdrail.com/internal/tracker"
)

type Request struct {
	Cmd string `json:"cmd"` // snapshot|start|pause|resume|stop
}
type Response struct {
	OK       bool              `json:"ok"`
	Err      string            `json:"err,omitempty"`
	Snapshot *tracker.Snapshot `json:"snapshot,omitempty"`
}

func SocketPath() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "energy-tracker.sock")
	}
	return filepath.Join(os.TempDir(), "energy-tracker-"+itoa(os.Getuid())+".sock")
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

// Serve handles requests until the listener closes.
func Serve(l net.Listener, tr *tracker.Tracker, now func() time.Time) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("ipc: request panicked: %v", r)
				}
			}()
			c.SetDeadline(time.Now().Add(5 * time.Second))
			var rq Request
			if err := json.NewDecoder(bufio.NewReader(c)).Decode(&rq); err != nil {
				return
			}
			var err error
			switch rq.Cmd {
			case "start":
				err = tr.Start(now())
			case "pause":
				err = tr.Pause(now())
			case "resume":
				err = tr.Resume(now())
			case "stop":
				err = tr.Stop(now())
			case "snapshot":
			default:
				err = errors.New("unknown command")
			}
			s := tr.Snapshot()
			rs := Response{OK: err == nil, Snapshot: &s}
			if err != nil {
				rs.Err = err.Error()
			}
			json.NewEncoder(c).Encode(rs)
		}()
	}
}

// Call sends one request. A refused connection means the daemon is not running.
func Call(path string, cmd string) (*Response, error) {
	c, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if err := json.NewEncoder(c).Encode(Request{Cmd: cmd}); err != nil {
		return nil, err
	}
	var rs Response
	if err := json.NewDecoder(c).Decode(&rs); err != nil {
		return nil, err
	}
	return &rs, nil
}
