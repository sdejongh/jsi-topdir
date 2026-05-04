package progress

import (
	"bytes"
	"testing"
)

func TestSpinner_DisabledWritesNothing(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, Options{Enabled: false})
	s.Increment()
	s.Increment()
	s.Stop()
	if buf.Len() != 0 {
		t.Errorf("expected no output when disabled, got %q", buf.String())
	}
}

func TestSpinner_EnabledWritesProgress(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, Options{Enabled: true})
	for i := 0; i < 5; i++ {
		s.Increment()
	}
	s.Render() // force one render
	s.Stop()
	if buf.Len() == 0 {
		t.Errorf("expected output when enabled, got empty")
	}
}
