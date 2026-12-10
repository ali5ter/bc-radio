// Package config reads bc-radio's user configuration: the config file
// ($XDG_CONFIG_HOME/bc-radio/config) and theme definition files
// ($XDG_CONFIG_HOME/bc-radio/themes/<name>). Both are btop-flavoured
// `key = value` lines with whole-line # comments — a deliberately small
// hand-rolled format (issues #22/#23): no configuration dependency, and
// an explicit -theme can be persisted back without eating the user's
// comments.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// The names inside bc-radio's config directory: the config file, the
// pre-config-file theme preference (issue #7 — still read as a fallback,
// never written), and the user theme definitions' subdirectory.
const (
	FileName        = "config"
	LegacyThemeFile = "theme"
	ThemesDirName   = "themes"
)

// Dir returns bc-radio's config directory: $XDG_CONFIG_HOME/bc-radio, or
// $HOME/.config/bc-radio when the XDG variable is unset.
func Dir() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve the config directory: %w (set $XDG_CONFIG_HOME or $HOME)", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "bc-radio"), nil
}

// Path returns the config file's path: Dir()/config.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName), nil
}

// LegacyThemePath returns the path of the pre-config-file theme
// preference, kept for upgrades: a launch with no config file still
// honours it.
func LegacyThemePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, LegacyThemeFile), nil
}

// ThemesPath returns the directory of user theme definition files.
func ThemesPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ThemesDirName), nil
}
