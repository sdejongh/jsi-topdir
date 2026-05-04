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
