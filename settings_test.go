package main

import "testing"

// The settings of an app that keeps none are the defaults, and so is what a
// file from before a setting existed does not say.
func TestReadSettings(t *testing.T) {
	cases := []struct {
		name, data string
		want       settings
	}{
		{"from before the setting", `{"theme": "dark"}`, settings{Theme: ThemeDark, CheckUpdates: true}},
		{"turned off", `{"theme": "light", "checkUpdates": false}`, settings{Theme: ThemeLight, CheckUpdates: false}},
		{"turned on", `{"theme": "auto", "checkUpdates": true}`, settings{Theme: ThemeAuto, CheckUpdates: true}},
		{"agreed to the disclaimer", `{"theme": "auto", "agreed": true}`, settings{Theme: ThemeAuto, CheckUpdates: true, Agreed: true}},
		{"a theme there is not", `{"theme": "sepia", "checkUpdates": false}`, settings{Theme: ThemeAuto, CheckUpdates: false}},
		{"empty", `{}`, defaultSettings},
		{"not JSON", `theme=dark`, defaultSettings},
		{"cut short", `{"checkUpdates": false, "theme": "da`, defaultSettings},
	}
	for _, c := range cases {
		if got := readSettings([]byte(c.data)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if !defaultSettings.CheckUpdates || defaultSettings.Agreed || defaultSettings.Theme != ThemeAuto {
		t.Errorf("defaults: %+v", defaultSettings)
	}
}
