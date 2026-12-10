package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/ali5ter/bc-radio/internal/config"
	"github.com/ali5ter/bc-radio/internal/tui"
)

// describeConfigPath names the config file in error messages, falling
// back to the conventional spelling when even the directory cannot be
// resolved.
func describeConfigPath() string {
	if p, err := config.Path(); err == nil {
		return p
	}
	return "~/.config/bc-radio/config"
}

// resolveConfig loads the config file and layers it under the flags:
// every flag the user did not pass takes the file's value when it has
// one. Precedence: flag > config > default (issue #23). A missing file
// is the normal state; a file that exists but does not parse fails the
// launch with the line number — a silently half-ignored config is a
// config that lies. A config directory that cannot even be resolved is
// not fatal: the flags still rule (rememberTheme reports it if it ever
// needs the path).
func resolveConfig() (config.File, error) {
	path, err := config.Path()
	if err != nil {
		return config.File{}, nil
	}
	cfg, err := config.Load(path)
	if err != nil {
		return config.File{}, err
	}
	f := flags
	if cfg.Username != nil && !f.Changed("username") {
		flagUsername = *cfg.Username
	}
	if cfg.Theme != nil && !f.Changed("theme") {
		flagTheme = *cfg.Theme
	}
	if cfg.Volume != nil && !f.Changed("volume") {
		flagVolume = *cfg.Volume
	}
	if cfg.Crossfade != nil && !f.Changed("crossfade") {
		flagCrossfade = *cfg.Crossfade
	}
	if cfg.PageTTL != nil && !f.Changed("page-ttl") {
		flagPageTTL = *cfg.PageTTL
	}
	if cfg.CacheDir != nil && !f.Changed("cache-dir") {
		flagCacheDir = *cfg.CacheDir
	}
	return cfg, nil
}

// readLegacyThemePref reads the pre-config-file theme preference (issue
// #7) — the one-line file bc-radio stopped writing in v1.10.0. Its only
// remaining reader is migrateLegacyTheme: the value folds into the
// config file once, and the file is removed. The zero value — "",
// meaning "no preference" — covers every way the file can be absent or
// untrusted: a missing or unreadable file, and one holding a name the
// -theme flag would not accept.
func readLegacyThemePref(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	theme := strings.TrimSpace(string(data))
	if err := tui.ValidateTheme(theme); err != nil {
		return ""
	}
	return theme
}

// pickTheme applies the theme-name precedence: an explicit -theme beats
// the config file's theme, which beats the auto default. Validation is
// resolveTheme's job — a name is either a builtin kind or a theme file.
func pickTheme(explicit bool, flagValue string, cfgTheme *string) string {
	switch {
	case explicit:
		return flagValue
	case cfgTheme != nil:
		return *cfgTheme
	default:
		return "auto"
	}
}

// migrateLegacyTheme folds the pre-config-file theme preference (issue
// #7) into the config file, the first launch after an upgrade that sees
// both worlds: with no theme key in the config the remembered value
// moves there and governs this launch too; either way the one-line file
// — our own legacy artefact, read but never written since v1.10.0 — is
// removed, so the fallback reader has nothing left to find and the
// precedence stays flag > config > auto. Failures are quiet by design:
// the worst case is the preference reading from the legacy file again
// on a later launch.
func migrateLegacyTheme(cfgTheme *string) *string {
	legacyPath, err := config.LegacyThemePath()
	if err != nil {
		return cfgTheme
	}
	legacy := readLegacyThemePref(legacyPath)
	if legacy == "" {
		// Absent, unreadable, or holding a name the flag would reject:
		// nothing to fold, and a stray untrusted file can only mislead a
		// future read, so it goes too.
		_ = os.Remove(legacyPath)
		return cfgTheme
	}
	if cfgTheme == nil {
		if path, err := config.Path(); err == nil {
			_ = config.SetThemeLine(path, legacy)
		}
		folded := legacy
		cfgTheme = &folded
	}
	_ = os.Remove(legacyPath)
	return cfgTheme
}

// resolveTheme works out the theme this launch runs with and loads its
// colours when it is a user theme file: an explicit -theme, else the
// config file's theme (the legacy one-line file was folded into the
// config by migrateLegacyTheme before this runs), else auto (issues
// #7/#22/#23). A builtin kind needs no colours. A custom name is loaded
// strictly: an explicit name that fails fails the launch (you asked for
// it, and a silently substituted palette is a lie), while a remembered
// one falls back to auto with a one-line stderr notice — a preference
// is a convenience, not a contract.
func (o *options) resolveTheme(explicit bool, cfgTheme *string) error {
	o.themeExplicit = explicit

	name := pickTheme(explicit, o.theme, cfgTheme)

	if tui.ValidateTheme(name) == nil {
		o.theme = name
		o.themeColors = nil
		return nil
	}
	colors, err := loadCustomTheme(name)
	if err != nil {
		if explicit {
			return err
		}
		fmt.Fprintf(os.Stderr, "bc-radio: theme %q is not usable (%v); running with auto\n", name, err)
		o.theme = "auto"
		o.themeColors = nil
		return nil
	}
	o.theme = name
	o.themeColors = colors
	return nil
}

// loadCustomTheme reads the user theme definition <name> from the
// themes directory and converts it to the tui's palette carrier.
func loadCustomTheme(name string) (*tui.CustomTheme, error) {
	dir, err := config.ThemesPath()
	if err != nil {
		return nil, err
	}
	c, err := config.LoadTheme(dir, name)
	if err != nil {
		return nil, err
	}
	return &tui.CustomTheme{
		Accent: c.Accent, Visual: c.Visual, Dim: c.Dim, Warn: c.Warn, Bad: c.Bad,
		TransientBg: c.TransientBg, Highlight: c.Highlight,
		SpectrumLow: c.SpectrumLow, SpectrumHigh: c.SpectrumHigh,
	}, nil
}

// rememberTheme rewrites the config file's theme line after an explicit
// -theme choice — keeping every other line, comments included — so the
// next unflagged launch keeps it (issue #7, moved into the config file
// by #23; the legacy one-line file is read but never written). A
// failure is a one-line notice on stderr — the choice still applies to
// this run; persistence never fails a launch.
func (o options) rememberTheme() {
	if !o.themeExplicit {
		return
	}
	path, err := config.Path()
	if err == nil {
		err = config.SetThemeLine(path, o.theme)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "bc-radio: could not remember the theme: %v (pass -theme on each launch)\n", err)
	}
}
