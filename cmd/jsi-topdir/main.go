// Command jsi-topdir lists the largest sub-directories of a path.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fatih/color"
	flag "github.com/spf13/pflag"
	"golang.org/x/term"

	"jsi-topdir/internal/output"
	"jsi-topdir/internal/progress"
	"jsi-topdir/internal/scanner"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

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

	// Resolve to absolute path so output.displayPath can compute relative paths
	// against the same canonical root the scanner produces in node.Path.
	absRoot, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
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
		Root:           absRoot,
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
		Root:     absRoot,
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
