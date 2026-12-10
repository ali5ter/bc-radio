package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ThemeColors is one user theme definition: the interface scheme's nine
// semantic colours as normalised "#rrggbb" hex strings. The tui turns
// them into its palette; a theme file that does not define exactly these
// nine is rejected (issue #22's strictness call): a half-applied palette
// that quietly mixes user colours with builtin defaults is a surprise
// nobody asked for.
type ThemeColors struct {
	Accent       string // current track, selection: what the user is acting on
	Visual       string // the visualizer: the cool counterweight
	Dim          string // hints, meta, quiet structure
	Warn         string // a near-success: a gap to glance at, not an alarm
	Bad          string // a hard failure: the alarm
	TransientBg  string // the quiet background a brief status hint sits on
	Highlight    string // the library's selected-row bar
	SpectrumLow  string // the bass end of the band gradient
	SpectrumHigh string // the treble end
}

// themeKeys are the nine file keys, in ThemeColors field order —
// LoadTheme assembles the struct positionally from this list.
var themeKeys = []string{"accent", "visual", "dim", "warn", "bad", "transient_bg", "highlight", "spectrum_low", "spectrum_high"}

// LoadTheme reads the theme definition <name> from dir — the exact file
// name first, then <name>.theme as a convenience, so a repo example can
// keep its extension. A missing file, an unparseable line, an unknown
// key, a missing key or a malformed colour is an error naming the file
// and line; the caller decides whether that is fatal (an explicit
// -theme) or a fall back to auto with a notice (a remembered name).
func LoadTheme(dir, name string) (*ThemeColors, error) {
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err != nil {
		alt := path + ".theme"
		if _, err2 := os.Stat(alt); err2 != nil {
			return nil, fmt.Errorf("no theme file %q in %s (looked for %s and %s.theme)", name, dir, name, name)
		}
		path = alt
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	entries, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	got := make(map[string]string, len(themeKeys))
	for _, e := range entries {
		if !slices.Contains(themeKeys, e.key) {
			return nil, fmt.Errorf("%s: line %d: unknown key %q (a theme defines %s)", path, e.line, e.key, strings.Join(themeKeys, ", "))
		}
		got[e.key] = e.value
	}
	var missing []string
	for _, k := range themeKeys {
		if _, ok := got[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s: missing %s (a theme defines all nine keys)", path, strings.Join(missing, ", "))
	}
	vals := make([]string, 0, len(themeKeys))
	for _, k := range themeKeys {
		v, err := normalizeHex(got[k])
		if err != nil {
			return nil, fmt.Errorf("%s: %s = %q: %w", path, k, got[k], err)
		}
		vals = append(vals, v)
	}
	return &ThemeColors{
		Accent: vals[0], Visual: vals[1], Dim: vals[2], Warn: vals[3], Bad: vals[4],
		TransientBg: vals[5], Highlight: vals[6], SpectrumLow: vals[7], SpectrumHigh: vals[8],
	}, nil
}

// normalizeHex validates a colour and normalises it to "#rrggbb": the
// leading '#' is optional and the digits are case-insensitive. Three-digit
// shorthand is deliberately not accepted — one spelling, no surprises.
func normalizeHex(v string) (string, error) {
	s := strings.TrimPrefix(v, "#")
	if len(s) != 6 {
		return "", fmt.Errorf("not a #rrggbb colour")
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return "", fmt.Errorf("not a #rrggbb colour")
		}
	}
	return "#" + strings.ToLower(s), nil
}
