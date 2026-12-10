// Package main implements the bc-radio CLI: one cobra command whose flags
// select the run mode (the interface, a JSON export, or a list export),
// plus the theme preference the explicit -theme is remembered in.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"

	"github.com/ali5ter/bc-radio/internal/audio"
	"github.com/ali5ter/bc-radio/internal/bandcamp"
	"github.com/ali5ter/bc-radio/internal/tui"
)

// version is set at release time by goreleaser's ldflags; development
// builds report "dev".
var version = "dev"

// options is the validated command-line configuration.
type options struct {
	username      string
	session       string
	identity      string
	cacheDir      string
	pageTTL       time.Duration
	reload        bool
	volume        float64
	crossfade     time.Duration
	theme         string
	themeExplicit bool             // -theme was passed, not left at its default
	themeColors   *tui.CustomTheme // a user theme file's colours; nil = a builtin kind
	jsonOut       bool
	list          bool
}

// The command-line flags, one variable per flag.
var (
	flagUsername  string
	flagSession   string
	flagIdentity  string
	flagCacheDir  string
	flagPageTTL   time.Duration
	flagReload    bool
	flagVolume    float64
	flagCrossfade time.Duration
	flagTheme     string
	flagJSON      bool
	flagList      bool
	// themeFlag is the registered --theme flag: run reads its Changed bit to
	// tell an explicit -theme from the default. Held in a variable (not
	// looked up in rootCmd from run) so the command's RunE and run do not
	// form an initialization cycle.
	themeFlag *pflag.Flag
	// flags is rootCmd's flag set, captured in init for the same reason:
	// resolveConfig (reached from run through RunE) reads its Changed bits
	// to layer the config file under the flags, and a rootCmd reference
	// there would close an initialization cycle.
	flags *pflag.FlagSet
)

// rootCmd is the bc-radio CLI. A single command, every argument a flag, in
// the house layout the help prints: one sentence, then the flags (issue
// #12). The username may come from the config file (issue #23), so the
// usage line no longer names it as a required argument — the missing-
// username error says where to set it.
var rootCmd = &cobra.Command{
	Use:   "bc-radio",
	Short: "bc-radio plays the bands you follow on Bandcamp as random radio in your terminal.",
	Args:  cobra.NoArgs,
	RunE:  run,
}

// cobra adds the -v, --version flag itself (InitDefaultVersionFlag) when
// Version is set: the version print and exit, which works off a terminal
// and with no other flags — how brew's formula test runs it.
func init() {
	rootCmd.Version = version
	f := rootCmd.Flags()
	f.StringVarP(&flagUsername, "username", "u", "", "the Bandcamp account whose followed bands to play (required, here or as username in the config file)")
	f.StringVar(&flagSession, "session", "", "the Bandcamp session cookie (optional; playback works without it)")
	f.StringVar(&flagIdentity, "identity", "", "the Bandcamp identity cookie (optional; playback works without it)")
	f.StringVarP(&flagCacheDir, "cache-dir", "c", "", "the page cache directory (defaults to $XDG_CACHE_HOME/bc-radio)")
	// The registered default is zero, which the client maps to 24h: a
	// non-zero default would make cobra print the raw "24h0m0s" spelling.
	f.DurationVar(&flagPageTTL, "page-ttl", 0, "how long parsed Bandcamp pages stay in the local cache (default 24h)")
	f.BoolVarP(&flagReload, "reload", "r", false, "re-fetch every page and force a fresh build of the track index, refreshing the cache and the stream URLs")
	f.Float64Var(&flagVolume, "volume", 1, "the starting volume, from 0 (silent) to 1 (full)")
	f.DurationVar(&flagCrossfade, "crossfade", 0, "how long tracks crossfade into each other on an equal-power curve (0 = a clean gapless switch, the default)")
	f.StringVarP(&flagTheme, "theme", "t", "auto", "the interface theme: auto (follows the terminal), dark, light, mono, or the name of a theme file under ~/.config/bc-radio/themes; an explicit choice is remembered for the next launch")
	themeFlag = f.Lookup("theme")
	f.BoolVarP(&flagJSON, "json", "j", false, "build the track index, print it as JSON, and exit (no interface, works off a terminal)")
	f.BoolVarP(&flagList, "list", "l", false, "build the track index, print it as a plain-text list, and exit (no interface, works off a terminal)")
	flags = f
}

// validate enforces the constraints the Bandcamp client and the engine rely
// on: the session cookies in pairs, and a volume in range. The username is
// checked in run (it may come from the config file, issue #23), and the
// theme needs no check here: resolveTheme already settled it on a validated
// value.
func (o options) validate() error {
	if (o.session == "") != (o.identity == "") {
		return fmt.Errorf("the --session and --identity flags must be given together (Bandcamp ignores a request with only one)")
	}
	if o.volume < 0 || o.volume > 1 {
		return fmt.Errorf("the --volume flag must be between 0 and 1 (got %g)", o.volume)
	}
	if o.crossfade < 0 {
		return fmt.Errorf("the --crossfade flag must not be negative (got %s)", o.crossfade)
	}
	if o.jsonOut && o.list {
		return fmt.Errorf("use only one of -json and -list")
	}
	return nil
}

// newClient builds the Bandcamp scraper. The same client serves both roles:
// it is the library the TUI browses and the source the engine streams from.
func (o options) newClient() (*bandcamp.Client, error) {
	return bandcamp.New(bandcamp.Options{
		Username: o.username,
		Session:  o.session,
		Identity: o.identity,
		CacheDir: o.cacheDir,
		PageTTL:  o.pageTTL,
		Reload:   o.reload,
	})
}

// run is the root command's body: layer the config file under the flags,
// settle the theme, validate, then take the mode the flags select. The
// export path runs off a terminal and exits; the interface needs one
// (a clear error, rather than letting the terminal driver fail obscurely).
func run(_ *cobra.Command, _ []string) error {
	// Whether the user passed -theme explicitly (not left at its default)
	// decides whether the choice is remembered for the next launch.
	themeExplicit := themeFlag != nil && themeFlag.Changed

	// The config file layers under the flags: every key the user did not
	// pass becomes the flag's value before the options are built (issue
	// #23). A config that exists but does not parse fails the launch with
	// the line number. The pre-config-file theme file folds into the
	// config here, once, on the first launch that sees both.
	cfg, err := resolveConfig()
	if err != nil {
		return err
	}
	cfg.Theme = migrateLegacyTheme(cfg.Theme)

	o := options{
		username:  flagUsername,
		session:   flagSession,
		identity:  flagIdentity,
		cacheDir:  flagCacheDir,
		pageTTL:   flagPageTTL,
		reload:    flagReload,
		volume:    flagVolume,
		crossfade: flagCrossfade,
		theme:     flagTheme,
		jsonOut:   flagJSON,
		list:      flagList,
	}
	if err := o.resolveTheme(themeExplicit, cfg.Theme); err != nil {
		return err
	}
	if o.username == "" {
		return fmt.Errorf("the Bandcamp username is required: pass -username, or set username = <account> in %s", describeConfigPath())
	}
	if err := o.validate(); err != nil {
		return err
	}

	// The export path runs off a terminal and exits: it needs no audio
	// device and takes the TTY check out of the picture entirely.
	if o.jsonOut || o.list {
		bc, err := o.newClient()
		if err != nil {
			return fmt.Errorf("bandcamp: %w", err)
		}
		return o.export(context.Background(), bc.Tracks, os.Stdout)
	}

	// The interface is a TUI; degrade with a clear error rather than let
	// the terminal driver fail obscurely off a terminal.
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("an interactive terminal is required (run it in one; -json and -list work off one too)")
	}

	// The interface is about to run: remember an explicit -theme so the
	// next unflagged launch keeps it (a notice on failure, never fatal).
	o.rememberTheme()

	bc, err := o.newClient()
	if err != nil {
		return fmt.Errorf("bandcamp: %w", err)
	}

	engine, err := audio.New(bc, audio.WithCrossfade(o.crossfade))
	if err != nil {
		return fmt.Errorf("audio: %w", err)
	}
	// Release the output device on any exit path. The TUI's own quit stops
	// the engine first; Close is idempotent and then drops the device.
	defer engine.Close()

	if err := engine.SetVolume(context.Background(), o.volume); err != nil {
		return fmt.Errorf("audio: %w", err)
	}

	app := tui.New(bc, engine, o.theme, o.themeColors)
	if err := app.Run(); err == nil {
		// Clean exit, alternate screen restored: the banner is the last
		// thing the terminal shows. A failed launch goes to its error
		// line instead — no wordmark over a fault.
		fmt.Fprint(os.Stdout, app.ExitBanner())
		return nil
	}
	return fmt.Errorf("tui: %w", err)
}
