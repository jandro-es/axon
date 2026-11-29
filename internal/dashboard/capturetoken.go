package dashboard

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// captureTokenFile holds the per-install capture token inside the profile's
// data directory (never the vault: it is a credential, not knowledge).
const captureTokenFile = "capture-token"

var captureTokenRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// LoadOrCreateCaptureToken returns the install's capture token, creating it on
// first use. The token is what a bookmarklet capture must present (see
// handleCapture); it is stable across restarts so an installed bookmarklet
// keeps working, and deleting the file rotates it. A missing or damaged file
// is replaced with a fresh token — an unreadable credential must not be
// trusted, and must not switch capture off for good either.
func LoadOrCreateCaptureToken(dataDir string) (string, error) {
	path := filepath.Join(dataDir, captureTokenFile)
	if raw, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(raw)); captureTokenRe.MatchString(tok) {
			return tok, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate capture token: %w", err)
	}
	tok := hex.EncodeToString(buf)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", fmt.Errorf("create data dir for capture token: %w", err)
	}
	// Write-then-rename so a crash never leaves a half-written token, and the
	// file is 0600 from the moment it exists.
	tmp, err := os.CreateTemp(dataDir, captureTokenFile+".*")
	if err != nil {
		return "", fmt.Errorf("write capture token: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err == nil {
		_, err = tmp.WriteString(tok + "\n")
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return "", fmt.Errorf("write capture token: %w", err)
	}
	return tok, nil
}

// captureTokenOK reports whether a presented token matches the configured one.
// No configured token means no token can match: the bookmarklet path fails
// closed. Compared in constant time.
func (s *Server) captureTokenOK(presented string) bool {
	want := s.cfg.CaptureToken
	return want != "" && subtle.ConstantTimeCompare([]byte(presented), []byte(want)) == 1
}
