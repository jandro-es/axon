//go:build !windows

package db

import (
	"os"
	"path/filepath"
	"testing"
)

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", filepath.Base(path), err)
	}
	return fi.Mode().Perm()
}

// The database holds every note's text. SQLite created it with the process
// umask, so on an ordinary machine it was 0644: any other account could read
// it, and its -wal and -shm files, which take their mode from the main file.
func TestOpenCreatesTheDatabaseOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// A write, so the WAL and shared-memory files exist.
	if _, err := d.Exec(`CREATE TABLE t (x TEXT); INSERT INTO t VALUES ('note text');`); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if got := mode(t, path+suffix); got != 0o600 {
			t.Errorf("db.sqlite%s is %04o, want 0600", suffix, got)
		}
	}
}

// Creating the file ahead of SQLite must not disturb a database that is
// already there.
func TestOpenLeavesAnExistingDatabasesContentsAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`CREATE TABLE t (x TEXT); INSERT INTO t VALUES ('kept');`); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	var x string
	if err := d2.QueryRow(`SELECT x FROM t`).Scan(&x); err != nil || x != "kept" {
		t.Fatalf("row = %q, err = %v", x, err)
	}
}
