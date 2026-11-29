package ingestion

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

// privateCopy opens path no-follow and copies it to a new file that only this
// process's user can read, returning the copy's path and a function that
// removes it.
//
// It is for inputs that something else has to open BY NAME: an audio file
// goes to an external transcriber, which cannot be handed a no-follow file
// descriptor. Opening the original no-follow and then passing its path on
// would leave the name free to be swapped for a link before the transcriber
// got to it. The copy's name is random and in a directory nothing else is
// told about, so there is nothing to swap. The original's extension is kept
// because transcribers pick the decoder from it.
//
// There is deliberately no size limit here: a recording too large to
// transcribe is still archived, and the archive step must read from the same
// opening as everything else.
func privateCopy(path string) (string, func(), error) {
	src, err := OpenNoFollow(path)
	if err != nil {
		return "", nil, err
	}
	defer src.Close()
	dst, err := os.CreateTemp("", "axon-ingest-*"+filepath.Ext(path)) // created 0600
	if err != nil {
		return "", nil, fmt.Errorf("private copy of %q: %w", filepath.Base(path), err)
	}
	cleanup := func() { _ = os.Remove(dst.Name()) }
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		cleanup()
		return "", nil, fmt.Errorf("private copy of %q: %w", filepath.Base(path), err)
	}
	if err := dst.Close(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("private copy of %q: %w", filepath.Base(path), err)
	}
	return dst.Name(), cleanup, nil
}
