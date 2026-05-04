package scanner

import (
	"errors"
	"sync"
)

var errStatUnsupported = errors.New("stat syscall not supported on this platform")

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
