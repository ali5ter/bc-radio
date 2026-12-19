package tui

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/ali5ter/bc-radio/internal/contract"
	"github.com/charmbracelet/colorprofile"
)

// themeKind is the user's theme choice from the -theme flag.
type themeKind string

// The theme kinds -theme accepts.
const (
	themeAuto  themeKind = "auto"  // follow the terminal: NO_COLOR, then its background
	themeDark  themeKind = "dark"  // the warm palette, for dark backgrounds
	themeLight themeKind = "light" // the same hues, darkened for light backgrounds
	themeMono  themeKind = "mono"  // the terminal's default colour, hierarchy by weight
)

// ValidateTheme reports whether name is a theme kind, for command-line
// validation.
func ValidateTheme(name string) error {
	switch themeKind(name) {
	case themeAuto, themeDark, themeLight, themeMono:
		return nil
	}
	return fmt.Errorf("unknown theme %q (choose auto, dark, light or mono)", name)
}

// scheme is one resolved palette: the five semantic colours, the quiet
// background the brief status hints sit on, the library's selection bar,
// the two ends of the spectrum gradient, and the mono flag that turns the
// gradient off. Every colour in the UI derives from a scheme, never from a
// literal.
type scheme struct {
	accent       color.Color // current track, selection: what the user is acting on
	visual       color.Color // the visualizer: the cool counterweight
	dim          color.Color // hints, meta, quiet structure
	warn         color.Color // a near-success: a gap to glance at, not an alarm
	bad          color.Color // a hard failure: the alarm
	transientBg  color.Color // the quiet background a brief status hint sits on
	highlight    color.Color // the library's selected-row bar: one uniform quiet block
	spectrumLow  color.Color // the bass end of the band gradient
	spectrumHigh color.Color // the treble end
	mono         bool        // no colour at all: the hierarchy comes from weight
}

// The palette is warm-on-dark: an amber accent for anything the user is
// acting on, a cool teal for the visualizer, a muted gray for everything
// decorative, a muted gold for a near-success, and a muted coral for a hard
// failure. The severity runs quiet → gold → coral, so a gap to glance at is
// never dressed as an alarm. A few calm hues keep the screen readable at
// 60 fps — a rainbow here would flicker into noise instead of music. The
// light scheme keeps the same hues at a darker value: the same hues on white
// wash out, the darker values hold their contrast. The spectrum runs from a
// deep blue bass end to a warm copper treble end, so a full-scale low-mid
// mix reads as warm against the teal.
func darkScheme() scheme {
	return scheme{
		accent:       lipgloss.Color("#e8a15c"),
		visual:       lipgloss.Color("#58b3a2"),
		dim:          lipgloss.Color("#6e6a61"),
		warn:         lipgloss.Color("#c29336"),
		bad:          lipgloss.Color("#d9705f"),
		transientBg:  lipgloss.Color("#2b2620"),
		highlight:    lipgloss.Color("#3a332a"),
		spectrumLow:  lipgloss.Color("#3d6fb4"),
		spectrumHigh: lipgloss.Color("#c96f3d"),
	}
}

func lightScheme() scheme {
	return scheme{
		accent:       lipgloss.Color("#9a531a"),
		visual:       lipgloss.Color("#0e6e5c"),
		dim:          lipgloss.Color("#5d5950"),
		warn:         lipgloss.Color("#8a6d1c"),
		bad:          lipgloss.Color("#b23a28"),
		transientBg:  lipgloss.Color("#e9e4db"),
		highlight:    lipgloss.Color("#d9d1c2"),
		spectrumLow:  lipgloss.Color("#2e589c"),
		spectrumHigh: lipgloss.Color("#8f4718"),
	}
}

// monoScheme is the NO_COLOR palette: every colour is the terminal default,
// so nothing here may render a colour code — the hierarchy is carried by
// weight (bold for importance, faint for decoration) instead.
func monoScheme() scheme {
	s := scheme{mono: true}
	s.accent, s.visual, s.dim, s.warn, s.bad, s.transientBg, s.highlight, s.spectrumLow, s.spectrumHigh =
		lipgloss.NoColor{}, lipgloss.NoColor{}, lipgloss.NoColor{}, lipgloss.NoColor{},
		lipgloss.NoColor{}, lipgloss.NoColor{}, lipgloss.NoColor{}, lipgloss.NoColor{},
		lipgloss.NoColor{}
	return s
}

// resolveScheme maps a theme choice to a palette. auto honours the terminal:
// NO_COLOR (which collapses the colour profile to ASCII) or a non-TTY yields
// mono, otherwise the palette follows the background. The explicit kinds
// never do — an explicit choice is a choice.
func resolveScheme(kind themeKind, profile colorprofile.Profile, bgDark bool) scheme {
	switch kind {
	case themeLight:
		return lightScheme()
	case themeMono:
		return monoScheme()
	case themeAuto:
		if profile == colorprofile.ASCII || profile == colorprofile.NoTTY {
			return monoScheme()
		}
		if bgDark {
			return darkScheme()
		}
		return lightScheme()
	default:
		return darkScheme()
	}
}

// CustomTheme is a user theme definition (issue #22): the scheme's nine
// semantic colours as "#rrggbb" hex, loaded and validated by the CLI from
// a file under ~/.config/bc-radio/themes. A nil CustomTheme means the
// theme name is one of the builtin kinds. Like an explicit builtin, a
// custom theme is an explicit choice: it renders as itself whatever the
// terminal's background or colour profile says.
type CustomTheme struct {
	Accent       string
	Visual       string
	Dim          string
	Warn         string
	Bad          string
	TransientBg  string
	Highlight    string
	SpectrumLow  string
	SpectrumHigh string
}

// customScheme turns a user theme definition into a palette. The colours
// were validated at load, so this cannot fail; the mono flag stays off —
// a colour theme file asked for colours.
func customScheme(c CustomTheme) scheme {
	return scheme{
		accent:       lipgloss.Color(c.Accent),
		visual:       lipgloss.Color(c.Visual),
		dim:          lipgloss.Color(c.Dim),
		warn:         lipgloss.Color(c.Warn),
		bad:          lipgloss.Color(c.Bad),
		transientBg:  lipgloss.Color(c.TransientBg),
		highlight:    lipgloss.Color(c.Highlight),
		spectrumLow:  lipgloss.Color(c.SpectrumLow),
		spectrumHigh: lipgloss.Color(c.SpectrumHigh),
	}
}

// sweepStepStyle is the highlight sweep's ramp at fraction f along its tail
// (0 the tail's quiet end, 1 the head): the visual colour into the accent,
// bold at the head. There is deliberately no dim step in the ramp — the
// first version faded in from the rule's own colour and read as nothing at
// all (Alister, 2026-12-10: "i don't see it"). In mono every colour is the
// terminal default, so the ramp reads as weight, like the rest of the mono
// theme.
func sweepStepStyle(f float64) lipgloss.Style {
	switch {
	case f < 0.5:
		return styleVisual
	case f < 1:
		return styleAccent
	default:
		return styleAccentB
	}
}

// The cassette splash's palette (issue #24): the upstream piece's own
// 31 colours in the piece's own order — the deck, the shell, the label, the
// tape, the window, the hubs, the deck's UI. The colour themes keep the
// material entries as-is: the label's cream, the tape's brown and the hubs'
// white are material colours (a mixtape is a mixtape in any room), and
// Alister's 2026-11-29 feedback asked for closeness to the reference over
// house-palette fidelity. The label's writing and the deck's UI text are the
// exception (Alister, 2026-12-19, softening #24's "stays un-themed"): those
// ten slots take the scheme's semantic colours via cassetteColor, so the
// splash reads as part of the theme while the object stays itself; the hexes
// below remain the reference for the material slots and the fallback for the
// rest. The mono theme cannot emit colour codes and takes the weight ladder
// instead (monoCassetteStyle).
var cassetteHexes = [...]color.Color{
	lipgloss.Color("#0c0d10"), lipgloss.Color("#191b20"), lipgloss.Color("#262930"), lipgloss.Color("#363a44"), // the deck, background and strip
	lipgloss.Color("#121216"), lipgloss.Color("#1e1e24"), lipgloss.Color("#2c2c34"), lipgloss.Color("#3e3e48"), // the shell, fbm-shaded
	lipgloss.Color("#f2e8d0"), lipgloss.Color("#e0d2b2"), lipgloss.Color("#ff6a3a"), lipgloss.Color("#ffb03a"), // the label: field, dark field, stripe
	lipgloss.Color("#e8384a"), lipgloss.Color("#2a2a3a"), lipgloss.Color("#3a5aa8"), // the label: "A", "C60", the mix name
	lipgloss.Color("#2a1408"), lipgloss.Color("#4a2412"), lipgloss.Color("#6a361c"), lipgloss.Color("#8a4a26"), // the wound tape, dark to light
	lipgloss.Color("#0a0c10"), lipgloss.Color("#161a22"), lipgloss.Color("#24303c"), // the window, dark
	lipgloss.Color("#f4f4f0"), lipgloss.Color("#b8b8b4"), lipgloss.Color("#6a6a6a"), // the hubs, light
	lipgloss.Color("#e6edf3"), lipgloss.Color("#8b949e"), lipgloss.Color("#ff3a3a"), lipgloss.Color("#5aff7a"), // the UI: "SIDE A", "NR · TYPE I", alarm, go
	lipgloss.Color("#ffd84a"), lipgloss.Color("#484f58"), // the UI: caution, the off buttons
}

// cassetteColor resolves the cassette palette's entry i for scheme s: the
// label's writing (its three stripe rows, "A", "C60", the mix name) and the
// deck's UI text (the "SIDE A" and "NR · TYPE I" legends, the alarm/go/
// caution lamps and the counter) take the theme's semantic colours; every
// material entry keeps its reference hex. Entry labelBase+4 pulls double
// duty — the stripe's third row and the "A" glyph — exactly as the reference
// red did, so the stripe reads accent/spectrum_high/accent and the "A"
// matches its row. The off buttons (uiBase+5) stay material: they are deck
// plastic, not text.
func cassetteColor(s scheme, i int) color.Color {
	switch i {
	case labelBase + 2, labelBase + 4, uiBase:
		return s.accent
	case labelBase + 3:
		return s.spectrumHigh
	case labelBase + 5, uiBase + 1:
		return s.dim
	case labelBase + 6, uiBase + 3:
		return s.visual
	case uiBase + 2:
		return s.bad
	case uiBase + 4:
		return s.warn
	default:
		return cassetteHexes[i]
	}
}

// The live palette and styles. Every colour in the UI comes from here, never
// inline; applyTheme rebuilds all of them, so no call site knows which theme
// is active.
var (
	colorAccent, colorVisual, colorDim, colorBad color.Color
	styleAccent, styleAccentB, styleVisual       lipgloss.Style
	// styleHot is the warm step of the visualizer field: the metaballs'
	// blob cores. It reuses the scheme's spectrumHigh — the same
	// warm-on-dark logic as the accent, but for the field's heat rather
	// than user action; in mono it is bold, keeping its weight step.
	styleHot lipgloss.Style
	// styleCool is the cool step of the metaballs' rim: the scheme's
	// spectrumLow (the blue bass end of the spectrum gradient), sitting
	// between the dim aura and the visual body. In mono it is plain —
	// the weight ladder has no step between faint and plain, so the rim
	// holds its place by glyph weight (▒ between the ░ aura and the ▓
	// body) while bold stays reserved for the core.
	styleCool lipgloss.Style
	styleDim, styleDimB, styleWarn, styleBad,
	styleText, styleHighlight, styleTransientBg lipgloss.Style
	styleBands  []lipgloss.Style
	wordmarkArt [6]string // the styled wordmark rows
	// The cassette splash's one style per palette entry: the material
	// entries in the piece's own colours (cassetteHexes), the label's
	// writing and the deck's UI in the scheme's (cassetteColor), and in
	// mono the weight ladder over all of them (monoCassetteStyle).
	cassetteStyles [31]lipgloss.Style
	current        scheme
)

// init installs the dark palette at package load, so code that renders
// without going through New (the visualizer tests do) still has a valid
// palette: New and every render path that matters resolve their own theme.
func init() {
	applyTheme(darkScheme())
}

// applyTheme installs s as the live palette. It must run on the model
// goroutine only: New and Update both run there, and bubbletea v2 runs View
// on the same goroutine, so the rebuild can never race a render.
func applyTheme(s scheme) {
	current = s
	colorAccent, colorVisual, colorDim, colorBad = s.accent, s.visual, s.dim, s.bad
	styleText = lipgloss.NewStyle()
	if s.mono {
		// No SGR at all — the terminal default colour everywhere, with the
		// weight table above as the only hierarchy: faint for the quiet
		// (dim), plain for the near-success (warn), bold for the active and
		// the failure. The backgrounds degrade to nothing in mono: a
		// NoColor background emits no code, and the severity's weight
		// carries the notice instead (and the selection's bold does the
		// bar's work).
		styleAccent, styleAccentB = lipgloss.NewStyle().Bold(true), lipgloss.NewStyle().Bold(true)
		styleVisual = lipgloss.NewStyle()
		styleHot = lipgloss.NewStyle().Bold(true)
		styleCool = lipgloss.NewStyle()
		styleDim, styleDimB =
			lipgloss.NewStyle().Faint(true), lipgloss.NewStyle().Bold(true)
		styleWarn = lipgloss.NewStyle()
		styleBad = lipgloss.NewStyle().Bold(true)
		styleTransientBg = lipgloss.NewStyle().Background(s.transientBg)
		styleHighlight = lipgloss.NewStyle().Background(s.highlight)
	} else {
		styleAccent = lipgloss.NewStyle().Foreground(s.accent)
		styleAccentB = styleAccent.Bold(true)
		styleVisual = lipgloss.NewStyle().Foreground(s.visual)
		styleHot = lipgloss.NewStyle().Foreground(s.spectrumHigh)
		styleCool = lipgloss.NewStyle().Foreground(s.spectrumLow)
		styleDim = lipgloss.NewStyle().Foreground(s.dim)
		styleDimB = styleDim.Bold(true)
		styleWarn = lipgloss.NewStyle().Foreground(s.warn)
		styleBad = lipgloss.NewStyle().Foreground(s.bad)
		styleTransientBg = lipgloss.NewStyle().Background(s.transientBg)
		styleHighlight = lipgloss.NewStyle().Background(s.highlight)
	}
	styleBands = buildBandStyles()
	wordmarkArt = styledWordmark(s)
	for i := range cassetteStyles {
		if s.mono {
			cassetteStyles[i] = monoCassetteStyle(i)
		} else {
			cassetteStyles[i] = lipgloss.NewStyle().Foreground(cassetteColor(s, i))
		}
	}
}

// monoCassetteStyle is the weight ladder for the cassette palette (the mono
// theme's no-colour rule): the deck and the shell are faint structure, the
// label field plain, the label's writing and the hubs bold (they must read
// against the plain label and the faint shell), the deck's UI a mix of bold
// indicators and quiet off-steps.
func monoCassetteStyle(i int) lipgloss.Style {
	switch {
	case i < 8: // the deck, the shell
		return lipgloss.NewStyle().Faint(true)
	case i < 10: // the label field
		return lipgloss.NewStyle()
	case i < 15: // the stripe, the "A", the "C60", the mix name
		return lipgloss.NewStyle().Bold(true)
	case i < 19: // the wound tape
		return lipgloss.NewStyle()
	case i < 22: // the window
		return lipgloss.NewStyle().Faint(true)
	case i < 26: // the hubs, "SIDE A"
		return lipgloss.NewStyle().Bold(true)
	case i == 26: // "NR · TYPE I", the "COUNT" label
		return lipgloss.NewStyle()
	case i < 30: // the engaged indicators: alarm, go, caution
		return lipgloss.NewStyle().Bold(true)
	default: // the off buttons
		return lipgloss.NewStyle().Faint(true)
	}
}

// gradientColor returns the scheme's blue-to-peach gradient at fraction f
// (0 = the spectrum's blue bass end, 1 = its peach treble end), interpolated
// between the two ends. In mono it is the terminal default, so the gradient
// is weight-neutral. The spectrum's bands and the wordmark's letter glyphs
// both sample it.
func gradientColor(s scheme, f float64) color.Color {
	if s.mono {
		return lipgloss.NoColor{}
	}
	lo, hi := rgba(s.spectrumLow), rgba(s.spectrumHigh)
	mix := func(a, b int) int { return int(float64(a) + float64(b-a)*f + 0.5) }
	return color.RGBA{R: uint8(mix(lo[0], hi[0])), G: uint8(mix(lo[1], hi[1])), B: uint8(mix(lo[2], hi[2])), A: 0xff}
}

// bandColor returns the spectrum colour for band k of n, interpolated between
// the scheme's gradient ends. In mono it is the terminal default, so the
// gradient is weight-neutral and the bands are plain.
func bandColor(k, n int) color.Color {
	var f float64
	if n > 1 {
		f = float64(k) / float64(n-1)
	}
	return gradientColor(current, f)
}

// rgba expands a colour to 0-255 channels (the 16-bit RGBA values shrunk).
func rgba(c color.Color) [3]int {
	r, g, b, _ := c.RGBA()
	return [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
}

// buildBandStyles returns one style per band, low to high frequency, in the
// scheme's gradient. The palette is static between theme changes, so a
// render is string work only.
func buildBandStyles() []lipgloss.Style {
	styles := make([]lipgloss.Style, contract.BandCount)
	for k := range styles {
		styles[k] = lipgloss.NewStyle().Foreground(bandColor(k, contract.BandCount))
	}
	return styles
}
