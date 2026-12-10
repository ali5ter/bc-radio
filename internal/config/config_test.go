package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A missing file is an empty File, not an error: no config is the normal
// state and the flags rule alone.
func TestLoadMissingFile(t *testing.T) {
	f, err := Load(filepath.Join(t.TempDir(), "config"))
	if err != nil {
		t.Fatalf("Load of a missing file = %v; want the empty File", err)
	}
	if f.Username != nil || f.Theme != nil || f.Volume != nil || f.Crossfade != nil || f.PageTTL != nil || f.CacheDir != nil {
		t.Errorf("Load of a missing file = %+v; want every field nil", f)
	}
}

// A full, valid file: comments and blank lines skipped, whitespace
// trimmed, every pointer set.
func TestLoadValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	body := strings.Join([]string{
		"# a comment",
		"",
		"username = ali5ter",
		"  theme=dark  ",
		"volume = 0.5",
		"crossfade = 3s",
		"page_ttl = 12h",
		"cache_dir = /tmp/bc",
	}, "\n")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	if f.Username == nil || *f.Username != "ali5ter" {
		t.Errorf("Username = %v; want ali5ter", f.Username)
	}
	if f.Theme == nil || *f.Theme != "dark" {
		t.Errorf("Theme = %v; want dark", f.Theme)
	}
	if f.Volume == nil || *f.Volume != 0.5 {
		t.Errorf("Volume = %v; want 0.5", f.Volume)
	}
	if f.Crossfade == nil || *f.Crossfade != 3*time.Second {
		t.Errorf("Crossfade = %v; want 3s", f.Crossfade)
	}
	if f.PageTTL == nil || *f.PageTTL != 12*time.Hour {
		t.Errorf("PageTTL = %v; want 12h", f.PageTTL)
	}
	if f.CacheDir == nil || *f.CacheDir != "/tmp/bc" {
		t.Errorf("CacheDir = %v; want /tmp/bc", f.CacheDir)
	}
}

// A file that exists must be right: every failure names the line, and
// the message says what to do about it.
func TestLoadErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string // a fragment the error must carry
	}{
		{"no equals", "username\n", "line 1: expected key = value"},
		{"empty key", " = dark\n", "line 1: no key"},
		{"duplicate key", "theme = dark\nvolume = 1\ntheme = mono\n", "line 3: duplicate key \"theme\""},
		{"unknown key", "username = x\ncolour = red\n", `line 2: unknown key "colour"`},
		{"empty username", "username =\n", "line 1: username must not be empty"},
		{"empty theme", "theme = \n", "line 1: theme must not be empty"},
		{"volume not a number", "volume = loud\n", "line 1: volume must be a number from 0 to 1"},
		{"volume too high", "volume = 1.5\n", "line 1: volume must be a number from 0 to 1"},
		{"volume negative", "volume = -0.1\n", "line 1: volume must be a number from 0 to 1"},
		{"crossfade negative", "crossfade = -3s\n", "line 1: crossfade must be a non-negative duration"},
		{"crossfade not a duration", "crossfade = three\n", "line 1: crossfade must be a non-negative duration"},
		{"page_ttl zero", "page_ttl = 0s\n", "line 1: page_ttl must be a positive duration"},
		{"empty cache_dir", "cache_dir =\n", "line 1: cache_dir must not be empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config")
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil {
				t.Fatalf("Load(%q) = nil error; want %q", tc.body, tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Load(%q) error = %q; want it to carry %q", tc.body, err, tc.want)
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("Load error = %q; want it to name the file %q", err, path)
			}
		})
	}
}

// The remembered -theme rewrite: only the theme line moves, comments
// and every other key survive byte-identical, and the file always ends
// in exactly one newline.
func TestSetThemeLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "config") // the directory is created on demand

	// A missing file is created holding just the theme line.
	if err := SetThemeLine(path, "mono"); err != nil {
		t.Fatalf("SetThemeLine: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "theme = mono\n" {
		t.Errorf("created file = %q; want \"theme = mono\\n\"", got)
	}

	// An existing file: comments, other keys and their spacing survive;
	// only the theme line changes.
	body := "# my config\n\nusername = ali5ter\n# why mono: the projector\ntheme = mono\nvolume = 0.8\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetThemeLine(path, "dark"); err != nil {
		t.Fatalf("SetThemeLine: %v", err)
	}
	want := "# my config\n\nusername = ali5ter\n# why mono: the projector\ntheme = dark\nvolume = 0.8\n"
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Errorf("rewritten file = %q; want %q", got, want)
	}

	// A file without a theme line gains one at the end, however it was
	// terminated; repeated rewrites do not grow it.
	if err := os.WriteFile(path, []byte("username = ali5ter"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := SetThemeLine(path, "light"); err != nil {
			t.Fatalf("SetThemeLine %d: %v", i, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "username = ali5ter\ntheme = light\n" {
		t.Errorf("appended file = %q; want \"username = ali5ter\\ntheme = light\\n\"", got)
	}

	// A commented-out theme line is not the theme key: the file gains a
	// real one, the comment survives.
	if err := os.WriteFile(path, []byte("# theme = mono\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetThemeLine(path, "dark"); err != nil {
		t.Fatalf("SetThemeLine: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "# theme = mono\ntheme = dark\n" {
		t.Errorf("file = %q; want the comment kept and a real line appended", got)
	}
}

// The paths honour $XDG_CONFIG_HOME and fall back to $HOME/.config.
func TestPaths(t *testing.T) {
	xdg := filepath.Join(t.TempDir(), "xdg")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	for _, tc := range []struct {
		name string
		fn   func() (string, error)
		want string
	}{
		{"Dir", Dir, filepath.Join(xdg, "bc-radio")},
		{"Path", Path, filepath.Join(xdg, "bc-radio", "config")},
		{"LegacyThemePath", LegacyThemePath, filepath.Join(xdg, "bc-radio", "theme")},
		{"ThemesPath", ThemesPath, filepath.Join(xdg, "bc-radio", "themes")},
	} {
		got, err := tc.fn()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q; want %q", tc.name, got, tc.want)
		}
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := Path()
	if err != nil {
		t.Fatalf("Path without XDG: %v", err)
	}
	if want := filepath.Join(home, ".config", "bc-radio", "config"); got != want {
		t.Errorf("Path = %q; want %q", got, want)
	}
}
