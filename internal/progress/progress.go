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
