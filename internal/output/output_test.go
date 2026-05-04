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
