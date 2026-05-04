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
