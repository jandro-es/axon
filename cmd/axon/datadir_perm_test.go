//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// End to end through the CLI: a fresh `axon init` leaves nothing in the data
// dir that another account on the machine can read.
func TestInitLeavesTheDataDirAndDatabasePrivate(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeTempConfig(t, dir)
	if out, err := run(t, "init", "--config", cfgPath); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	var dbPath string
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.Name() == "db.sqlite" {
			dbPath = p
		}
		return nil
	})
	if dbPath == "" {
		t.Fatal("init created no db.sqlite")
	}
	for path, want := range map[string]os.FileMode{filepath.Dir(dbPath): 0o700, dbPath: 0o600} {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Errorf("%s is %04o, want %04o", filepath.Base(path), got, want)
		}
	}
}
