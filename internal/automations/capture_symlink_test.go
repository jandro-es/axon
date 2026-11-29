package automations

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// vaultContains reports whether any file under the vault contains needle.
func vaultContains(t *testing.T, root, needle string) (string, bool) {
	t.Helper()
	var hit string
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		if b, rerr := os.ReadFile(p); rerr == nil && strings.Contains(string(b), needle) {
			hit = p
		}
		return nil
	})
	return hit, hit != ""
}

// A vault shared through git or a sync service can arrive with a symlink in
// its inbox. The inbox sweep followed it: `00-Inbox/notes.txt -> ~/.ssh/id_rsa`
// was read, turned into a knowledge note, indexed, and (with enrichment on)
// sent to a model. The watch-folder sweep already refused symlinks; the inbox
// itself did not.
func TestCaptureRefusesASymlinkInTheInbox(t *testing.T) {
	rc, _ := newRC(t, nil)
	ctx := context.Background()
	root := rc.Vault.Root()

	secret := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(secret, []byte("TOP-SECRET-PRIVATE-KEY-MATERIAL for capture testing, long enough to ingest."), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "00-Inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "00-Inbox", "notes.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	res, err := (Capture{}).Run(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Summary, "captured 1") {
		t.Errorf("the symlink was captured: %q", res.Summary)
	}
	if where, found := vaultContains(t, root, "TOP-SECRET-PRIVATE-KEY-MATERIAL"); found {
		t.Fatalf("the link's target was copied into the vault at %s", where)
	}
	var chunks int
	if err := rc.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks WHERE text LIKE '%TOP-SECRET%'").Scan(&chunks); err != nil {
		t.Fatal(err)
	}
	if chunks != 0 {
		t.Fatalf("the link's target was indexed (%d chunks)", chunks)
	}
	// The link is left where it is, and the owner is told why nothing happened.
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the symlink should be left in place, untouched (err=%v)", err)
	}
	q, _ := os.ReadFile(filepath.Join(root, ".axon", "review-queue.md"))
	if !strings.Contains(string(q), "notes.txt") || !strings.Contains(string(q), "symbolic link") {
		t.Errorf("the review queue should say the file was refused as a symbolic link:\n%s", q)
	}

	// Said once, not on every five-minute tick.
	if _, err := (Capture{}).Run(ctx, rc); err != nil {
		t.Fatal(err)
	}
	q2, _ := os.ReadFile(filepath.Join(root, ".axon", "review-queue.md"))
	if strings.Count(string(q2), "symbolic link") != 1 {
		t.Errorf("the refusal should be reported once:\n%s", q2)
	}
}

// A real file beside the link is still captured: the refusal is per entry.
func TestCaptureStillTakesRealFilesBesideASymlink(t *testing.T) {
	rc, _ := newRC(t, nil)
	root := rc.Vault.Root()
	writeInbox(t, root, map[string]string{"real.txt": "Plain text knowledge dropped into the inbox for capture testing."})
	target := filepath.Join(t.TempDir(), "elsewhere.txt")
	if err := os.WriteFile(target, []byte("outside the vault"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "00-Inbox", "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res, err := (Capture{}).Run(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Summary, "captured 1") {
		t.Errorf("summary = %q, want the real file captured", res.Summary)
	}
}
