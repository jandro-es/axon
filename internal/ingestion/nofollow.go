package ingestion

import (
	"errors"
	"fmt"
	"os"
)

// ErrSymlink is returned when a path that must be a file in its own right
// turns out to be a symbolic link.
var ErrSymlink = errors.New("is a symbolic link, and links are not followed here")

// OpenNoFollow opens a local file for reading, refusing a symbolic link in
// the final path component and anything that is not a regular file (a
// directory, a FIFO, a device).
//
// It exists for paths AXON picked up by itself rather than ones the user
// typed: files swept from the inbox or a watched folder. Those folders can be
// filled by something other than the owner (a synced or shared vault, a
// download), and `notes.txt -> ~/.ssh/id_rsa` must not be read on its say-so.
// Checking with Lstat first is not enough by itself, because the name can be
// swapped between the check and the open; the refusal has to happen in the
// open. See nofollow_unix.go and nofollow_windows.go.
//
// Only the last component is covered. A symlinked directory higher up the
// path is the owner's own layout (a vault kept on another volume) and is
// followed as before.

// regularOrClose keeps f only if it is a regular file.
func regularOrClose(f *os.File, path string) (*os.File, error) {
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	if !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("open %q: not a regular file", path)
	}
	return f, nil
}
