// Package tui. The splash: the full-page cassette deck the player screen
// shows while the radio's track index builds (issue #24).
//
// From the user's view the index does not exist until it does — and a cold
// build of dozens of Bandcamp pages read as a hung screen: the visualizer
// resting on its faint baseline, nothing to look at. The splash celebrates
// the wait instead: a cassette deck whose reels wind the tape as the walk
// finishes artists, with a counter, a progress bar and a wind/rewind lamp
// on the deck strip below. The footer's standing line keeps the precise
// "9/17 bands" wording the issue notes, and the deck repeats it in the body,
// so the wait reads as progress where the eye rests.
//
// The deck is a hand-drawn cassette after the cassette-tape-reels piece on
// ascii-magic.com (the issue's first example), scaled to the region the
// layout allots and read in the house palette: the shell and the strip are
// the dim structure, the label is the terminal's own text colour with its
// writing punched through to the background (the terminal's own contrast, so
// it holds in every theme, mono included), the tape pack, the progress bar
// and the lamp are the visual colour, and the hubs and the counter are the
// accent.
//
// The reels turn as the walk progresses: the supply spool unspools and the
// takeup spool winds in the closed-form area exchange the upstream piece
// uses, with a slow idle turn underneath so the deck never reads as frozen,
// a fast whirr when an artist lands, and — when the walk's total is unknown
// (before the follow list lands, or a library that cannot report) — a
// forward wind and a fast rewind, the issue's "cassette tape rewinding".
package tui

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// splashFrame is one render of the splash region: the exact cell dimensions
// the layout allots (Render returns exactly that — the layout does no
// further sizing), the walk's progress counters from contract.Indexer (both
// zero while no walk is running), and the pause flag.
//
// The pause flag is honoured like the visualizers' (a paused Render holds
// every clock, so the frame is byte-identical — the house pause cue) even
// though the splash's gate means it is false in practice: the splash shows
// only when the engine is idle, and there is no music to freeze for while
// the walk runs.
type splashFrame struct {
	w, h   int
	done   int // the walk's finished artists
	total  int // the walk's total artists; 0 = unknown
	paused bool
}

// cassette is the splash piece: one cassette deck, drawn and animated in the
// region the layout allots. Its state is closed-form in the phase clock, the
// eased tape position and its held rate, so renders are a deterministic
// function of the frame sequence (no per-cell randomness), and a paused
// Render re-draws the held frame byte for byte.
type cassette struct {
	t     float64 // phase clock, seconds: one Render advances it one frame
	u     float64 // the tape position in [0,1], eased toward the walk's progress
	v     float64 // the tape's last rate, du/dt: held on a paused frame, below
	angL  float64 // the reels' integrated angle, radians
	angR  float64 // (the left unspools, the right winds; both turn together)
	tapeX float64 // the exposed tape's scroll offset, in cells
	grid  []rune  // the field's glyphs, w*h, reused between frames
	tier  []int   // the style tier per cell, w*h: 0 plain, 1 dim, 2 visual, 3 accent
}

// Tuning, sized for the 60 fps render cadence; the spatial terms are
// fractions of the panel so the piece scales with the region the layout
// allots, and the rates are in seconds.
const (
	cassetteFrame = 1.0 / 60.0 // one Render call == one frame == this much simulated time

	// The deck strip's share of the region: the two bottom rows (the ▀ edge
	// row and the counter row). A region too short for both keeps the
	// counter row and drops the edge; the shell's height is the region
	// minus the strip.
	cassetteStripRows = 2

	// The cassette's shell, as fractions of what the region leaves above
	// the strip: a wide, centred cassette — the shape the piece reads as.
	cassetteShellW = 0.76 // the shell's width, a fraction of the region width
	cassetteShellH = 0.86 // the shell's height, a fraction of the region's left height

	// Below this the window is too small to hold reels and the shell is
	// skipped — the strip alone carries the piece (a one-row region still
	// reads as a deck with a counter, not a torn drawing).
	cassetteMinShellH = 10 // in half-cells (a cell is one wide, two tall)
	cassetteMinShellW = 14 // in cells

	// The label and the window, as fractions of the shell: the label is the
	// bright field inside the shell, the window the dark opening its reels
	// turn in — the upstream piece's proportions.
	cassetteLabelInset = 2    // the label's inset from the shell edge, cells
	cassetteWindowW    = 0.64 // the window's width, a fraction of the shell width
	cassetteWindowH    = 0.52 // the window's height, a fraction of the shell height

	// The reels' x, as a fraction of the shell width, from the upstream
	// piece (its CX 31 and 60 in a 79-cell shell): the left is the supply
	// spool, the right the takeup.
	cassetteReelX = 0.316

	// The reel radii, as fractions of the window: the maximum a full spool
	// reaches, and the minimum of the nearly-empty one (the upstream RMAX
	// 7.4 and RMIN 3.6 in a 24-half-cell window). The maximum also caps on
	// the window's width, so a low window keeps round reels, not ovals.
	cassetteReelMax  = 0.30 // of the window height
	cassetteReelWCap = 0.48 // of the window width
	cassetteReelMin  = 0.5  // of the maximum: the nearly-empty spool

	// The hub — the fixed mechanical part of a reel: its size follows the
	// reel's maximum (not its current pack), and only the pack winds.
	cassetteHubRim   = 0.42 // the rim's radius, a fraction of the reel maximum
	cassetteHubTooth = 0.28 // the teeth band's inner radius
	cassetteHubHole  = 0.14 // the centre hole's radius

	// Below this the hub is sub-pixel and reads as noise: a bare pack.
	cassetteMinHub = 1.2 // half-cells

	// The reels' rotation: a slow idle turn (the deck never reads as
	// frozen) plus a wind term proportional to the walk's progress rate,
	// scaled by 1/r like real tape — the smaller spool turns faster. A
	// landed artist throws a whirr, a stalled walk settles back to the
	// idle turn, and a restart reads as a fast rewind.
	cassetteReelIdle  = 1.0  // rad/s of idle turn
	cassetteReelWind  = 22.0 // the rad/s a full-rate wind adds, at the mean radius
	cassetteSpoolEase = 4.0  // the tape position's easing, 1/s: a band's wind lands in under a second

	// The mystery wind, for a walk whose total is unknown (before the
	// follow list lands, or a library that cannot report): the tape winds
	// forward over the loop and rewinds fast — the issue's "cassette tape
	// rewinding" — so the deck reads as working, its position unknowable.
	cassetteWind     = 16.0 // seconds of forward wind
	cassetteRewind   = 4.0  // then this fast a rewind
	cassetteTapeIdle = 1.5  // the exposed tape's idle scroll, cells/s
	cassetteTapeWind = 40.0 // the scroll a full-rate wind adds

	// The lamp: a progress rate below this reads as standing by.
	cassetteLampEpsilon = 1e-4
)

// newCassette builds the splash piece.
func newCassette() *cassette { return &cassette{} }

// cassetteLayout is one frame's deck geometry, in the panel's space (a cell
// one wide, two half-cells tall): the shell and window rects, the reels'
// maximum radius, and the label's row budget — all derived from the region
// the layout allots, so the piece scales with it.
type cassetteLayout struct {
	shellW, shellH int // the shell's extents, cells and half-cells
	shellX0        int // the shell's origin
	shellY0        int
	winW, winH     int // the window's extents, cells and half-cells
	winX0          int
	winY0          int
	reelMax        float64 // the reels' maximum radius, half-cells
}

// layout derives the frame's geometry from the region's size. The shell and
// window heights are even (in half-cells) so every rect aligns to text
// rows; below the minimum the shell is skipped and the strip alone carries
// the piece.
func (c *cassette) layout(w, h int) (cassetteLayout, bool) {
	panelH := 2 * h
	stripH := 2 * cassetteStripRows
	if stripH > panelH {
		stripH = panelH // a one-row region: the counter row only
	}
	availH := panelH - stripH
	shellW := int(cassetteShellW * float64(w))
	shellH := int(cassetteShellH * float64(availH))
	shellH &= ^1 // even: the label's rows align to text rows
	if shellH < cassetteMinShellH || shellW < cassetteMinShellW {
		return cassetteLayout{}, false
	}
	shellX0 := (w - shellW) / 2
	shellY0 := ((availH - shellH) / 2) & ^1 // even: rows align to text rows
	winW := int(cassetteWindowW * float64(shellW))
	winW &= ^1
	winH := int(cassetteWindowH * float64(shellH))
	winH &= ^1
	winX0 := shellX0 + (shellW-winW)/2
	winY0 := (shellY0 + (shellH-winH)/2) & ^1
	reelMax := cassetteReelMax * float64(winH)
	if cap := cassetteReelWCap * float64(winW); cap < reelMax {
		reelMax = cap
	}
	return cassetteLayout{
		shellW: shellW, shellH: shellH, shellX0: shellX0, shellY0: shellY0,
		winW: winW, winH: winH, winX0: winX0, winY0: winY0,
		reelMax: reelMax,
	}, true
}

// Render draws one frame of the deck into f.w × f.h cells. It advances the
// clocks (unless the frame is paused, which holds them — the house pause
// cue), turns the walk's progress into the spools' radii and the reels'
// turn, and encodes the result in runs of one style each.
func (c *cassette) Render(f splashFrame) string {
	w, h := f.w, f.h
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if cap(c.grid) < w*h {
		c.grid = make([]rune, w*h)
		c.tier = make([]int, w*h)
	}
	c.grid = c.grid[:w*h]
	c.tier = c.tier[:w*h]
	clear(c.tier)
	// The field is spaces, not NULs: the deck draws only the cells it owns,
	// and a NUL that survives to the frame is a zero-width cell the terminal
	// collapses — the row then lies about its width to anything that counts
	// runes (the help overlay's cell merge) and tears the frame.
	for i := range c.grid {
		c.grid[i] = ' '
	}

	// The clocks. v is this frame's progress rate, du/dt: it drives the
	// reels' wind term, the exposed tape's scroll and the deck's lamp,
	// and a paused frame holds it with the rest of the state — the lamp
	// is drawn from v, and the house pause cue is a byte-identical frame,
	// so a settling walk must not flip the lamp to STANDBY mid-freeze.
	if !f.paused {
		prev := c.u
		c.t += cassetteFrame
		switch {
		case f.total > 0:
			// The walk reports: the tape eases toward where the walk
			// actually is — a band's wind lands in under a second, a
			// stalled walk settles to the idle turn.
			target := float64(f.done) / float64(f.total)
			if target > 1 {
				target = 1
			}
			c.u += (target - c.u) * (1 - math.Exp(-cassetteSpoolEase*cassetteFrame))
		default:
			// The mystery wind, above: a slow forward wind, then a rewind.
			cyc := math.Mod(c.t, cassetteWind+cassetteRewind)
			if cyc < cassetteWind {
				c.u = cyc / cassetteWind
			} else {
				c.u = 1 - (cyc-cassetteWind)/cassetteRewind
			}
		}
		c.v = (c.u - prev) / cassetteFrame
	}
	v := c.v

	// The spool radii, area-conserving (the upstream piece's exchange):
	// the tape unspools from the left and winds on the right, the sum of
	// the spools' areas fixed, so the left shrinks exactly as the right
	// grows — at a finished walk the takeup is a full spool, the supply
	// the nearly-empty one.
	var lay cassetteLayout
	var ok bool
	var rL, rR float64
	if lay, ok = c.layout(w, h); ok {
		rmin := cassetteReelMin * lay.reelMax
		d := lay.reelMax*lay.reelMax - rmin*rmin // the area the tape moves
		rL = math.Sqrt(lay.reelMax*lay.reelMax - c.u*d)
		rR = math.Sqrt(rmin*rmin + c.u*d)
	}
	// The reels' turn: the idle plus the wind, each reel scaled by 1/r —
	// the same tape speed spins a small pack faster (integrated, so a
	// changing rate never jumps the phase).
	if !f.paused {
		mean := 0.5 * (rL + rR)
		base := (cassetteReelIdle + cassetteReelWind*v) * cassetteFrame
		if rL > 0 {
			c.angL += base * mean / math.Max(rL, 1)
		}
		if rR > 0 {
			c.angR += base * mean / math.Max(rR, 1)
		}
		c.tapeX += (cassetteTapeIdle + cassetteTapeWind*v) * cassetteFrame
	}

	c.drawDeck(w, h, f, v)
	c.drawCassette(w, h, f, lay, ok, rL, rR)
	return c.encode(w, h)
}

// set writes a glyph and its tier at cell (x, row), bounds-checked: every
// draw path funnels through it, so a layout fraction that overruns a small
// region can never overflow the grid.
func (c *cassette) set(w, h, x, row int, g rune, t int) {
	if x < 0 || x >= w || row < 0 || row >= h {
		return
	}
	i := row*w + x
	c.grid[i] = g
	c.tier[i] = t
}

// text writes s at cell (x, row) in tier t, clipped to maxW cells (a hard
// cut: the label's writing is decorative, and the counter's width is
// computed so it never overruns).
func (c *cassette) text(w, h, x, row, maxW int, s string, t int) {
	rs := []rune(s)
	for i, r := range rs {
		if i >= maxW {
			break
		}
		c.set(w, h, x+i, row, r, t)
	}
}

// rect fills the cell rect [x0, x1) × [row0, row1) with g in tier t.
func (c *cassette) rect(w, h, x0, x1, row0, row1 int, g rune, t int) {
	for row := row0; row < row1; row++ {
		for x := x0; x < x1; x++ {
			c.set(w, h, x, row, g, t)
		}
	}
}

// drawDeck renders the deck strip across the region's bottom: the ▀ edge
// row, then the counter row — the ▓ deck face, the counter (the walk's true
// count, no easing: the deck says what is actually so), the progress bar
// over the tape position, and the wind/rewind lamp.
func (c *cassette) drawDeck(w, h int, f splashFrame, v float64) {
	row := h - 1 // the counter row
	if h >= cassetteStripRows {
		c.rect(w, h, 0, w, h-cassetteStripRows, h-cassetteStripRows+1, '▀', 1) // the edge row
	}
	c.rect(w, h, 0, w, row, row+1, '▓', 1) // the deck face

	counter := "···/···"
	if f.total > 0 {
		dw := 2
		if f.total >= 100 || f.done >= 100 {
			dw = 3
		}
		counter = fmt.Sprintf("%0*d/%0*d", dw, f.done, dw, f.total)
	}
	lampTier := 1
	if math.Abs(v) > cassetteLampEpsilon {
		lampTier = 2
	}
	word := "STANDBY"
	switch {
	case v > cassetteLampEpsilon:
		word = "WINDING"
	case v < -cassetteLampEpsilon:
		word = "RE-WIND"
	}
	// Cell widths in runes, not bytes: the mystery counter's · are two
	// bytes each, and a byte budget would quietly shift the bar and the
	// lamp off their cells.
	cw := utf8.RuneCountInString(counter)
	// The row's budget: the must-keep counter first, then the bar, then
	// the lamp and its word, dropping the least structural last.
	fixed := 3 + len("BANDS ") + cw + 1 + 2 + 1 + len(word) + 2
	bar := w - fixed
	if bar < 3 {
		fixed -= 2 + len(word) // drop the lamp's word
		bar = w - fixed
	}
	if bar < 3 {
		bar = 0 // the counter and the face only, on a narrow region
	}
	x := 0
	c.text(w, h, x, row, 3, "▓▓ ", 1)
	x += 3
	c.text(w, h, x, row, len("BANDS "), "BANDS ", 1)
	x += len("BANDS ")
	c.text(w, h, x, row, cw, counter, 3)
	x += cw
	if bar > 0 {
		c.set(w, h, x, row, ' ', 1)
		x++
		filled := int(c.u*float64(bar) + 0.5)
		c.rect(w, h, x, x+filled, row, row+1, '█', 2)
		c.rect(w, h, x+filled, x+bar, row, row+1, '─', 1)
		x += bar
	}
	if x < w-1 {
		c.set(w, h, x, row, ' ', 1)
		c.set(w, h, x+1, row, '●', lampTier)
		x += 2
		if word != "" && x+len(word)+2 <= w {
			c.set(w, h, x, row, ' ', 1)
			c.text(w, h, x+1, row, len(word), word, 1)
			x += 1 + len(word)
		}
		c.rect(w, h, x, w, row, row+1, '▓', 1)
	}
}

// drawCassette renders the cassette body above the deck strip: the textured
// shell, the label (bright field, punched writing, one visual stripe), the
// window, the two reels, the exposed tape and the corner screws.
func (c *cassette) drawCassette(w, h int, f splashFrame, lay cassetteLayout, ok bool, rL, rR float64) {
	if !ok {
		return
	}
	x0, y0 := lay.shellX0, lay.shellY0

	// The shell: the dim structure, its face textured with the
	// kaleidoscope's noise so it reads as plastic, not a flat fill.
	for row := y0 / 2; row < y0/2+lay.shellH/2; row++ {
		for x := 0; x < lay.shellW; x++ {
			n := kaleidoFbm(float64(x)*0.15, float64(2*row+1)*0.30, 2)
			g := '█'
			if n < 0.5 {
				g = '▓'
			}
			c.set(w, h, x0+x, row, g, 1)
		}
	}

	// The label: the bright field — the terminal's own colour, so its
	// punched writing (the background showing through) holds the terminal's
	// full contrast in every theme.
	labX0, labX1 := x0+cassetteLabelInset, x0+lay.shellW-cassetteLabelInset
	labY0, labY1 := y0+2, y0+lay.shellH-2
	c.rect(w, h, labX0, labX1, labY0/2, labY1/2, '█', 0)

	// The window: the dark opening, centred in the label.
	winTop, winBot := lay.winY0/2, (lay.winY0+lay.winH)/2
	c.rect(w, h, lay.winX0, lay.winX0+lay.winW, winTop, winBot, ' ', 0)

	// The reels, if the window holds them: the pack in the visual colour,
	// ringed, the hub in the accent with its turning teeth.
	if lay.reelMax >= 1.5 {
		cy := float64(lay.winY0 + lay.winH/2)
		c.drawReel(w, h, float64(x0)+cassetteReelX*float64(lay.shellW), cy, rL, c.angL, lay)
		c.drawReel(w, h, float64(x0)+(1-cassetteReelX)*float64(lay.shellW), cy, rR, c.angR, lay)
	}

	// The exposed tape: the shell's bottom row under the window, scrolling
	// with the wind.
	if tapeRow := y0/2 + lay.shellH/2 - 1; tapeRow >= winBot {
		for x := lay.winX0; x < lay.winX0+lay.winW; x++ {
			t := 1
			if int(math.Mod(float64(x)+c.tapeX, 4)) == 0 {
				t = 2
			}
			c.set(w, h, x, tapeRow, '▄', t)
		}
	}

	// The label's writing: punched (the background through the field) — the
	// brand above the window, the index line below it, one visual stripe
	// where the region leaves room. The rows that fall where the window
	// opens lose its middle to the window, the way the upstream piece's
	// label sits behind its window.
	rowA := labY0 / 2
	labBot := labY1 / 2
	if rowA < winTop {
		pct := " ···"
		if f.total > 0 {
			pct = fmt.Sprintf(" %2.0f%%", float64(f.done)/float64(f.total)*100)
		}
		labW := labX1 - labX0
		c.text(w, h, labX0+1, rowA, labW-1, "bc-radio", 0)
		c.text(w, h, labX1-utf8.RuneCountInString(pct), rowA, utf8.RuneCountInString(pct), pct, 0)
	}
	if winBot < labBot {
		c.text(w, h, labX0+1, winBot, labX1-labX0-2, "BUILDING TRACK INDEX", 0)
	}
	if rowA+2 < winTop {
		c.rect(w, h, labX0, labX1, rowA+2, rowA+3, '▓', 2)
	} else if winBot+1 < labBot {
		c.rect(w, h, labX0, labX1, winBot+1, winBot+2, '▓', 2)
	}

	// The shell's chin: the last two rows taper in, the slant marked where
	// the taper meets the label — the cassette's shape, after the upstream
	// piece's trapezoid.
	if lay.shellH >= 8 {
		for k := 1; k <= 2; k++ {
			row := y0/2 + lay.shellH/2 - k
			for j := 0; j < k; j++ {
				c.set(w, h, x0+j, row, ' ', 0)
				c.set(w, h, x0+lay.shellW-j-1, row, ' ', 0)
			}
			c.set(w, h, x0+k, row, '▓', 1)
			c.set(w, h, x0+lay.shellW-k-1, row, '▓', 1)
		}
	}
	// The four corner screws.
	for _, sx := range []int{x0 + 1, x0 + lay.shellW - 2} {
		c.set(w, h, sx, y0/2+1, '●', 1)
		c.set(w, h, sx, y0/2+lay.shellH/2-2, '●', 1)
	}
}

// drawReel draws one reel at the window's (cx, cy) — in the panel's space,
// a cell one wide and two half-cells tall, so circles read round — with
// pack radius r and hub angle ang, clipped to the window rect.
func (c *cassette) drawReel(w, h int, cx, cy, r, ang float64, lay cassetteLayout) {
	rim, tooth, hole := cassetteHubRim*lay.reelMax, cassetteHubTooth*lay.reelMax, cassetteHubHole*lay.reelMax
	hubbed := rim >= cassetteMinHub
	for row := lay.winY0 / 2; row < (lay.winY0+lay.winH)/2; row++ {
		py := float64(2*row+1) - cy
		for x := lay.winX0; x < lay.winX0+lay.winW; x++ {
			dx := float64(x) + 0.5 - cx
			d := math.Hypot(dx, py)
			if d > r {
				continue
			}
			i := row*w + x
			switch {
			case hubbed && d < hole:
				c.grid[i], c.tier[i] = ' ', 0 // the hub's centre: the window shows through
			case hubbed && d < tooth:
				g := '▒'
				if math.Cos(6*(math.Atan2(py, dx)-ang)) > 0.35 {
					g = '█'
				}
				c.grid[i], c.tier[i] = g, 3 // the hub's turning teeth
			case hubbed && d < rim:
				c.grid[i], c.tier[i] = '█', 3 // the hub's rim
			default:
				g := '█'
				if math.Sin(d*5) > 0.3 {
					g = '▓' // the pack's winding rings
				}
				c.grid[i], c.tier[i] = g, 2
			}
		}
	}
}

// encode turns the grid into the frame: one style per run of equal tier, so
// a row is a handful of SGR switches instead of one per cell (the
// particles' run encoding).
func (c *cassette) encode(w, h int) string {
	plain := lipgloss.NewStyle()
	var out strings.Builder
	out.Grow(w * (h + 1))
	for y := 0; y < h; y++ {
		x := 0
		for x < w {
			t := c.tier[y*w+x]
			end := x + 1
			for end < w && c.tier[y*w+end] == t {
				end++
			}
			var style lipgloss.Style
			switch t {
			case 0:
				style = plain
			case 1:
				style = styleDim
			case 2:
				style = styleVisual
			default:
				style = styleAccent
			}
			out.WriteString(style.Render(string(c.grid[y*w+x : y*w+end])))
			x = end
		}
		if y < h-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
