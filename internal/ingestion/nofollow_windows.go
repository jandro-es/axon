//go:build windows

package ingestion

import (
	"fmt"
	"os"
)

// OpenNoFollow: see nofollow.go. Windows has no O_NOFOLLOW, so this checks
// the name with Lstat, opens it, and then confirms the handle it got is the
// same file it checked. A link swapped in between fails that comparison.
func OpenNoFollow(path string) (*os.File, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("open %q: %w", path, ErrSymlink)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) {
		_ = f.Close()
		return nil, fmt.Errorf("open %q: the file changed while it was being opened", path)
	}
	return regularOrClose(f, path)
}
