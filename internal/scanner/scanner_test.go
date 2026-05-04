package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestScan_EmptyDirectory(t *testing.T) {
	root := t.TempDir()
	s := New(Config{Root: root, Depth: 1})
	res, err := s.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(res.Entries))
	}
	if res.Root.Size != 0 {
		t.Errorf("expected root size 0, got %d", res.Root.Size)
	}
}

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	buf := make([]byte, size)
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestScan_DirectChildren(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a", "file"), 1000)
	writeFile(t, filepath.Join(root, "b", "file"), 5000)

	s := New(Config{Root: root, Depth: 1})
	res, err := s.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(res.Entries))
	}
	byName := map[string]Node{}
	for _, e := range res.Entries {
		byName[filepath.Base(e.Path)] = e
	}
	if byName["a"].Size != 1000 {
		t.Errorf("a.Size = %d, want 1000", byName["a"].Size)
	}
	if byName["b"].Size != 5000 {
		t.Errorf("b.Size = %d, want 5000", byName["b"].Size)
	}
	if byName["a"].Items != 1 {
		t.Errorf("a.Items = %d, want 1", byName["a"].Items)
	}
}

func TestScan_NestedSizesAggregate(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "outer", "inner")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(deep, "f"), 7000)

	s := New(Config{Root: root, Depth: 1})
	res, err := s.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(res.Entries))
	}
	if res.Entries[0].Size != 7000 {
		t.Errorf("outer.Size = %d, want 7000 (aggregated)", res.Entries[0].Size)
	}
	if res.Entries[0].Depth != 1 {
		t.Errorf("outer.Depth = %d, want 1", res.Entries[0].Depth)
	}
}

func TestScan_DepthTwoListsBothLevels(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "outer", "inner")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(deep, "f"), 7000)

	s := New(Config{Root: root, Depth: 2})
	res, err := s.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("expected 2 entries (outer + inner), got %d", len(res.Entries))
	}
}

func TestScan_PermissionDeniedYieldsWarning(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses permission errors")
	}
	if runtime.GOOS == "windows" {
		t.Skip("chmod-style perm denial not portable on windows")
	}
	root := t.TempDir()
	denied := filepath.Join(root, "locked")
	if err := os.Mkdir(denied, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(denied, 0o755) })

	s := New(Config{Root: root, Depth: 1})
	res, err := s.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Warnings) == 0 {
		t.Errorf("expected at least 1 warning")
	}
	var found bool
	for _, e := range res.Entries {
		if filepath.Base(e.Path) == "locked" && e.Status == StatusDenied {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a denied entry for 'locked'")
	}
}

func TestScan_StressTreeNoRace(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 30; i++ {
		dir := filepath.Join(root, "d"+string(rune('a'+i%26))+string(rune('0'+i/26)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "f"), 1024*(i+1))
	}
	s := New(Config{Root: root, Depth: 0})
	res, err := s.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Entries) != 30 {
		t.Errorf("expected 30 entries, got %d", len(res.Entries))
	}
}

// TestScan_HighFanOutNoDeadlock guards against the deadlock that occurs when
// a directory has more subdirectories than the worker pool's job buffer can hold:
// all workers simultaneously block on sending new jobs while no one consumes.
func TestScan_HighFanOutNoDeadlock(t *testing.T) {
	root := t.TempDir()
	// Create 500 sibling subdirs, each with one nested subdir, to stress the
	// channel buffer (workers*4 ≈ tens) far beyond capacity from a single dir.
	for i := 0; i < 500; i++ {
		dir := filepath.Join(root, fmt.Sprintf("d%04d", i))
		nested := filepath.Join(dir, "child")
		if err := os.MkdirAll(nested, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(nested, "f"), 100)
	}

	done := make(chan struct{})
	var res Result
	var err error
	go func() {
		s := New(Config{Root: root, Depth: 0})
		res, err = s.Scan()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("Scan deadlocked on high fan-out tree")
	}
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Entries) != 1000 { // 500 top + 500 nested
		t.Errorf("expected 1000 entries, got %d", len(res.Entries))
	}
}
