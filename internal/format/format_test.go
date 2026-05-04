package format

import "testing"

func TestHumanSize(t *testing.T) {
	cases := []struct {
		name string
		in   int64
		want string
	}{
		{"zero", 0, "0 B"},
		{"bytes", 512, "512 B"},
		{"just under KB", 1023, "1023 B"},
		{"exact KB", 1024, "1.0 KB"},
		{"KB with decimal", 1536, "1.5 KB"},
		{"MB", 1024 * 1024 * 5, "5.0 MB"},
		{"MB decimal", 1024*1024*5 + 512*1024, "5.5 MB"},
		{"GB", 1024 * 1024 * 1024 * 12, "12.0 GB"},
		{"TB", 1024 * 1024 * 1024 * 1024 * 3, "3.0 TB"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := HumanSize(c.in)
			if got != c.want {
				t.Errorf("HumanSize(%d) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestHumanCount(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{1, "1"},
		{9999, "9999"},
		{10000, "10.0k"},
		{12345, "12.3k"},
		{999999, "1000.0k"},
		{1000000, "1.0M"},
		{1500000, "1.5M"},
		{1_500_000_000, "1.5G"},
	}
	for _, c := range cases {
		got := HumanCount(c.in)
		if got != c.want {
			t.Errorf("HumanCount(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
