package vers

import "testing"

func TestLine(t *testing.T) {
	for version, want := range map[string]string{
		"0.2.1": "0.2", "0.2": "0.2", "1.10.3": "1.10", "0.2-dev": "0.2", "0.2.0-rc1": "0.2", "v0.3.4": "0.3",
		"2": "", "": "", "a.b.c": "", "c78f54cd": "", "0.x": "",
	} {
		if got := Line(version); got != want {
			t.Errorf("Line(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.2.0", 0}, {"0.2.1", "0.2.0", 1}, {"0.2.0", "0.2.1", -1},
		{"0.10.0", "0.9.9", 1}, {"1.0.0", "0.99.99", 1}, {"0.2", "0.2.0", 0},
		{"0.2.0-rc1", "0.2.0", 0}, {"v0.3.0", "0.2.9", 1}, {"", "0.0.1", -1},
	}
	for _, c := range cases {
		got := Compare(c.a, c.b)
		if (got < 0) != (c.want < 0) || (got > 0) != (c.want > 0) {
			t.Errorf("Compare(%q, %q) = %d, want the sign of %d", c.a, c.b, got, c.want)
		}
	}
}
