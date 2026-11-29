//go:build !windows

package ingestion

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// OpenNoFollow: see nofollow.go. O_NOFOLLOW makes the kernel refuse a link in
// the same step as the open, so there is no gap to race. O_NONBLOCK keeps an
// open of a FIFO from hanging the caller before regularOrClose can refuse it;
// it has no effect on reading a regular file.
func OpenNoFollow(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		// ELOOP on Linux and macOS; FreeBSD reports EMLINK.
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK) {
			return nil, fmt.Errorf("open %q: %w", path, ErrSymlink)
		}
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	return regularOrClose(f, path)
}
