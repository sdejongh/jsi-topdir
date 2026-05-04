package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisitedTracker_FirstVisitReturnsFalse(t *testing.T) {
	root := t.TempDir()
	tr := newVisited()
	seen, err := tr.markVisited(root)
	if err != nil {
		t.Fatalf("markVisited: %v", err)
	}
	if seen {
		t.Errorf("first visit reported as already seen")
	}
}

func TestVisitedTracker_SecondVisitReturnsTrue(t *testing.T) {
	root := t.TempDir()
	tr := newVisited()
	if _, err := tr.markVisited(root); err != nil {
		t.Fatalf("first markVisited: %v", err)
	}
	seen, err := tr.markVisited(root)
	if err != nil {
		t.Fatalf("second markVisited: %v", err)
	}
	if !seen {
		t.Errorf("second visit not reported as already seen")
	}
}

func TestVisitedTracker_DetectsSymlinkLoop(t *testing.T) {
	if os.Getenv("CI_SKIP_SYMLINK") != "" {
		t.Skip("symlink test skipped")
	}
	root := t.TempDir()
	sub := filepath.Join(root, "child")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	link := filepath.Join(sub, "loop")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("cannot create symlink (likely Windows without admin): %v", err)
	}
	tr := newVisited()
	if _, err := tr.markVisited(root); err != nil {
		t.Fatalf("mark root: %v", err)
	}
	seen, err := tr.markVisited(link)
	if err != nil {
		t.Fatalf("mark loop: %v", err)
	}
	if !seen {
		t.Errorf("symlink loop not detected: %q should resolve to root", link)
	}
}
