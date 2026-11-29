package app

import (
	"os"
	"testing"
)

func TestClientBackendFirstLaunch(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	b, err := NewClientBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Store.Close()
	if _, err := os.Stat(DBPath()); err != nil {
		t.Fatal(err)
	}
}
