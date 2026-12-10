package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A valid nine-key theme body, for the custom-theme tests.
const nineKeyTheme = `# a test theme
accent = #e8a15c
visual = #58b3a2
dim = #6e6a61
warn = #c29336
bad = #d9705f
transient_bg = #2b2620
highlight = #3a332a
spectrum_low = #3d6fb4
spectrum_high = #c96f3d
`

// saveFlags snapshots the flag variables and their Changed bits that
// resolveConfig touches and returns the restore function: rootCmd is
// package-level and shared across tests, so every test must leave it as
// it found it.
func saveFlags(t *testing.T) func() {
	t.Helper()
	f := rootCmd.Flags()
	names := []string{"username", "theme", "volume", "crossfade", "page-ttl", "cache-dir"}
	changed := make(map[string]bool, len(names))
	for _, n := range names {
		changed[n] = f.Lookup(n).Changed
	}
	u, th, v, cf, ttl, cd := flagUsername, flagTheme, flagVolume, flagCrossfade, flagPageTTL, flagCacheDir
	return func() {
		for _, n := range names {
			f.Lookup(n).Changed = changed[n]
		}
		flagUsername, flagTheme, flagVolume, flagCrossfade, flagPageTTL, flagCacheDir = u, th, v, cf, ttl, cd
	}
}

// writeConfig places a config file in a fresh XDG root and points the
// environment at it.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "bc-radio", "config")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The precedence: an explicit -theme beats the config file's theme,
// which beats the legacy preference, which beats the auto default. A
// custom name passes through unvalidated — resolveTheme does the
// builtin-or-file check.
func TestPickThemePrecedence(t *testing.T) {
	cfg := func(s string) *string { return &s }
	for _, tc := range []struct {
		name     string
		explicit bool
		flag     string
		cfgTheme *string
		legacy   string
		want     string
	}{
		{"explicit beats config and legacy", true, "mono", cfg("dark"), "light", "mono"},
		{"explicit custom name passes through", true, "nord", nil, "", "nord"},
		{"explicit auto beats legacy mono", true, "auto", nil, "mono", "auto"},
		{"config beats legacy", false, "auto", cfg("nord"), "mono", "nord"},
		{"legacy when no flag or config", false, "auto", nil, "mono", "mono"},
		{"default auto when nothing", false, "auto", nil, "", "auto"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickTheme(tc.explicit, tc.flag, tc.cfgTheme, tc.legacy); got != tc.want {
				t.Errorf("pickTheme = %q; want %q", got, tc.want)
			}
		})
	}
}

// The legacy preference file (issue #7): a readable builtin name (with
// surrounding whitespace) is the preference; absent, empty or untrusted
// content is "no preference". Custom names are not legacy material —
// the old file predates them.
func TestReadLegacyThemePref(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "theme")

	if got := readLegacyThemePref(path); got != "" {
		t.Errorf("absent file reads %q; want no preference", got)
	}

	for _, tc := range []struct {
		content string
		want    string
	}{
		{"mono\n", "mono"},
		{"  light\n", "light"}, // surrounding whitespace is ignored
		{"dark", "dark"},       // no trailing newline is fine
		{"neon\n", ""},         // a name the flag would reject
		{"", ""},               // empty file
		{"\n\n", ""},           // whitespace only
	} {
		if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := readLegacyThemePref(path); got != tc.want {
			t.Errorf("readLegacyThemePref(%q) = %q; want %q", tc.content, got, tc.want)
		}
	}
}

// The config file layers under the flags: every key the user did not
// pass becomes the flag's value; a passed flag wins (issue #23).
func TestResolveConfig(t *testing.T) {
	writeConfig(t, "username = cfguser\ntheme = mono\nvolume = 0.25\ncrossfade = 4s\npage_ttl = 6h\ncache_dir = /tmp/cfg-cache\n")

	restore := saveFlags(t)
	defer restore()

	if _, err := resolveConfig(); err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if flagUsername != "cfguser" || flagTheme != "mono" || flagVolume != 0.25 ||
		flagCrossfade != 4*time.Second || flagPageTTL != 6*time.Hour || flagCacheDir != "/tmp/cfg-cache" {
		t.Fatalf("config did not layer in: username=%q theme=%q volume=%g crossfade=%s pageTTL=%s cacheDir=%q",
			flagUsername, flagTheme, flagVolume, flagCrossfade, flagPageTTL, flagCacheDir)
	}

	// A flag the user passed beats the file; the unpassed keys still layer.
	restore()
	restore = saveFlags(t)
	if err := rootCmd.Flags().Set("username", "flaguser"); err != nil {
		t.Fatal(err)
	}
	if err := rootCmd.Flags().Set("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveConfig(); err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if flagUsername != "flaguser" || flagTheme != "dark" {
		t.Errorf("passed flags lost: username=%q theme=%q; want flaguser/dark", flagUsername, flagTheme)
	}
	if flagVolume != 0.25 {
		t.Errorf("unpassed volume = %g; want the config's 0.25", flagVolume)
	}
}

// A config that exists but does not parse fails the launch — a silently
// half-ignored config is a config that lies.
func TestResolveConfigMalformed(t *testing.T) {
	writeConfig(t, "username = x\ncolour = red\n")
	restore := saveFlags(t)
	defer restore()

	if _, err := resolveConfig(); err == nil {
		t.Fatal("resolveConfig = nil error; want the unknown-key failure")
	}
}

// resolveTheme: builtin kinds need no colours; a custom name loads its
// file — strictly fatal when explicit, a fall back to auto with a notice
// when remembered (issues #22/#23).
func TestResolveTheme(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	themes := filepath.Join(dir, "bc-radio", "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themes, "warm"), []byte(nineKeyTheme), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("explicit builtin", func(t *testing.T) {
		o := options{theme: "mono"}
		if err := o.resolveTheme(true, nil); err != nil {
			t.Fatalf("resolveTheme: %v", err)
		}
		if o.theme != "mono" || o.themeColors != nil || !o.themeExplicit {
			t.Errorf("got theme=%q colors=%v explicit=%v; want mono/nil/true", o.theme, o.themeColors, o.themeExplicit)
		}
	})

	t.Run("explicit custom loads the file", func(t *testing.T) {
		o := options{theme: "warm"}
		if err := o.resolveTheme(true, nil); err != nil {
			t.Fatalf("resolveTheme: %v", err)
		}
		if o.theme != "warm" || o.themeColors == nil {
			t.Fatalf("got theme=%q colors=%v; want warm with colours", o.theme, o.themeColors)
		}
		if o.themeColors.Accent != "#e8a15c" || o.themeColors.SpectrumHigh != "#c96f3d" {
			t.Errorf("colours = %+v; want the file's", o.themeColors)
		}
	})

	t.Run("explicit custom missing is fatal", func(t *testing.T) {
		o := options{theme: "nope"}
		if err := o.resolveTheme(true, nil); err == nil {
			t.Fatal("resolveTheme = nil; want the failure for a name that is neither builtin nor a file")
		}
	})

	t.Run("remembered custom missing falls back to auto", func(t *testing.T) {
		gone := "gone"
		o := options{theme: "auto"}
		if err := o.resolveTheme(false, &gone); err != nil {
			t.Fatalf("resolveTheme = %v; want the silent fallback", err)
		}
		if o.theme != "auto" || o.themeColors != nil {
			t.Errorf("got theme=%q colors=%v; want auto/nil", o.theme, o.themeColors)
		}
	})

	t.Run("legacy preference is honoured", func(t *testing.T) {
		legacy := filepath.Join(dir, "bc-radio", "theme")
		if err := os.WriteFile(legacy, []byte("light\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(legacy)
		o := options{theme: "auto"}
		if err := o.resolveTheme(false, nil); err != nil {
			t.Fatalf("resolveTheme: %v", err)
		}
		if o.theme != "light" {
			t.Errorf("theme = %q; want the legacy light", o.theme)
		}
	})
}

// rememberTheme rewrites the config file's theme line for an explicit
// choice — keeping comments and other keys — and leaves the filesystem
// untouched for an unflagged launch.
func TestRememberTheme(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "bc-radio", "config")

	o := options{username: "x", theme: "mono", themeExplicit: true}
	o.rememberTheme()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the config file was not written: %v", err)
	}
	if string(data) != "theme = mono\n" {
		t.Errorf("created file = %q; want \"theme = mono\\n\"", data)
	}

	// An existing config keeps its comments and its other keys.
	body := "# keep me\nusername = ali5ter\ntheme = mono\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	o = options{username: "x", theme: "nord", themeExplicit: true}
	o.rememberTheme()
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# keep me\nusername = ali5ter\ntheme = nord\n"; string(data) != want {
		t.Errorf("rewritten file = %q; want %q", data, want)
	}

	// Unflagged launch: no write, no file.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	implicit := options{username: "x", theme: "mono", themeExplicit: false}
	implicit.rememberTheme()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("an unflagged launch created the config file")
	}
}
