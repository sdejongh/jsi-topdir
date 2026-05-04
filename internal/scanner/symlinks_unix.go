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
