# bc-radio

A TUI based radio that plays tracks of the bands you follow on Bandcamp.

bc-radio builds a track index from your follows and their discographies, plays it as random
radio (or a queue of albums or tracks you choose) and streams the music over your system
audio.

Everything you hear comes from Bandcamp, the platform where your follows, likes, and purchases support the artists.

![bc-radio demo](examples/bc-radio-demo.gif)

## Install

```bash
brew install ali5ter/tap/bc-radio
```

Pre-built macOS binaries (arm64 and amd64) are attached to
[the GitHub releases](https://github.com/ali5ter/bc-radio/releases).

### Linux (Debian, Raspberry Pi)

`.deb` packages for linux amd64 and arm64 (64-bit Raspberry Pi OS /
Debian, including Trixie and Bookworm) are attached to the same
[releases](https://github.com/ali5ter/bc-radio/releases):

```bash
sudo apt install ./bc-radio_VERSION_linux_arm64.deb
```

The package pulls in the ALSA runtime library it needs
(`libasound2t64` on Trixie, `libasound2` on Bookworm). Plain
`bc-radio_linux_{amd64,arm64}.tar.gz` archives are published too.
32-bit (armhf) is not built; on a 32-bit Pi OS, build from source
below.

## Build

The build requires:

- Go 1.27 or newer
- cgo (the audio device layer uses [oto](https://github.com/hajimehoshi/oto), which needs a C
  compiler; on macOS that is the built-in toolchain, on Linux `libasound2-dev` or
  `libpulse-dev`)
- An interactive terminal (the `-json` and `-list` index exports work off one, in a pipe)

then:

```bash
CGO_ENABLED=1 go build -o bc-radio ./cmd/bc-radio
```

## Usage

```bash
./bc-radio -u yourbandcampname
```

bc-radio opens on the player screen with the radio on (toggle with `d`).

At startup it reads your followed bands and builds a flat track index from their
discography. While the index builds, the player body shows a cassette deck winding its
reels, its counter and bar echoing the band count the footer reports. Then the radio
starts a random index track; press `space` to pause, and as
each track ends it picks another. Tracks hand over with a clean gapless cut by default;
with `-crossfade 2s` the last 2 s of a track blend into the next one on an equal-power
curve instead, and a manual next (`n`) fades into its already-downloaded successor over
that same window instead of waiting for a fresh fetch. The cursor keys seek the current
track ten seconds back or forward.

Explicitly queued tracks always beat the radio: press `l` to browse the library, pick a
track (and press `enter` to queue it) or an album (`enter` queues every track of it), and
the queued tracks play in order before the radio resumes.

Stopping the radio (toggle with `d`) simply means only play tracks you've queued and don't pick them randomly.

| Flag | Meaning |
| --- | --- |
| `-username` | The Bandcamp account whose followed bands to play (required — here or in the config file) |
| `-session` | Bandcamp session cookie (optional; playback works without it) |
| `-identity` | Bandcamp identity cookie (optional; must be given with `-session`) |
| `-cache-dir` | Page cache directory (default `$XDG_CACHE_HOME/bc-radio`) |
| `-page-ttl` | How long parsed Bandcamp pages stay in the cache (default `24h`) |
| `-reload` | Re-fetch every page and force a fresh build of the track index, refreshing the cache and the stream URLs |
| `-volume` | Starting volume, 0 to 1 (default `1`) |
| `-crossfade` | How long tracks blend into each other on an equal-power curve (default `0`) |
| `-theme` | Interface theme: `auto` (follows the terminal), `dark`, `light`, `mono`, or a theme file name |
| `-json` | Build the track index, print it as JSON, and exit (no interface) |
| `-list` | Build the track index, print it as a plain-text list, and exit (no interface) |

## Configuration

Instead of passing the same flags every launch, put your defaults in a config file. The
repository root ships a fully commented template, `config.template` — move it into place
from a clone:

```bash
mkdir -p ~/.config/bc-radio
cp config.template ~/.config/bc-radio/config
```

The config file lives at `$XDG_CONFIG_HOME/bc-radio/config` (`~/.config/bc-radio/config` when
that is unset) and holds defaults for `username`, `theme`, `volume`, `crossfade`, `page_ttl`
and `cache_dir` — the format is btop-flavoured: one `key = value` per line, whole-line `#`
comments. Every key is optional, a command-line flag always wins, and a line that does not
parse fails the launch with its line number — nothing is silently ignored. The template
comments every key, its range and its default. The Bandcamp cookies stay flag-only on
purpose: a config file gets backed up and shared, a session cookie should not.

With `username` set there, a bare `bc-radio` launches.

## Index export

`-json` and `-list` build the same track index the radio plays — every followed band, its
releases, and their tracks with durations — print it, and exit without opening the TUI.

```bash
# The index as JSON: bands, then each band's albums, then each album's tracks
# (id, number, title, duration in seconds), with counts at each level.
./bc-radio -username yourbandcampname -json

# A plain-text list, readable top to bottom — the linear fallback for the
# 60 fps interface.
./bc-radio -username yourbandcampname -list
```

The index walks the page cache: parsed Bandcamp pages that stay on disk for `-page-ttl`
(24 h by default). Pass `-reload` to force a fresh build of the track index: every page is
re-fetched, and the cache and the stream URLs refresh with it.

## Keybindings

| Key | Action | Where |
| --- | --- | --- |
| `space` | Play / pause | Player |
| `n` | Next track | Player |
| `p` | Previous track, or restart if within 5 s | Player |
| `s` | Shuffle on / off | Player |
| `r` | Repeat on / off | Player |
| `d` | Radio on / off (random tracks from your follows) | Player |
| `v` | Next visualizer (spectrum → particles → scope → interference → metaballs → kaleidoscope) | Player |
| `f` | Fullscreen visualizer | Player |
| `l` | Library | Player |
| `+` / `-` | Volume up / down | Player |
| `←` / `→` | Seek 10 s back / forward | Player |
| `↑` / `↓` | Select | Library |
| `←` / `→` | Change column (artists → albums → tracks) | Library |
| `enter` | Open the selected artist, or queue the selected album or track | Library |
| `/` | Search across artists, albums and tracks | Library |
| `x` | Remove the selected track from the queue | Library |
| `esc` | Back to the player (in search: close the prompt) | Library |
| `?` | This keybinding overlay (any key dismisses it) | Anywhere |
| `q` / `ctrl+c` | Quit | Anywhere |

## Library

The library screen (`l`) lists your followed artists alphabetically, each artist's
releases newest first, and each release's tracks in their album order. Release dates
come from the album pages the track-index walk caches locally, so an artist can show
Bandcamp's own page order until the walk has reached their discography.

`/` opens the search: one query matching across artists, albums and tracks of the
whole built index, ranked in that order. Type to filter — the list updates as you
type — then `enter` opens the artist, queues the whole album, or queues the track
(the prompt stays open, so several tracks queue in a row). `esc` closes it. The
search runs over the radio's index, so it opens once the index has built.

## Themes

`-theme` chooses the palette: `dark` for dark terminals, `light` for light ones, and
`mono` renders everything in the terminal's default colour. The default, `auto`, follows
the terminal: `NO_COLOR` resolves to mono, and otherwise the palette matches the
terminal's background colour. An explicit `-theme` is remembered in the config file
(`theme = <name>` in `$XDG_CONFIG_HOME/bc-radio/config`), so a later unflagged launch
keeps it — the rewrite touches only that line, your comments survive.

### Custom themes

A theme is nine semantic colours — what the player accents, what the visualizer paints
with, what dims into the background, and so on. Define your own in a file under
`~/.config/bc-radio/themes/` and select it by file name:

```bash
mkdir -p ~/.config/bc-radio/themes
cp examples/themes/nord.theme ~/.config/bc-radio/themes/nord
bc-radio -theme nord        # remembered for the next launch
```

The repository ships ready-made definitions in `examples/themes/` — the two builtin
palettes (`dark`, `light`, which double as override templates), plus `nord`,
`catppuccin-mocha`, `gruvbox-dark` and `wwlog` after those MIT-licensed palettes. A theme file is
`key = value` lines with `#` comments, and it must define all nine keys
(`accent`, `visual`, `dim`, `warn`, `bad`, `transient_bg`, `highlight`, `spectrum_low`,
`spectrum_high`) as `#rrggbb` hex — a partial file is rejected rather than quietly mixed
with builtin defaults. A broken *remembered* theme falls back to `auto` with a one-line
notice; a broken explicitly requested one fails the launch. `auto` and `mono` are builtin
behaviours, not colour sets, so they cannot be redefined.

The nine roles, and where each colour appears in the TUI:

- `accent` — what the user is acting on: the current track's title, the selected library and search row,
  column headers, the wordmark, the keybinding letters in the hints, the check-out link.
- `visual` — the visualizer's main stroke (particle motes, the metaballs' and kaleidoscope's body, the
  interference field) and the filled part of the progress bar.
- `dim` — hints and quiet structure: separator rules, the artist/album sub-rows, unselected rows, the
  unfilled progress bar, the faint outer regions of the visualizer fields.
- `warn` — the transient status line's foreground for a near-success: a gap to glance at, like a partially
  built index.
- `bad` — the transient status line's foreground for a hard failure, like a track that would not load.
- `transient_bg` — the background of the transient status line while a notice is up.
- `highlight` — the background bar behind the selected row in the library and search lists.
- `spectrum_low` — the bass end of the spectrum visualizer's 16-band gradient; also the metaballs' and
  kaleidoscope's cool rim step.
- `spectrum_high` — the treble end of the gradient; also the hot step: the metaballs' blob cores, the
  interference field's peaks.

A few things worth knowing when picking colours: `accent`, `visual`, `dim`, `warn` and `bad` are
foreground colours, so they need to read against your terminal's own background (bc-radio never paints a
full-screen background); `transient_bg` and `highlight` are backgrounds, and they carry `accent`-coloured
text, so keep that pairing legible; and the two `spectrum_*` ends are interpolated across the bands, so a
wide hue gap between them gives the spectrum its gradient life. Under `mono`, all nine are ignored —
weight (faint/plain/bold) carries the same hierarchy.

The cassette splash partly follows the theme: the label's writing (its stripe, the "A", the "C60", the
mix name) and the deck's UI text take `accent`, `visual`, `dim`, `warn` and `bad`. Its material colours
— the paper label, the wound tape, the shell, the hubs — stay fixed by design: a mixtape is a mixtape
in any room.
