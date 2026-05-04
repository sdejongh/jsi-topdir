// Package scanner walks a directory tree and aggregates per-directory size and item counts.
package scanner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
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
	var workersWg sync.WaitGroup

	for i := 0; i < workers; i++ {
		workersWg.Add(1)
		go func() {
			defer workersWg.Done()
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
		workersWg.Wait()
		close(results)
	}()

	// First result = root.
	collected := map[string]walkOutcome{}
	for r := range results {
		collected[r.out.node.Path] = r.out
	}

	return assemble(collected, root, rootDepth, s.cfg.Depth)
}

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
			j := walkJob{path: path, depth: depth + 1}
			select {
			case jobs <- j:
			default:
				// Job queue is full; spawn a helper goroutine to deliver the job
				// without blocking this worker. Without this, all workers can
				// simultaneously block on sending while no one is consuming
				// (deadlock on high fan-out).
				go func() { jobs <- j }()
			}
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
