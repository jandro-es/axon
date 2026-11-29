//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/config"
)

func permOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return fi.Mode().Perm()
}

// looseInstall lays out a data dir the way every install before this fix has
// it: directory 0755, database and its side files 0644.
func looseInstall(t *testing.T, dataDir string) config.ResolvedPaths {
	t.Helper()
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	paths := config.ResolvedPaths{
		DataDir:   dataDir,
		DBPath:    filepath.Join(dataDir, "db.sqlite"),
		LogsDir:   filepath.Join(dataDir, "logs"),
		VaultPath: filepath.Join(t.TempDir(), "vault"),
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(paths.DBPath+suffix, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(paths.DBPath+suffix, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestSecureDataDirTightensAnExistingInstall(t *testing.T) {
	paths := looseInstall(t, filepath.Join(t.TempDir(), "profiles", "personal"))
	other := filepath.Join(paths.DataDir, "axon.pid")
	if err := os.WriteFile(other, []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := SecureDataDir(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := permOf(t, paths.DataDir); got != 0o700 {
		t.Errorf("data dir is %04o, want 0700", got)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if got := permOf(t, paths.DBPath+suffix); got != 0o600 {
			t.Errorf("db.sqlite%s is %04o, want 0600", suffix, got)
		}
	}
	if got := permOf(t, other); got != 0o644 {
		t.Errorf("an unrelated file was changed to %04o; the 0700 directory already covers it", got)
	}
	if len(changed) != 4 {
		t.Errorf("changed = %q, want the directory and three files", changed)
	}

	// A second call has nothing to do and says so.
	again, err := SecureDataDir(paths)
	if err != nil || len(again) != 0 {
		t.Errorf("second call: changed = %q, err = %v; want nothing", again, err)
	}
}

func TestSecureDataDirWithNoDataDirYetIsNotAnError(t *testing.T) {
	paths := config.ResolvedPaths{DataDir: filepath.Join(t.TempDir(), "absent")}
	paths.DBPath = filepath.Join(paths.DataDir, "db.sqlite")
	if changed, err := SecureDataDir(paths); err != nil || len(changed) != 0 {
		t.Errorf("changed = %q, err = %v", changed, err)
	}
}

// data_dir is the owner's to set, and nothing stops it being a folder that
// holds other things. Closing such a folder to other accounts is not AXON's
// call: the database files are still tightened, the folder is left alone.
func TestSecureDataDirLeavesAFolderThatIsNotItsOwnAlone(t *testing.T) {
	t.Run("the home folder", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		paths := looseInstall(t, home)
		if _, err := SecureDataDir(paths); err != nil {
			t.Fatal(err)
		}
		if got := permOf(t, home); got != 0o755 {
			t.Errorf("the home folder was changed to %04o", got)
		}
		if got := permOf(t, paths.DBPath); got != 0o600 {
			t.Errorf("db.sqlite is %04o, want 0600 even when the folder is left alone", got)
		}
	})
	t.Run("a folder that contains the vault", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "everything")
		paths := looseInstall(t, dir)
		paths.VaultPath = filepath.Join(dir, "Notes")
		if _, err := SecureDataDir(paths); err != nil {
			t.Fatal(err)
		}
		if got := permOf(t, dir); got != 0o755 {
			t.Errorf("a folder holding the vault was changed to %04o", got)
		}
	})
}

func TestDataPermissionsCheck(t *testing.T) {
	t.Run("loose", func(t *testing.T) {
		paths := looseInstall(t, filepath.Join(t.TempDir(), "personal"))
		c := dataPermissionsCheck(paths)
		if c.Name != "data-permissions" || c.Status != StatusWarn {
			t.Fatalf("check = %+v, want a data-permissions warning", c)
		}
		for _, want := range []string{"other accounts", "db.sqlite", "755", "644"} {
			if !strings.Contains(c.Detail, want) {
				t.Errorf("detail %q should mention %q", c.Detail, want)
			}
		}
		if !strings.Contains(c.Fix, "chmod 700") || !strings.Contains(c.Fix, "chmod 600") || !strings.Contains(c.Fix, paths.DataDir) {
			t.Errorf("fix = %q, want the chmod commands for this data dir", c.Fix)
		}
	})
	t.Run("tight", func(t *testing.T) {
		paths := looseInstall(t, filepath.Join(t.TempDir(), "personal"))
		if _, err := SecureDataDir(paths); err != nil {
			t.Fatal(err)
		}
		if c := dataPermissionsCheck(paths); c.Status != StatusOK || c.Fix != "" {
			t.Fatalf("check = %+v, want ok with no fix", c)
		}
	})
	t.Run("not created yet", func(t *testing.T) {
		paths := config.ResolvedPaths{DataDir: filepath.Join(t.TempDir(), "absent")}
		if c := dataPermissionsCheck(paths); c.Status != StatusOK {
			t.Fatalf("check = %+v, want ok before setup has run", c)
		}
	})
	t.Run("a folder AXON will not close itself", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		paths := looseInstall(t, home)
		if _, err := SecureDataDir(paths); err != nil {
			t.Fatal(err)
		}
		c := dataPermissionsCheck(paths)
		if c.Status != StatusWarn || !strings.Contains(c.Detail, "data_dir") || strings.Contains(c.Fix, "chmod 700") {
			t.Fatalf("check = %+v, want a warning that points at data_dir, not a chmod of a shared folder", c)
		}
	})
}

func TestDoctorIncludesDataPermissions(t *testing.T) {
	cfg := cfgWithAuth("subscription")
	p := cfg.Profiles["personal"]
	p.DataDir = filepath.Join(t.TempDir(), "personal")
	p.VaultPath = filepath.Join(t.TempDir(), "vault")
	cfg.Profiles["personal"] = p
	looseInstall(t, p.DataDir)

	c, ok := checkNamed(Doctor(cfg, "personal").Checks, "data-permissions")
	if !ok {
		t.Fatal("doctor has no data-permissions check")
	}
	if c.Status != StatusWarn {
		t.Errorf("status = %s, want warn for a 0755 data dir", c.Status)
	}
}

func TestInitCreatesTheDataDirOwnerOnlyAndTightensAnOldOne(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "personal")
	paths := config.ResolvedPaths{DataDir: dir, DBPath: filepath.Join(dir, "db.sqlite"), LogsDir: filepath.Join(dir, "logs"), VaultPath: filepath.Join(t.TempDir(), "vault")}
	if r := dataDirStep(paths, config.Profile{}); r.Status != StepDone {
		t.Fatalf("first run: %+v", r)
	}
	for _, d := range []string{dir, paths.LogsDir, filepath.Join(dir, "exports"), filepath.Join(dir, "snapshots")} {
		if got := permOf(t, d); got != 0o700 {
			t.Errorf("%s created %04o, want 0700", filepath.Base(d), got)
		}
	}
	if r := dataDirStep(paths, config.Profile{}); r.Status != StepAlready {
		t.Errorf("second run should report nothing to do: %+v", r)
	}

	// An install made before this fix.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := dataDirStep(paths, config.Profile{})
	if r.Status != StepDone || !strings.Contains(r.Detail, "permissions") {
		t.Errorf("re-running init on a 0755 data dir should say it tightened permissions: %+v", r)
	}
	if got := permOf(t, dir); got != 0o700 {
		t.Errorf("data dir is %04o after init, want 0700", got)
	}
}
