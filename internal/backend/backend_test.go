package backend

import "testing"

// A ZFlashCore and the program that talks to it are made for each other
// when the first two numbers of their versions are the same.
func TestFitOf(t *testing.T) {
	cases := []struct {
		core, client string
		want         Fit
	}{
		{"0.2.0", "0.2.0", FitOK},
		{"0.2.7", "0.2.0", FitOK},
		{"0.2.0", "0.2.3", FitOK},
		{"0.1.0", "0.2.0", FitOld},
		{"0.1.9", "0.2.0", FitOld},
		{"0.3.0", "0.2.0", FitNew},
		{"1.0.0", "0.9.0", FitNew},
		{"0.9.0", "1.0.0", FitOld},
		{"0.10.0", "0.9.0", FitNew},
		{"0.2", "0.2.1", FitOK},
		{"0.2.0-rc1", "0.2.0", FitOK},
		// A build without a version, as a development build, is not judged.
		{"", "0.2.0", FitUnknown},
		{"c78f54cd", "0.2.0", FitUnknown},
		{"0.2.0", "", FitUnknown},
	}
	for _, c := range cases {
		if got := FitOf(c.core, c.client); got != c.want {
			t.Errorf("FitOf(%q, %q) = %q, want %q", c.core, c.client, got, c.want)
		}
	}
	for version, want := range map[string]string{"0.2.1": "0.2", "0.2": "0.2", "1.10.3": "1.10", "0.2-dev": "0.2", "2": "", "": "", "a.b.c": ""} {
		if got := Line(version); got != want {
			t.Errorf("Line(%q) = %q, want %q", version, got, want)
		}
	}
}
