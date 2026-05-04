// Package output renders a scanner.Result as a tabular CLI output.
package output

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/fatih/color"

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
	red := color.New(color.FgRed).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	for _, e := range entries {
		size, items, suffix := formatEntry(e, opts)
		path := displayPath(e.Path, opts)
		line := fmt.Sprintf("%s\t%s\t%d\t%s%s\t", size, items, e.Depth, path, suffix)
		switch e.Status {
		case scanner.StatusDenied:
			fmt.Fprintln(tw, red(line))
		case scanner.StatusPartial:
			fmt.Fprintln(tw, yellow(line))
		default:
			fmt.Fprintln(tw, line)
		}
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
