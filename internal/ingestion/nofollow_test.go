package ingestion

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// swapSTT stands in for a transcriber that opens the recording by name. On
// its first call it replaces the original path with a link to a secret, the
// way a racing writer would after the pipeline's own check, and from then on
// reports whatever is at the path it is handed.
type swapSTT struct {
	original, secret string
	swapped          bool
	sawPaths         []string
}

func (s *swapSTT) swap(t *testing.T) {
	if s.swapped {
		return
	}
	s.swapped = true
	if err := os.Remove(s.original); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(s.secret, s.original); err != nil {
		t.Fatal(err)
	}
}

type swapSTTWithT struct {
	*swapSTT
	t *testing.T
}

func (s swapSTTWithT) Probe(_ context.Context, path string) (time.Duration, error) {
	s.swap(s.t)
	s.sawPaths = append(s.sawPaths, path)
	return time.Minute, nil
}

func (s swapSTTWithT) Transcribe(_ context.Context, path string) (Transcript, error) {
	s.swap(s.t)
	s.sawPaths = append(s.sawPaths, path)
	b, err := os.ReadFile(path) // follows links, as an external tool would
	if err != nil {
		return Transcript{}, err
	}
	return Transcript{Text: "transcript of: " + string(b) + " — padded so the note is long enough to keep.", Model: "fake"}, nil
}

// With NoFollowSymlinks an audio input is opened once, no-follow, and
// everything after that (the transcriber, the hash, the archive copy) works
// from that one opening. The path the sweep listed is never opened again, so
// swapping it for a link afterwards gets the attacker nothing.
func TestIngestNoFollowAudioIsNotReopenedByPath(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "id_rsa")
	if err := os.WriteFile(secret, []byte("PRIVATE-KEY-MATERIAL"), 0o600); err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(dir, "standup.m4a")
	if err := os.WriteFile(audio, []byte("GENUINE-AUDIO-BYTES"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "probe-link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	p, _, _ := newTestPipeline(t, config.PolicyConfig{})
	stt := &swapSTT{original: audio, secret: secret}
	p.STT = swapSTTWithT{stt, t}
	ctx := context.Background()

	res, err := p.Ingest(ctx, audio, IngestOptions{AllowLocalFiles: true, NoFollowSymlinks: true})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if len(stt.sawPaths) == 0 {
		t.Fatal("the transcriber was never called")
	}
	for _, got := range stt.sawPaths {
		if got == audio {
			t.Errorf("the transcriber was handed the original path %q, which can be swapped under it", got)
		}
		if filepath.Ext(got) != ".m4a" {
			t.Errorf("the private copy %q lost its extension; transcribers detect the format from it", got)
		}
		if _, err := os.Lstat(got); !os.IsNotExist(err) {
			t.Errorf("the private copy %q was left behind", got)
		}
	}

	root := p.Vault.Root()
	var leaked, kept bool
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(path)
		if strings.Contains(string(b), "PRIVATE-KEY-MATERIAL") {
			leaked = true
			t.Errorf("the link's target reached the vault at %s", path)
		}
		if strings.Contains(string(b), "GENUINE-AUDIO-BYTES") {
			kept = true
		}
		return nil
	})
	if !leaked && !kept {
		t.Error("the real recording should still be transcribed and archived")
	}
	// The note still names where the recording came from, not a temp file.
	if res.NotePath != "" {
		note, _ := os.ReadFile(filepath.Join(root, res.NotePath))
		for _, got := range stt.sawPaths {
			if got != audio && strings.Contains(string(note), got) {
				t.Errorf("the note refers to the private copy %q:\n%s", got, note)
			}
		}
		if !strings.Contains(string(note), "standup.m4a") {
			t.Errorf("the note should still name the recording it came from:\n%s", note)
		}
	}
}
