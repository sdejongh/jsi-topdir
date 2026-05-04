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
