package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// File is the parsed config file. Every key is optional, so the fields
// are pointers: nil means "not set", which lets the CLI layer flags over
// config and config over defaults without mistaking an absent key for a
// zero value. The secrets the -session and -identity flags carry are
// deliberately not keys (Alister's 2026-12-10 call): a config file is
// the kind of thing that gets backed up and shared, a cookie is not.
type File struct {
	Username  *string
	Theme     *string
	Volume    *float64
	Crossfade *time.Duration
	PageTTL   *time.Duration
	CacheDir  *string
}

// configKeys are the known keys, for the unknown-key error's hint.
var configKeys = []string{"username", "theme", "volume", "crossfade", "page_ttl", "cache_dir"}

// Load reads and validates the config file at path. A missing file is
// not an error — it is an empty File, so the flags and the defaults
// rule alone. A file that exists must be right: an unparseable line, an
// unknown key or an out-of-range value fails with the line number in
// the error, because a silently half-ignored config is a config that
// lies. Values are range-checked here with the same limits the flags
// enforce, so a bad config fails before the audio engine does.
func Load(path string) (File, error) {
	var f File
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, fmt.Errorf("read %s: %w", path, err)
	}
	entries, err := parse(data)
	if err != nil {
		return f, fmt.Errorf("%s: %w", path, err)
	}
	for _, e := range entries {
		where := fmt.Sprintf("%s: line %d", path, e.line)
		switch e.key {
		case "username":
			if e.value == "" {
				return f, fmt.Errorf("%s: username must not be empty", where)
			}
			v := e.value
			f.Username = &v
		case "theme":
			if e.value == "" {
				return f, fmt.Errorf("%s: theme must not be empty", where)
			}
			v := e.value
			f.Theme = &v
		case "volume":
			v, err := strconv.ParseFloat(e.value, 64)
			if err != nil || v < 0 || v > 1 {
				return f, fmt.Errorf("%s: volume must be a number from 0 to 1 (got %q)", where, e.value)
			}
			f.Volume = &v
		case "crossfade":
			v, err := time.ParseDuration(e.value)
			if err != nil || v < 0 {
				return f, fmt.Errorf("%s: crossfade must be a non-negative duration like 3s (got %q)", where, e.value)
			}
			f.Crossfade = &v
		case "page_ttl":
			v, err := time.ParseDuration(e.value)
			if err != nil || v <= 0 {
				return f, fmt.Errorf("%s: page_ttl must be a positive duration like 24h (got %q)", where, e.value)
			}
			f.PageTTL = &v
		case "cache_dir":
			if e.value == "" {
				return f, fmt.Errorf("%s: cache_dir must not be empty", where)
			}
			v := e.value
			f.CacheDir = &v
		default:
			return f, fmt.Errorf("%s: unknown key %q (known keys: %s)", where, e.key, strings.Join(configKeys, ", "))
		}
	}
	return f, nil
}

// SetThemeLine rewrites only the theme key of the config file, keeping
// every other line — comments included — exactly as it was, so an
// explicit -theme is remembered without eating the user's annotations.
// A missing file is created holding just the theme line; a file without
// one has it appended. The file always ends in exactly one newline.
func SetThemeLine(path, theme string) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	var out []string
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") {
			if k, _, ok := strings.Cut(trimmed, "="); ok && strings.TrimSpace(k) == "theme" {
				out = append(out, "theme = "+theme)
				found = true
				continue
			}
		}
		out = append(out, line)
	}
	// Drop trailing blank lines before appending (or before the final
	// newline), so repeated rewrites cannot grow the file.
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	if !found {
		out = append(out, "theme = "+theme)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create the config directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
