package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fullTheme is a valid nine-key theme body in the file's own spelling
// (mixed case, one bare hex, comments and blank lines mixed in).
const fullTheme = `# a test theme

accent = #E8A15C
visual = #58b3a2
dim    = #6e6a61
warn = #c29336
bad = #d9705f
transient_bg = #2b2620
highlight = #3a332a
spectrum_low = 3d6fb4
spectrum_high = #C96F3D
`

// A complete file loads, with every colour normalised to lowercase
// "#rrggbb" and the fields mapped by key, not by line order.
func TestLoadThemeValid(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "warm"), []byte(fullTheme), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadTheme(dir, "warm")
	if err != nil {
		t.Fatalf("LoadTheme = %v", err)
	}
	want := ThemeColors{
		Accent: "#e8a15c", Visual: "#58b3a2", Dim: "#6e6a61", Warn: "#c29336",
		Bad: "#d9705f", TransientBg: "#2b2620", Highlight: "#3a332a",
		SpectrumLow: "#3d6fb4", SpectrumHigh: "#c96f3d",
	}
	if *c != want {
		t.Errorf("LoadTheme = %+v; want %+v", *c, want)
	}
}

// The .theme extension is the convenience fallback: the exact name
// wins when both exist.
func TestLoadThemeSuffix(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nord.theme"), []byte(fullTheme), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTheme(dir, "nord"); err != nil {
		t.Errorf("LoadTheme(nord) with nord.theme present = %v; want the suffix fallback to load it", err)
	}
	if _, err := LoadTheme(dir, "missing"); err == nil ||
		!strings.Contains(err.Error(), "missing.theme") {
		t.Errorf("LoadTheme(missing) error = %v; want it to name both candidates", err)
	}
}

// Strictness (Alister's 2026-12-10 call): a partial or broken file is
// an error naming the file, never a half-applied palette.
func TestLoadThemeErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"missing keys", strings.Replace(fullTheme, "warn = #c29336\n", "", 1), "missing warn"},
		{"unknown key", fullTheme + "background = #000000\n", `unknown key "background"`},
		{"short hex", strings.Replace(fullTheme, "dim    = #6e6a61", "dim    = #6e6", 1), "dim = \"#6e6\": not a #rrggbb colour"},
		{"not hex", strings.Replace(fullTheme, "bad = #d9705f", "bad = teal", 1), "bad = \"teal\": not a #rrggbb colour"},
		{"too long", strings.Replace(fullTheme, "visual = #58b3a2", "visual = #58b3a200", 1), "not a #rrggbb colour"},
		{"no equals", "accent\n", "line 1: expected key = value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "broken")
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := LoadTheme(dir, "broken")
			if err == nil {
				t.Fatalf("LoadTheme = nil error; want %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("LoadTheme error = %q; want it to carry %q", err, tc.want)
			}
			if !strings.Contains(err.Error(), path) && tc.name != "no equals" {
				t.Errorf("LoadTheme error = %q; want it to name the file", err)
			}
		})
	}
}

// normalizeHex: the '#' is optional, the digits are case-insensitive,
// and everything else is rejected.
func TestNormalizeHex(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"#AABBCC", "#aabbcc"},
		{"aabbcc", "#aabbcc"},
		{"#000000", "#000000"},
		{"#fff", ""},
		{"ffffff00", ""},
		{"#gggggg", ""},
		{"", ""},
		{"#12345g", ""},
	} {
		got, err := normalizeHex(tc.in)
		if tc.want == "" {
			if err == nil {
				t.Errorf("normalizeHex(%q) = %q, nil; want an error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeHex(%q) = %v; want %q", tc.in, err, tc.want)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeHex(%q) = %q; want %q", tc.in, got, tc.want)
		}
	}
}
