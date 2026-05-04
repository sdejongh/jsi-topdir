# jsi-topdir Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a cross-platform CLI tool in Go that scans a directory and displays the largest sub-directories, sorted by size, with permission-aware reporting and symlink loop detection.

**Architecture:** A small set of focused Go packages — `format` (size/count formatting), `scanner` (parallel FS walk with permission/symlink handling), `output` (table rendering), `progress` (TTY spinner) — orchestrated by a thin `cmd/jsi-topdir/main.go` that parses flags via `pflag`.

**Tech Stack:**
- Go 1.22+
- `github.com/spf13/pflag` (POSIX-style CLI flags)
- `github.com/fatih/color` (cross-platform ANSI colors)
- `golang.org/x/term` (TTY detection)
- `golang.org/x/sys` (Unix `stat` for inode/device, only on `_unix.go` files)

**Spec:** [docs/superpowers/specs/2026-05-04-jsi-topdir-design.md](../specs/2026-05-04-jsi-topdir-design.md)

---

## File Structure

```
jsi-topdir/
├── go.mod
├── go.sum
├── Makefile
├── README.md
├── .gitignore
├── cmd/jsi-topdir/
│   └── main.go
├── internal/
│   ├── format/
│   │   ├── format.go           # HumanSize, HumanCount, RawSize
│   │   └── format_test.go
│   ├── scanner/
│   │   ├── scanner.go          # Scanner, Node, Status, Scan()
│   │   ├── scanner_test.go
│   │   ├── symlinks.go         # canonical id tracker (interface + impl)
│   │   ├── symlinks_unix.go    # //go:build unix
│   │   ├── symlinks_windows.go # //go:build windows
│   │   └── symlinks_test.go
│   ├── output/
│   │   ├── output.go           # Render(table, warnings)
│   │   └── output_test.go
│   └── progress/
│       ├── progress.go         # Spinner type
│       └── progress_test.go
└── docs/superpowers/
    ├── specs/2026-05-04-jsi-topdir-design.md
    └── plans/2026-05-04-jsi-topdir.md
```

---

## Task 0: Project bootstrap

**Files:**
- Create: `go.mod`, `.gitignore`, `README.md`

- [ ] **Step 0.1: Initialize git repository**

The project directory is not yet a git repo. From the project root:

```bash
git init
git config user.email "dejongh.st@gmail.com"
git config user.name "sdejongh"
```

- [ ] **Step 0.2: Create `.gitignore`**

Create `.gitignore`:

```
# Build artifacts
/dist/
/jsi-topdir
/jsi-topdir.exe

# Test artifacts
*.out
coverage.txt

# IDE
.idea/
.vscode/
*.swp
```

- [ ] **Step 0.3: Initialize Go module**

```bash
go mod init jsi-topdir
```

This creates `go.mod` with module path `jsi-topdir` (local path; can be changed later if published).

- [ ] **Step 0.4: Create minimal README**

Create `README.md`:

```markdown
# jsi-topdir

Cross-platform CLI tool to list the largest sub-directories of a given path.

## Build

```sh
go build ./cmd/jsi-topdir
```

## Usage

```sh
jsi-topdir [PATH] [--top N] [--depth N] [--follow-symlinks] [--absolute] [--bytes] [--color WHEN] [--quiet]
```

See `jsi-topdir --help` for full options.
```

- [ ] **Step 0.5: Verify Go build works on empty module**

```bash
go build ./...
```

Expected: no error (no source files yet, but module is valid).

- [ ] **Step 0.6: Commit bootstrap**

```bash
git add .gitignore go.mod README.md docs/
git commit -m "chore: bootstrap project skeleton"
```

---

## Task 1: format package — human-readable sizes and counts

**Files:**
- Create: `internal/format/format.go`
- Create: `internal/format/format_test.go`

This package is pure (no I/O, no FS), perfect for strict TDD.

- [ ] **Step 1.1: Write failing tests for `HumanSize`**

Create `internal/format/format_test.go`:

```go
package format

import "testing"

func TestHumanSize(t *testing.T) {
	cases := []struct {
		name string
		in   int64
		want string
	}{
		{"zero", 0, "0 B"},
		{"bytes", 512, "512 B"},
		{"just under KB", 1023, "1023 B"},
		{"exact KB", 1024, "1.0 KB"},
		{"KB with decimal", 1536, "1.5 KB"},
		{"MB", 1024 * 1024 * 5, "5.0 MB"},
		{"MB decimal", 1024*1024*5 + 512*1024, "5.5 MB"},
		{"GB", 1024 * 1024 * 1024 * 12, "12.0 GB"},
		{"TB", 1024 * 1024 * 1024 * 1024 * 3, "3.0 TB"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := HumanSize(c.in)
			if got != c.want {
				t.Errorf("HumanSize(%d) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
```

- [ ] **Step 1.2: Run tests to confirm they fail**

```bash
go test ./internal/format/...
```

Expected: build error or test failure (`HumanSize` not defined).

- [ ] **Step 1.3: Implement `HumanSize`**

Create `internal/format/format.go`:

```go
// Package format converts numeric values to compact human-readable strings.
package format

import "fmt"

const kib = 1024

// HumanSize formats a byte count using base-1024 units (B, KB, MB, GB, TB).
// Values < 1024 are rendered as integers; larger values use one decimal place.
func HumanSize(n int64) string {
	if n < kib {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n) / kib
	i := 0
	for v >= kib && i < len(units)-1 {
		v /= kib
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
```

- [ ] **Step 1.4: Run tests to confirm they pass**

```bash
go test ./internal/format/... -v
```

Expected: all `TestHumanSize/*` PASS.

- [ ] **Step 1.5: Write failing tests for `HumanCount`**

Append to `internal/format/format_test.go`:

```go
func TestHumanCount(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{1, "1"},
		{9999, "9999"},
		{10000, "10.0k"},
		{12345, "12.3k"},
		{999999, "1000.0k"},
		{1000000, "1.0M"},
		{1500000, "1.5M"},
		{1_500_000_000, "1.5G"},
	}
	for _, c := range cases {
		got := HumanCount(c.in)
		if got != c.want {
			t.Errorf("HumanCount(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
```

- [ ] **Step 1.6: Run tests, expect failure**

```bash
go test ./internal/format/...
```

Expected: build error (`HumanCount` not defined).

- [ ] **Step 1.7: Implement `HumanCount`**

Append to `internal/format/format.go`:

```go
// HumanCount formats a count compactly. Values below 10000 are shown as-is;
// larger values use k/M/G suffixes (base 1000) with one decimal place.
func HumanCount(n int64) string {
	if n < 10000 {
		return fmt.Sprintf("%d", n)
	}
	suffixes := []string{"k", "M", "G", "T"}
	v := float64(n) / 1000
	i := 0
	for v >= 1000 && i < len(suffixes)-1 {
		v /= 1000
		i++
	}
	return fmt.Sprintf("%.1f%s", v, suffixes[i])
}
```

- [ ] **Step 1.8: Run all format tests**

```bash
go test ./internal/format/... -v
```

Expected: all PASS.

- [ ] **Step 1.9: Commit**

```bash
git add internal/format/
git commit -m "feat(format): human-readable sizes and counts"
```

---

## Task 2: scanner — canonical-id tracker for symlink loop detection

**Files:**
- Create: `internal/scanner/symlinks.go`
- Create: `internal/scanner/symlinks_unix.go`
- Create: `internal/scanner/symlinks_windows.go`
- Create: `internal/scanner/symlinks_test.go`

The tracker exposes a small interface; OS-specific files compute the canonical id for a path.

- [ ] **Step 2.1: Write failing test for the tracker**

Create `internal/scanner/symlinks_test.go`:

```go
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
```

- [ ] **Step 2.2: Run tests, expect failure**

```bash
go test ./internal/scanner/...
```

Expected: build error (`newVisited` undefined).

- [ ] **Step 2.3: Implement the tracker interface and shared logic**

Create `internal/scanner/symlinks.go`:

```go
package scanner

import "sync"

// visited tracks canonical directory identifiers across goroutines.
// markVisited returns (true, nil) if the path was already seen.
type visited struct {
	mu  sync.Mutex
	ids map[canonicalID]struct{}
}

func newVisited() *visited {
	return &visited{ids: make(map[canonicalID]struct{})}
}

func (v *visited) markVisited(path string) (bool, error) {
	id, err := canonicalize(path)
	if err != nil {
		return false, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.ids[id]; ok {
		return true, nil
	}
	v.ids[id] = struct{}{}
	return false, nil
}
```

- [ ] **Step 2.4: Implement Unix `canonicalize`**

Create `internal/scanner/symlinks_unix.go`:

```go
//go:build unix

package scanner

import (
	"os"
	"syscall"
)

type canonicalID struct {
	dev uint64
	ino uint64
}

func canonicalize(path string) (canonicalID, error) {
	info, err := os.Stat(path) // follow symlinks to get target's identity
	if err != nil {
		return canonicalID{}, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return canonicalID{}, errStatUnsupported
	}
	return canonicalID{dev: uint64(st.Dev), ino: uint64(st.Ino)}, nil
}
```

- [ ] **Step 2.5: Implement Windows `canonicalize`**

Create `internal/scanner/symlinks_windows.go`:

```go
//go:build windows

package scanner

import (
	"path/filepath"
	"strings"
)

type canonicalID struct {
	path string
}

func canonicalize(path string) (canonicalID, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return canonicalID{}, err
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return canonicalID{}, err
	}
	return canonicalID{path: strings.ToLower(abs)}, nil
}
```

- [ ] **Step 2.6: Add the shared error variable**

Append to `internal/scanner/symlinks.go`:

```go
import "errors"

var errStatUnsupported = errors.New("stat syscall not supported on this platform")
```

(Merge the import block.)

- [ ] **Step 2.7: Run tests**

```bash
go test ./internal/scanner/... -v
```

Expected: all 3 tracker tests PASS (the symlink test may skip on Windows without admin — that is acceptable).

- [ ] **Step 2.8: Commit**

```bash
git add internal/scanner/symlinks*.go
git commit -m "feat(scanner): canonical-id tracker for symlink loop detection"
```

---

## Task 3: scanner — sequential FS walk with size aggregation

**Files:**
- Create: `internal/scanner/scanner.go`
- Create: `internal/scanner/scanner_test.go`

Build a clean sequential implementation first. Parallelism is added in Task 4.

- [ ] **Step 3.1: Write failing test for a basic empty-dir scan**

Create `internal/scanner/scanner_test.go`:

```go
package scanner

import (
	"os"
	"path/filepath"
	"testing"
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
```

- [ ] **Step 3.2: Run tests, expect failure**

```bash
go test ./internal/scanner/...
```

Expected: build errors (`New`, `Config`, `Scan`, `Node` undefined).

- [ ] **Step 3.3: Implement core types**

Create `internal/scanner/scanner.go`:

```go
// Package scanner walks a directory tree and aggregates per-directory size and item counts.
package scanner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Status describes the completeness of a node's measurement.
type Status int

const (
	StatusOK Status = iota
	StatusPartial
	StatusDenied
)

// Node represents a directory's aggregated metrics.
type Node struct {
	Path   string // absolute path
	Size   int64  // total bytes of regular files (recursive)
	Items  int64  // total regular file count (recursive)
	Depth  int    // 1 = direct child of Config.Root
	Status Status
}

// Warning is a non-fatal issue collected during the scan.
type Warning struct {
	Path    string
	Message string
}

// Config controls a Scanner.
type Config struct {
	Root           string
	Depth          int  // 0 = unlimited
	FollowSymlinks bool
	OnDirVisited   func() // optional callback, fires once per directory entered
}

// Result is what Scan returns.
type Result struct {
	Root     Node
	Entries  []Node
	Warnings []Warning
}

// Scanner walks Config.Root.
type Scanner struct {
	cfg     Config
	visited *visited
}

// New returns a Scanner.
func New(cfg Config) *Scanner {
	return &Scanner{cfg: cfg, visited: newVisited()}
}
```

- [ ] **Step 3.4: Implement sequential `Scan`**

Append to `internal/scanner/scanner.go`:

```go
// Scan walks the tree and returns the aggregated Result.
func (s *Scanner) Scan() (Result, error) {
	abs, err := filepath.Abs(s.cfg.Root)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		return Result{}, errors.New("root is not a directory")
	}

	res := Result{}
	rootNode, entries, warnings := s.walk(abs, 0)
	res.Root = rootNode
	res.Entries = entries
	res.Warnings = warnings

	sort.SliceStable(res.Entries, func(i, j int) bool {
		a, b := res.Entries[i], res.Entries[j]
		if a.Status == StatusDenied && b.Status != StatusDenied {
			return false
		}
		if a.Status != StatusDenied && b.Status == StatusDenied {
			return true
		}
		if a.Size != b.Size {
			return a.Size > b.Size
		}
		return a.Path < b.Path
	})
	return res, nil
}

// walk returns (this dir's aggregated node, entries to surface to user, warnings).
func (s *Scanner) walk(dir string, depth int) (Node, []Node, []Warning) {
	self := Node{Path: dir, Depth: depth, Status: StatusOK}
	var entries []Node
	var warnings []Warning

	if s.cfg.FollowSymlinks {
		seen, err := s.visited.markVisited(dir)
		if err == nil && seen {
			warnings = append(warnings, Warning{Path: dir, Message: "symlink loop detected"})
			return self, nil, warnings
		}
	}

	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			self.Status = StatusDenied
			warnings = append(warnings, Warning{Path: dir, Message: "permission denied"})
			return self, nil, warnings
		}
		warnings = append(warnings, Warning{Path: dir, Message: err.Error()})
		self.Status = StatusPartial
		return self, nil, warnings
	}

	for _, de := range dirEntries {
		path := filepath.Join(dir, de.Name())
		info, err := de.Info()
		if err != nil {
			warnings = append(warnings, Warning{Path: path, Message: err.Error()})
			self.Status = StatusPartial
			continue
		}
		mode := info.Mode()

		if mode&os.ModeSymlink != 0 {
			if !s.cfg.FollowSymlinks {
				continue // ignore symlinks entirely in default mode
			}
			target, err := os.Stat(path) // follow
			if err != nil {
				warnings = append(warnings, Warning{Path: path, Message: err.Error()})
				continue
			}
			if !target.IsDir() {
				self.Size += target.Size()
				self.Items++
				continue
			}
			// fall through into subdir handling below
			info = target
			mode = target.Mode()
		}

		if info.IsDir() {
			child, childEntries, childWarn := s.walk(path, depth+1)
			self.Size += child.Size
			self.Items += child.Items
			if child.Status == StatusPartial || child.Status == StatusDenied {
				if self.Status == StatusOK {
					self.Status = StatusPartial
				}
			}
			if depth+1 >= 1 && (s.cfg.Depth == 0 || depth+1 <= s.cfg.Depth) {
				entries = append(entries, child)
			}
			entries = append(entries, childEntries...)
			warnings = append(warnings, childWarn...)
		} else if mode.IsRegular() {
			self.Size += info.Size()
			self.Items++
		}
	}
	return self, entries, warnings
}
```

- [ ] **Step 3.5: Run tests, all should pass**

```bash
go test ./internal/scanner/... -v
```

Expected: all `TestScan_*` and tracker tests PASS.

- [ ] **Step 3.6: Add a permission-denied integration test (Unix-only)**

Append to `internal/scanner/scanner_test.go`:

```go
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
```

Add the `runtime` import to the test file's import block.

- [ ] **Step 3.7: Run full scanner test suite**

```bash
go test ./internal/scanner/... -v
```

Expected: all tests PASS (Windows skips the new one).

- [ ] **Step 3.8: Commit**

```bash
git add internal/scanner/scanner.go internal/scanner/scanner_test.go
git commit -m "feat(scanner): sequential walk with size aggregation and permission handling"
```

---

## Task 4: scanner — parallelize the walk

**Files:**
- Modify: `internal/scanner/scanner.go`

The sequential `walk` is correct; we wrap subdirectory recursion with a worker pool. The public API (`New`, `Scan`, `Result`) does not change, so existing tests act as regression tests.

- [ ] **Step 4.1: Add a parallel walk that preserves semantics**

Replace the body of `Scan` and `walk` in `internal/scanner/scanner.go` with a worker-pool implementation. Keep the same `Node`/`Warning`/`Result` types.

Replace from `func (s *Scanner) Scan()` to the end of the file with:

```go
import (
	"runtime"
	"sync"
)
```

(Add `runtime` and `sync` to the imports — merge with existing import block.)

Then the new walk:

```go
type walkJob struct {
	path  string
	depth int
}

type walkOutcome struct {
	node     Node
	entries  []Node
	warnings []Warning
}

func (s *Scanner) Scan() (Result, error) {
	abs, err := filepath.Abs(s.cfg.Root)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		return Result{}, errors.New("root is not a directory")
	}

	rootOut := s.walkParallel(abs, 0)

	res := Result{
		Root:     rootOut.node,
		Entries:  rootOut.entries,
		Warnings: rootOut.warnings,
	}
	sort.SliceStable(res.Entries, func(i, j int) bool {
		a, b := res.Entries[i], res.Entries[j]
		if a.Status == StatusDenied && b.Status != StatusDenied {
			return false
		}
		if a.Status != StatusDenied && b.Status == StatusDenied {
			return true
		}
		if a.Size != b.Size {
			return a.Size > b.Size
		}
		return a.Path < b.Path
	})
	return res, nil
}

// walkParallel processes one directory; subdirectories are dispatched to a
// shared worker pool via a sync.WaitGroup. It returns this dir's aggregated
// outcome.
func (s *Scanner) walkParallel(root string, rootDepth int) walkOutcome {
	type result struct {
		parent string
		out    walkOutcome
	}

	workers := runtime.NumCPU()
	jobs := make(chan walkJob, workers*4)
	results := make(chan result, workers*4)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		go func() {
			for j := range jobs {
				out := s.processDir(j.path, j.depth, jobs, &wg)
				results <- result{parent: filepath.Dir(j.path), out: out}
			}
		}()
	}

	wg.Add(1)
	jobs <- walkJob{path: root, depth: rootDepth}

	go func() {
		wg.Wait()
		close(jobs)
		close(results)
	}()

	// First result = root.
	collected := map[string]walkOutcome{}
	for r := range results {
		collected[r.out.node.Path] = r.out
	}

	return assemble(collected, root, rootDepth, s.cfg.Depth)
}
```

(Continue in next step — split for readability.)

- [ ] **Step 4.2: Implement `processDir` (worker body) and `assemble` (post-processing)**

Append to `internal/scanner/scanner.go`:

```go
// processDir reads one directory; for each subdirectory found, it dispatches
// a new job. Returns this directory's local outcome (size of own files only;
// children's sizes are merged later in assemble).
func (s *Scanner) processDir(dir string, depth int, jobs chan<- walkJob, wg *sync.WaitGroup) walkOutcome {
	defer wg.Done()
	if s.cfg.OnDirVisited != nil {
		s.cfg.OnDirVisited()
	}
	out := walkOutcome{node: Node{Path: dir, Depth: depth, Status: StatusOK}}

	if s.cfg.FollowSymlinks {
		seen, err := s.visited.markVisited(dir)
		if err == nil && seen {
			out.warnings = append(out.warnings, Warning{Path: dir, Message: "symlink loop detected"})
			return out
		}
	}

	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			out.node.Status = StatusDenied
			out.warnings = append(out.warnings, Warning{Path: dir, Message: "permission denied"})
			return out
		}
		out.node.Status = StatusPartial
		out.warnings = append(out.warnings, Warning{Path: dir, Message: err.Error()})
		return out
	}

	for _, de := range dirEntries {
		path := filepath.Join(dir, de.Name())
		info, err := de.Info()
		if err != nil {
			out.warnings = append(out.warnings, Warning{Path: path, Message: err.Error()})
			out.node.Status = StatusPartial
			continue
		}
		mode := info.Mode()
		if mode&os.ModeSymlink != 0 {
			if !s.cfg.FollowSymlinks {
				continue
			}
			target, err := os.Stat(path)
			if err != nil {
				out.warnings = append(out.warnings, Warning{Path: path, Message: err.Error()})
				continue
			}
			if !target.IsDir() {
				out.node.Size += target.Size()
				out.node.Items++
				continue
			}
			info = target
			mode = target.Mode()
		}
		if info.IsDir() {
			wg.Add(1)
			jobs <- walkJob{path: path, depth: depth + 1}
		} else if mode.IsRegular() {
			out.node.Size += info.Size()
			out.node.Items++
		}
	}
	return out
}

// assemble walks the tree of collected outcomes (parent path → list of children
// gathered via the path → outcome map) and propagates child sizes upward.
func assemble(collected map[string]walkOutcome, root string, rootDepth, maxDepth int) walkOutcome {
	// Build parent → children map.
	children := map[string][]string{}
	for path := range collected {
		if path == root {
			continue
		}
		parent := filepath.Dir(path)
		children[parent] = append(children[parent], path)
	}

	var visit func(path string) walkOutcome
	visit = func(path string) walkOutcome {
		out := collected[path]
		var subEntries []Node
		var subWarnings []Warning
		for _, child := range children[path] {
			childOut := visit(child)
			out.node.Size += childOut.node.Size
			out.node.Items += childOut.node.Items
			if childOut.node.Status == StatusPartial || childOut.node.Status == StatusDenied {
				if out.node.Status == StatusOK {
					out.node.Status = StatusPartial
				}
			}
			cd := childOut.node.Depth
			if cd >= 1 && (maxDepth == 0 || cd <= maxDepth) {
				subEntries = append(subEntries, childOut.node)
			}
			subEntries = append(subEntries, childOut.entries...)
			subWarnings = append(subWarnings, childOut.warnings...)
		}
		out.entries = append(out.entries, subEntries...)
		out.warnings = append(out.warnings, subWarnings...)
		return out
	}
	return visit(root)
}
```

Remove the old sequential `walk` function — it is replaced by `processDir` + `assemble`.

- [ ] **Step 4.3: Run scanner tests**

```bash
go test ./internal/scanner/... -v -race
```

Expected: all tests still PASS, `-race` flag does not trigger any data race.

- [ ] **Step 4.4: Add a stress test on a larger tree**

Append to `internal/scanner/scanner_test.go`:

```go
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
```

- [ ] **Step 4.5: Run with race detector**

```bash
go test ./internal/scanner/... -v -race
```

Expected: PASS, no race.

- [ ] **Step 4.6: Commit**

```bash
git add internal/scanner/
git commit -m "feat(scanner): parallelize walk with worker pool"
```

---

## Task 5: output package — render the table and warnings

**Files:**
- Create: `internal/output/output.go`
- Create: `internal/output/output_test.go`

- [ ] **Step 5.1: Write failing tests for `Render`**

Create `internal/output/output_test.go`:

```go
package output

import (
	"bytes"
	"strings"
	"testing"

	"jsi-topdir/internal/scanner"
)

func TestRender_BasicTable(t *testing.T) {
	res := scanner.Result{
		Entries: []scanner.Node{
			{Path: "/tmp/root/a", Size: 12 * 1024 * 1024 * 1024, Items: 34521, Depth: 1, Status: scanner.StatusOK},
			{Path: "/tmp/root/b", Size: 3 * 1024 * 1024 * 1024, Items: 842, Depth: 1, Status: scanner.StatusOK},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/tmp/root", Top: 10})
	out := buf.String()
	for _, want := range []string{"SIZE", "ITEMS", "DEPTH", "PATH", "12.0 GB", "3.0 GB", "./a", "./b"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- got ---\n%s", want, out)
		}
	}
}

func TestRender_TopTruncates(t *testing.T) {
	res := scanner.Result{
		Entries: []scanner.Node{
			{Path: "/r/a", Size: 5000, Depth: 1, Status: scanner.StatusOK},
			{Path: "/r/b", Size: 4000, Depth: 1, Status: scanner.StatusOK},
			{Path: "/r/c", Size: 3000, Depth: 1, Status: scanner.StatusOK},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/r", Top: 2})
	out := buf.String()
	if !strings.Contains(out, "./a") || !strings.Contains(out, "./b") {
		t.Errorf("expected top 2 entries; got: %s", out)
	}
	if strings.Contains(out, "./c") {
		t.Errorf("expected ./c truncated; got: %s", out)
	}
}

func TestRender_TopZeroShowsAll(t *testing.T) {
	res := scanner.Result{
		Entries: []scanner.Node{
			{Path: "/r/a", Size: 5000, Depth: 1, Status: scanner.StatusOK},
			{Path: "/r/b", Size: 4000, Depth: 1, Status: scanner.StatusOK},
			{Path: "/r/c", Size: 3000, Depth: 1, Status: scanner.StatusOK},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/r", Top: 0})
	out := buf.String()
	for _, p := range []string{"./a", "./b", "./c"} {
		if !strings.Contains(out, p) {
			t.Errorf("expected %q in output, got: %s", p, out)
		}
	}
}

func TestRender_PartialStatusRendersGreaterEqualPrefix(t *testing.T) {
	res := scanner.Result{
		Entries: []scanner.Node{
			{Path: "/r/a", Size: 1024 * 1024, Items: 100, Depth: 1, Status: scanner.StatusPartial},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/r", Top: 10})
	out := buf.String()
	if !strings.Contains(out, "≥") {
		t.Errorf("expected ≥ prefix for partial status: %s", out)
	}
	if !strings.Contains(out, "(incomplete)") {
		t.Errorf("expected (incomplete) annotation: %s", out)
	}
}

func TestRender_DeniedStatusRendersQuestionMarks(t *testing.T) {
	res := scanner.Result{
		Entries: []scanner.Node{
			{Path: "/r/a", Depth: 1, Status: scanner.StatusDenied},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/r", Top: 10})
	out := buf.String()
	if !strings.Contains(out, "?") {
		t.Errorf("expected ? in output: %s", out)
	}
	if !strings.Contains(out, "[permission denied]") {
		t.Errorf("expected [permission denied] annotation: %s", out)
	}
}

func TestRender_AbsolutePaths(t *testing.T) {
	res := scanner.Result{
		Entries: []scanner.Node{
			{Path: "/tmp/root/a", Size: 1000, Depth: 1, Status: scanner.StatusOK},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/tmp/root", Top: 10, Absolute: true})
	out := buf.String()
	if !strings.Contains(out, "/tmp/root/a") {
		t.Errorf("expected absolute path: %s", out)
	}
	if strings.Contains(out, "./a") {
		t.Errorf("expected absolute, got relative: %s", out)
	}
}

func TestRender_WarningsSection(t *testing.T) {
	res := scanner.Result{
		Warnings: []scanner.Warning{
			{Path: "/r/a/b", Message: "permission denied"},
		},
	}
	var buf bytes.Buffer
	Render(&buf, res, Options{Root: "/r", Top: 10})
	out := buf.String()
	if !strings.Contains(out, "Warnings:") {
		t.Errorf("expected warnings section: %s", out)
	}
	if !strings.Contains(out, "permission denied") {
		t.Errorf("expected warning text: %s", out)
	}
}
```

- [ ] **Step 5.2: Run tests, expect failure**

```bash
go test ./internal/output/...
```

Expected: build error (`Render`, `Options` undefined).

- [ ] **Step 5.3: Implement `Render`**

Create `internal/output/output.go`:

```go
// Package output renders a scanner.Result as a tabular CLI output.
package output

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"jsi-topdir/internal/format"
	"jsi-topdir/internal/scanner"
)

// Options controls Render.
type Options struct {
	Root     string // root path used to compute relative display paths
	Top      int    // 0 = all
	Absolute bool   // print absolute paths
	RawBytes bool   // print raw byte counts instead of human-readable
}

// Render writes a table and (optional) warnings section to w.
func Render(w io.Writer, res scanner.Result, opts Options) {
	entries := res.Entries
	if opts.Top > 0 && len(entries) > opts.Top {
		entries = entries[:opts.Top]
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SIZE\tITEMS\tDEPTH\tPATH\t")
	for _, e := range entries {
		size, items, suffix := formatEntry(e, opts)
		path := displayPath(e.Path, opts)
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s%s\t\n", size, items, e.Depth, path, suffix)
	}
	tw.Flush()

	if len(res.Warnings) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Warnings:")
		for _, wn := range res.Warnings {
			fmt.Fprintf(w, "  %s: %s\n", wn.Message, displayPath(wn.Path, opts))
		}
	}
}

func formatEntry(n scanner.Node, opts Options) (size, items, suffix string) {
	switch n.Status {
	case scanner.StatusDenied:
		return "?", "?", "  [permission denied]"
	case scanner.StatusPartial:
		size = "≥ " + renderSize(n.Size, opts.RawBytes)
		items = format.HumanCount(n.Items)
		suffix = "  (incomplete)"
	default:
		size = renderSize(n.Size, opts.RawBytes)
		items = format.HumanCount(n.Items)
	}
	return size, items, suffix
}

func renderSize(n int64, raw bool) string {
	if raw {
		return fmt.Sprintf("%d", n)
	}
	return format.HumanSize(n)
}

func displayPath(p string, opts Options) string {
	if opts.Absolute {
		return p
	}
	rel, err := filepath.Rel(opts.Root, p)
	if err != nil {
		return p
	}
	if rel == "." {
		return "."
	}
	if !strings.HasPrefix(rel, "..") {
		return "." + string(filepath.Separator) + rel
	}
	return p
}
```

- [ ] **Step 5.4: Run output tests**

```bash
go test ./internal/output/... -v
```

Expected: all PASS.

- [ ] **Step 5.5: Add status-aware coloring**

Modify `internal/output/output.go` to colorize denied lines red and partial lines yellow when colors are not disabled. Add `github.com/fatih/color` to imports and wire it in `Render`:

```go
import "github.com/fatih/color"

// near the top of Render, before the loop:
red := color.New(color.FgRed).SprintFunc()
yellow := color.New(color.FgYellow).SprintFunc()

// inside the loop, replace:
//   fmt.Fprintf(tw, "%s\t%s\t%d\t%s%s\t\n", size, items, e.Depth, path, suffix)
// with:
line := fmt.Sprintf("%s\t%s\t%d\t%s%s\t", size, items, e.Depth, path, suffix)
switch e.Status {
case scanner.StatusDenied:
	fmt.Fprintln(tw, red(line))
case scanner.StatusPartial:
	fmt.Fprintln(tw, yellow(line))
default:
	fmt.Fprintln(tw, line)
}
```

Also run `go get github.com/fatih/color` if not yet pulled.

- [ ] **Step 5.6: Re-run output tests**

```bash
go test ./internal/output/... -v
```

Expected: PASS. Tests use plain string-matching, and `fatih/color` auto-disables when stdout is not a terminal (so no ANSI codes pollute the buffer).

- [ ] **Step 5.7: Commit**

```bash
git add internal/output/ go.mod go.sum
git commit -m "feat(output): tabular renderer with status-aware coloring"
```

---

## Task 6: progress package — minimal TTY spinner

**Files:**
- Create: `internal/progress/progress.go`
- Create: `internal/progress/progress_test.go`

- [ ] **Step 6.1: Write tests for the no-op behavior**

Create `internal/progress/progress_test.go`:

```go
package progress

import (
	"bytes"
	"testing"
)

func TestSpinner_DisabledWritesNothing(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, Options{Enabled: false})
	s.Increment()
	s.Increment()
	s.Stop()
	if buf.Len() != 0 {
		t.Errorf("expected no output when disabled, got %q", buf.String())
	}
}

func TestSpinner_EnabledWritesProgress(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, Options{Enabled: true})
	for i := 0; i < 5; i++ {
		s.Increment()
	}
	s.Render() // force one render
	s.Stop()
	if buf.Len() == 0 {
		t.Errorf("expected output when enabled, got empty")
	}
}
```

- [ ] **Step 6.2: Run tests, expect failure**

```bash
go test ./internal/progress/...
```

Expected: build errors.

- [ ] **Step 6.3: Implement Spinner**

Create `internal/progress/progress.go`:

```go
// Package progress provides a minimal stderr spinner for long scans.
package progress

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

type Options struct {
	Enabled bool
}

type Spinner struct {
	out     io.Writer
	enabled bool
	count   atomic.Int64
	mu      sync.Mutex
	stopped bool
}

func New(out io.Writer, opts Options) *Spinner {
	return &Spinner{out: out, enabled: opts.Enabled}
}

func (s *Spinner) Increment() {
	if !s.enabled {
		return
	}
	s.count.Add(1)
}

// Render writes one progress line; intended to be called periodically by
// callers that want a tick (typically by a timer in main).
func (s *Spinner) Render() {
	if !s.enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	fmt.Fprintf(s.out, "\rScanning... %d dirs visited", s.count.Load())
}

// Stop clears the spinner line.
func (s *Spinner) Stop() {
	if !s.enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	s.stopped = true
	fmt.Fprint(s.out, "\r\033[K") // CR + erase line
}
```

- [ ] **Step 6.4: Run tests**

```bash
go test ./internal/progress/... -v
```

Expected: PASS.

- [ ] **Step 6.5: Commit**

```bash
git add internal/progress/
git commit -m "feat(progress): minimal stderr spinner"
```

---

## Task 7: cmd/jsi-topdir — assemble the CLI

**Files:**
- Create: `cmd/jsi-topdir/main.go`

- [ ] **Step 7.1: Add CLI dependency**

```bash
go get github.com/spf13/pflag
go get golang.org/x/term
go get github.com/fatih/color
```

(`fatih/color` is wired now even though full color support is post-v1; it gives us cross-platform Windows ANSI activation. We use it via `color.NoColor` toggle.)

- [ ] **Step 7.2: Write the main entrypoint**

Create `cmd/jsi-topdir/main.go`:

```go
// Command jsi-topdir lists the largest sub-directories of a path.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/fatih/color"
	flag "github.com/spf13/pflag"
	"golang.org/x/term"

	"jsi-topdir/internal/output"
	"jsi-topdir/internal/progress"
	"jsi-topdir/internal/scanner"
)

const version = "0.1.0"

type cliFlags struct {
	top            int
	depth          int
	followSymlinks bool
	absolute       bool
	bytes          bool
	colorWhen      string
	quiet          bool
	showVersion    bool
}

func main() {
	cf, root, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if cf.showVersion {
		fmt.Println("jsi-topdir", version)
		return
	}

	configureColor(cf.colorWhen)

	info, err := os.Stat(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "%s: not a directory\n", root)
		os.Exit(2)
	}

	spinnerEnabled := !cf.quiet && term.IsTerminal(int(os.Stderr.Fd()))
	sp := progress.New(os.Stderr, progress.Options{Enabled: spinnerEnabled})

	// drive periodic spinner rendering
	stopTicker := make(chan struct{})
	if spinnerEnabled {
		go func() {
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stopTicker:
					return
				case <-ticker.C:
					sp.Render()
				}
			}
		}()
	}

	s := scanner.New(scanner.Config{
		Root:           root,
		Depth:          cf.depth,
		FollowSymlinks: cf.followSymlinks,
		OnDirVisited:   sp.Increment,
	})
	res, err := s.Scan()
	close(stopTicker)
	sp.Stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	output.Render(os.Stdout, res, output.Options{
		Root:     root,
		Top:      cf.top,
		Absolute: cf.absolute,
		RawBytes: cf.bytes,
	})
}

func parseFlags(args []string) (cliFlags, string, error) {
	var cf cliFlags
	fs := flag.NewFlagSet("jsi-topdir", flag.ContinueOnError)
	fs.IntVarP(&cf.top, "top", "n", 10, "Number of entries to display (0 = all)")
	fs.IntVarP(&cf.depth, "depth", "d", 1, "Analysis depth (0 = unlimited)")
	fs.BoolVarP(&cf.followSymlinks, "follow-symlinks", "L", false, "Follow symlinks (with loop detection)")
	fs.BoolVar(&cf.absolute, "absolute", false, "Show absolute paths")
	fs.BoolVar(&cf.bytes, "bytes", false, "Show raw byte counts")
	fs.StringVar(&cf.colorWhen, "color", "auto", "Color mode: auto, always, never")
	fs.BoolVarP(&cf.quiet, "quiet", "q", false, "Suppress progress spinner")
	fs.BoolVarP(&cf.showVersion, "version", "V", false, "Show version and exit")
	if err := fs.Parse(args); err != nil {
		return cf, "", err
	}
	root := "."
	if fs.NArg() == 1 {
		root = fs.Arg(0)
	} else if fs.NArg() > 1 {
		return cf, "", fmt.Errorf("too many arguments")
	}
	return cf, root, nil
}

func configureColor(mode string) {
	switch mode {
	case "always":
		color.NoColor = false
	case "never":
		color.NoColor = true
	case "auto":
		// fatih/color auto-detects
	}
}
```

- [ ] **Step 7.3: Build the binary**

```bash
go build ./cmd/jsi-topdir
```

Expected: produces `./jsi-topdir` (or `jsi-topdir.exe` on Windows). No errors.

- [ ] **Step 7.4: Smoke test the binary on the working tree itself**

```bash
./jsi-topdir
```

Expected: a tabular output listing the largest immediate sub-directories of the project root (e.g., `internal/`, `docs/`, `cmd/`).

- [ ] **Step 7.5: Try a few options**

```bash
./jsi-topdir . --top 3
./jsi-topdir . --depth 2 --top 0
./jsi-topdir . --absolute
./jsi-topdir /nonexistent
echo "exit=$?"
```

Expected:
- `--top 3` shows up to 3 rows.
- `--depth 2 --top 0` shows entries at depth 1 and 2.
- `--absolute` shows absolute paths.
- `/nonexistent` prints an error to stderr and exits with code 2.

- [ ] **Step 7.6: Commit**

```bash
git add cmd/jsi-topdir/main.go go.mod go.sum
git commit -m "feat(cli): wire up jsi-topdir entrypoint"
```

---

## Task 8: end-to-end smoke test

**Files:**
- Create: `cmd/jsi-topdir/main_test.go`

- [ ] **Step 8.1: Write the smoke test**

Create `cmd/jsi-topdir/main_test.go`:

```go
package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestE2E_BasicScan(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e skipped in short mode")
	}
	tmp := t.TempDir()
	for _, d := range []string{"alpha", "beta", "gamma"} {
		if err := os.MkdirAll(filepath.Join(tmp, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, "alpha", "f"), make([]byte, 1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "beta", "f"), make([]byte, 5*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(t.TempDir(), "jsi-topdir-test")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build: %v", err)
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, tmp, "--quiet", "--color", "never")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v\nstderr: %s", err, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"SIZE", "PATH", "beta", "alpha", "gamma"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- got ---\n%s", want, out)
		}
	}
	// beta must come before alpha (larger).
	if strings.Index(out, "beta") > strings.Index(out, "alpha") {
		t.Errorf("expected beta before alpha (size order):\n%s", out)
	}
}
```

- [ ] **Step 8.2: Run e2e**

```bash
go test ./cmd/jsi-topdir/... -v
```

Expected: PASS.

- [ ] **Step 8.3: Run full test suite with race detector**

```bash
go test ./... -race
```

Expected: all PASS, no race.

- [ ] **Step 8.4: Commit**

```bash
git add cmd/jsi-topdir/main_test.go
git commit -m "test(e2e): smoke test for jsi-topdir binary"
```

---

## Task 9: cross-compilation Makefile

**Files:**
- Create: `Makefile`

- [ ] **Step 9.1: Write the Makefile**

Create `Makefile`:

```makefile
BIN := jsi-topdir
DIST := dist
PKG := ./cmd/jsi-topdir

.PHONY: build test release clean

build:
	go build -o $(BIN) $(PKG)

test:
	go test ./... -race

clean:
	rm -rf $(DIST) $(BIN) $(BIN).exe

release: clean
	mkdir -p $(DIST)
	GOOS=linux   GOARCH=amd64 go build -o $(DIST)/$(BIN)-linux-amd64    $(PKG)
	GOOS=linux   GOARCH=arm64 go build -o $(DIST)/$(BIN)-linux-arm64    $(PKG)
	GOOS=darwin  GOARCH=amd64 go build -o $(DIST)/$(BIN)-darwin-amd64   $(PKG)
	GOOS=darwin  GOARCH=arm64 go build -o $(DIST)/$(BIN)-darwin-arm64   $(PKG)
	GOOS=windows GOARCH=amd64 go build -o $(DIST)/$(BIN)-windows-amd64.exe $(PKG)
```

- [ ] **Step 9.2: Test the release target**

```bash
make release
ls -la dist/
```

Expected: 5 binaries in `dist/`. Each should be non-empty.

- [ ] **Step 9.3: Sanity-check the Linux binary**

```bash
./dist/jsi-topdir-linux-amd64 . --top 5 --color never
```

Expected: working output (only if running on linux/amd64; otherwise just verify file exists and is the right kind via `file dist/...`).

- [ ] **Step 9.4: Commit**

```bash
git add Makefile
git commit -m "chore: cross-platform build via Makefile"
```

---

## Final verification

- [ ] **All tests pass with race detector:** `go test ./... -race`
- [ ] **Binary builds cleanly:** `make build`
- [ ] **All 5 release targets build:** `make release && ls dist/`
- [ ] **Manual smoke on real directories:** `./jsi-topdir ~ -n 5`, `./jsi-topdir / -n 5 --quiet` (expect permission warnings).
