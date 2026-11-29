package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jandro-es/axon/internal/config"
)

// The data dir holds the index of every note (db.sqlite and SQLite's -wal and
// -shm side files), database snapshots, exports and logs. None of it is for
// any other account on the machine. Before this, the directory was created
// 0755 and SQLite created the database with the process umask, so on an
// ordinary multi-user machine all of it was world-readable.
//
// Two layers, on purpose. The directory at 0700 is the one that matters: it
// covers everything inside, whatever mode each file has. The database files
// at 0600 are for the case where the directory cannot be closed (see
// dataDirIsOwn) and for anything that copies them elsewhere.
const (
	dataDirMode  os.FileMode = 0o700
	dataFileMode os.FileMode = 0o600
	// othersMask is the group and other permission bits.
	othersMask os.FileMode = 0o077
)

// dbFiles are the database and the side files SQLite keeps beside it.
func dbFiles(paths config.ResolvedPaths) []string {
	if paths.DBPath == "" {
		return nil
	}
	return []string{paths.DBPath, paths.DBPath + "-wal", paths.DBPath + "-shm"}
}

// dataDirIsOwn reports whether the data dir is a folder AXON may close to
// other accounts. data_dir is the owner's to set and nothing stops it naming
// a folder that holds other things; chmod 700 on a home folder, or on a
// folder with the vault inside it, would change who can reach files that are
// not AXON's. When it is not, why says what the folder is.
func dataDirIsOwn(paths config.ResolvedPaths) (own bool, why string) {
	dir := filepath.Clean(paths.DataDir)
	if dir == string(filepath.Separator) || dir == filepath.VolumeName(dir)+string(filepath.Separator) {
		return false, "the root of the disk"
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(home) == dir {
		return false, "your home folder"
	}
	if paths.VaultPath != "" {
		if rel, err := filepath.Rel(dir, filepath.Clean(paths.VaultPath)); err == nil &&
			rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return false, "the folder your vault is in"
		}
	}
	return true, ""
}

// SecureDataDir closes the data dir and the database files to other
// accounts, and returns a line for each thing it changed. It is how an
// install made before this fix is repaired: `axon start` and `axon init`
// call it. Nothing to change is not an error, and neither is a data dir that
// does not exist yet. It does nothing on Windows, where these mode bits do
// not describe who can read a file.
//
// Only modes that grant something to group or other are touched, and only
// ever towards fewer permissions: a file the owner has made stricter still
// (0400) is left as it is.
func SecureDataDir(paths config.ResolvedPaths) (changed []string, err error) {
	if runtime.GOOS == "windows" || paths.DataDir == "" {
		return nil, nil
	}
	var errs []error
	tighten := func(path, label string, want os.FileMode) {
		fi, serr := os.Stat(path)
		if serr != nil {
			return // not there (yet): nothing to tighten
		}
		have := fi.Mode().Perm()
		if have&othersMask == 0 {
			return
		}
		if cerr := os.Chmod(path, have&want); cerr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, cerr))
			return
		}
		changed = append(changed, fmt.Sprintf("%s %04o → %04o", label, have, have&want))
	}
	if own, _ := dataDirIsOwn(paths); own {
		tighten(paths.DataDir, "data dir", dataDirMode)
	}
	for _, f := range dbFiles(paths) {
		tighten(f, filepath.Base(f), dataFileMode)
	}
	return changed, errors.Join(errs...)
}

// dataPermissionsCheck reports anything in the data dir that another account
// on the machine can read. `axon start` repairs this by itself, so a warning
// here means the repair could not be made (the files belong to someone else),
// something loosened them afterwards, or data_dir is a folder AXON will not
// close.
func dataPermissionsCheck(paths config.ResolvedPaths) Check {
	const name = "data-permissions"
	if runtime.GOOS == "windows" {
		return Check{Name: name, Status: StatusOK, Detail: "not checked on Windows"}
	}
	dirInfo, err := os.Stat(paths.DataDir)
	if err != nil {
		return Check{Name: name, Status: StatusOK, Detail: "data dir not created yet"}
	}
	dirLoose := dirInfo.Mode().Perm()&othersMask != 0
	var looseFiles []string
	for _, f := range dbFiles(paths) {
		if fi, serr := os.Stat(f); serr == nil && fi.Mode().Perm()&othersMask != 0 {
			looseFiles = append(looseFiles, fmt.Sprintf("%s (%o)", filepath.Base(f), fi.Mode().Perm()))
		}
	}
	if !dirLoose && len(looseFiles) == 0 {
		return Check{Name: name, Status: StatusOK, Detail: "the data dir and database are private to your account"}
	}

	own, why := dataDirIsOwn(paths)
	var loose, fix []string
	if dirLoose {
		loose = append(loose, fmt.Sprintf("%s (%o)", paths.DataDir, dirInfo.Mode().Perm()))
		if own {
			fix = append(fix, "chmod 700 "+shellQuote(paths.DataDir))
		}
	}
	if len(looseFiles) > 0 {
		loose = append(loose, looseFiles...)
		fix = append(fix, "chmod 600 "+shellQuote(paths.DBPath)+"*")
	}
	detail := "readable by other accounts on this computer: " + strings.Join(loose, ", ")
	if dirLoose && !own {
		detail += fmt.Sprintf(" — data_dir is %s, so AXON does not change that folder's permissions; "+
			"the snapshots, exports and logs AXON keeps in it stay readable", why)
		if len(fix) == 0 {
			return Check{Name: name, Status: StatusWarn, Detail: detail,
				Fix: "give AXON a folder of its own: set data_dir to one such as ~/.axon/profiles/<profile> and move the contents there"}
		}
	}
	return Check{Name: name, Status: StatusWarn, Detail: detail, Fix: strings.Join(fix, " && ")}
}

// shellQuote single-quotes s for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
