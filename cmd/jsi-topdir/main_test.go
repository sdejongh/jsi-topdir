package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestE2E_BasicScan(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e skipped in short mode")
	}
	tmp := t.TempDir()
	for _, d := range []string{"alpha", "beta", "gamma"} {
		if err := os.MkdirAll(filepath.Join(tmp, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, "alpha", "f"), make([]byte, 1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "beta", "f"), make([]byte, 5*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(t.TempDir(), "jsi-topdir-test")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build: %v", err)
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, tmp, "--quiet", "--color", "never")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v\nstderr: %s", err, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"SIZE", "PATH", "beta", "alpha", "gamma"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- got ---\n%s", want, out)
		}
	}
	// beta must come before alpha (larger).
	if strings.Index(out, "beta") > strings.Index(out, "alpha") {
		t.Errorf("expected beta before alpha (size order):\n%s", out)
	}
}
