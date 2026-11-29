package ingestion

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/config"
)

func symlinkTo(t *testing.T, content string) (target, link string) {
	t.Helper()
	dir := t.TempDir()
	target = filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return target, link
}

func TestOpenNoFollow(t *testing.T) {
	target, link := symlinkTo(t, "content")
	f, err := OpenNoFollow(target)
	if err != nil {
		t.Fatalf("a regular file must open: %v", err)
	}
	_ = f.Close()

	if f, err := OpenNoFollow(link); err == nil {
		_ = f.Close()
		t.Fatal("a symlink was opened")
	} else if !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("error = %q, want it to say the path is a symbolic link", err)
	}
	if f, err := OpenNoFollow(filepath.Dir(target)); err == nil {
		_ = f.Close()
		t.Error("a directory was opened as a file")
	}
}

// The inbox sweep asks for no-follow; the CLI does not, because a path the
// user typed is theirs to choose, link or not.
func TestIngestNoFollowSymlinksOption(t *testing.T) {
	const marker = "SYMLINK-TARGET-CONTENT that is long enough to be ingested as a note."
	_, link := symlinkTo(t, marker)
	ctx := context.Background()

	p, _, _ := newTestPipeline(t, config.PolicyConfig{})
	_, err := p.Ingest(ctx, link, IngestOptions{AllowLocalFiles: true, NoFollowSymlinks: true})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("err = %v, want a symbolic-link refusal", err)
	}
	var n int
	if err := p.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d chunks were stored from a refused symlink", n)
	}

	p2, _, _ := newTestPipeline(t, config.PolicyConfig{})
	if _, err := p2.Ingest(ctx, link, IngestOptions{AllowLocalFiles: true}); err != nil {
		t.Errorf("without the option a symlink the user named is still ingested: %v", err)
	}
}
