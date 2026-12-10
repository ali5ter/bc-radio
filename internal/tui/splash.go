// Package tui. The splash: the full-page cassette deck the player screen
// shows while the radio's track index builds (issue #24).
//
// From the user's view the index does not exist until it does, and a cold
// build of dozens of Bandcamp pages reads as a hung screen. The splash
// celebrates the wait instead: a faithful port of the cassette-tape-reels
// piece on ascii-magic.com (the issue's reference) — a handwritten mixtape
// playing in a deck. Its reels wind the tape from one spool to the other
// over a 26-second play, the deck rewinds it in 4 seconds, and the cycle
// repeats — the reference's closed-form animation, copied per Alister's
// 2026-11-29 feedback (the earlier build eased the tape toward the walk's
// progress and never rewound; the reference's rhythm is the piece). The
// piece is scaled to the region the layout allots and centred in it, its
// deck background extending to the region's edges, so the cassette sits in
// the middle of the screen.
//
// The piece's canvas is 92 × 32 cells; below that scale the port samples
// the reference raster the way the piece writes it — every expression at
// the integer reference cell a region cell's centre falls in, never at the
// centre itself (a centre sits half a cell off, and the reference's
// row-quantised expressions — the label's stripe, the window's light band,
// the chin's taper — shift a row with it). The writing is text, not
// pixels: at the reference's scale a glyph keeps its reference cell, below
// it one screen cell — a compressed mix name loses letters and reads as a
// different word ("SDE A" is not "SIDE A"; Alister's 2026-11-30), so it is
// written at its own size, anchored to the scaled position, and the strip's
// content keeps the reference's gaps as one cell between neighbours.
//
// The label keeps the reference's writing — "A", the mix name (which reads
// "bandcamp fav mix"), "C60", its stripe, and "SIDE A" / "NR · TYPE I"
// below the window — and nothing else: no "bc-radio", no "BUILDING TRACK
// INDEX", no progress, and no underscore rule under the mix name (the
// label's field is its own colour — Alister's 2026-11-30). The progress is
// the footer's standing line, now with a bar over the band count, and the
// deck's counter is the reference's tape counter (0-640), not a song count:
// the deck is the celebration, the footer is the status.
//
// The palette is the piece's own (styles.go): the material colours in the
// colour themes, the weight ladder in mono. A paused Render holds every
// clock, so the frame is byte-identical to the last — the house pause cue
// (the splash's gate makes it false in practice: the splash shows only
// while the engine is idle).
package tui

import (
	"fmt"
	"math"
	"strings"
)

// splashFrame is one render of the splash region: the exact cell dimensions
// the layout allots (Render returns exactly that — the layout does no
// further sizing) and the pause flag. The walk's own counters stay out of
// the frame on purpose: the deck's counter is the reference's tape counter,
// and the walk's progress is the footer's standing line.
type splashFrame struct {
	w, h int
	// paused holds every clock, so the frame is byte-identical to the last
	// (the house pause cue). The splash's gate makes it false in practice:
	// the splash shows only while the engine is idle, and there is no
	// music to freeze for while the walk runs.
	paused bool
}

// cassette is the splash piece: the reference piece drawn and animated in
// the region the layout allots. Its state is one phase clock, closed form
// (the reference's play/rewind cycle), so renders are a deterministic
// function of the frame sequence, and a paused Render re-draws the held
// frame byte for byte. The static cells (everything but the moving parts)
// are cached per size and theme; a render copies the static and overdraws
// the reels, the exposed tape and the strip's live indicators.
type cassette struct {
	t     float64 // the phase clock, seconds: one Render advances it one frame
	w, h  int     // the size the static was built for
	mono  bool    // the theme the static was built for (the glyph skins differ)
	grid  []rune  // the frame's glyphs, w*h
	idx   []uint8 // the frame's palette entry per cell, w*h (cassetteHexes' index)
	sGrid []rune  // the static's glyphs, w*h
	sIdx  []uint8
}

// cassetteFrame is one render at the house 60 fps cadence: one frame of the
// reference's animation.
const cassetteFrame = 1.0 / 60.0

// The reference piece's canvas and its geometry in it, verbatim from the
// upstream (its 92x32 grid): the shell, the label, the window, the reels,
// the exposed tape, the deck strip. The reel centres and radii are in row
// units — a cell is two wide, one tall, the piece's metric.
const (
	canW = 92
	canH = 32

	shellX0, shellX1 = 6, 85
	shellY0, shellY1 = 1, 27

	labelX0, labelX1 = shellX0 + 4, shellX1 - 4 // the label's extents, the reference's
	labelY0, labelY1 = 3, 20

	winX0, winX1 = 20, 71
	winY0, winY1 = 8, 19

	reelLX   = 31.0 // the reel centres
	reelRX   = 60.0
	reelCY   = 13.5
	reelRMin = 3.6 // the nearly-empty spool
	reelRMax = 7.4 // the full spool

	hubRim   = 3.0 // the hub's fixed radii
	hubTooth = 2.1
	hubHole  = 1.1

	tapeX0, tapeX1 = 22, 69 // the exposed tape, the shell's bottom row
	tapeY          = 27

	stripY = 28 // the deck strip's top, to the canvas' bottom
)

// The reference's play/rewind cycle: a 26-second wind to the takeup spool,
// a 4-second rewind, repeated (the upstream PLAY 26, REW 4 — in seconds, so
// the house 60 fps cadence changes nothing).
const (
	playDur = 26.0
	rewDur  = 4.0
)

// The palette entries, in the piece's order (styles.go's cassetteHexes).
const (
	deckBase  = 0  // 4: the deck background and strip
	shellBase = 4  // 4: the fbm-shaded shell
	labelBase = 8  // 7: the label field, its stripe and its writing
	tapeBase  = 15 // 4: the wound tape
	winBase   = 19 // 3: the dark window
	hubBase   = 22 // 3: the hubs
	uiBase    = 25 // 6: the deck's UI
)

// The mono skin's glyph ramps for the two fbm-shaded fields: in the colour
// themes the reference shades them by value (four near-identical darks),
// which the mono theme cannot emit — so the same four values read as glyph
// weight there: the deck stays a quiet mottle, the shell a step above it.
var (
	deckGlyphs  = [4]rune{'░', '▒', '▒', '▓'}
	shellGlyphs = [4]rune{'▒', '▓', '▓', '█'}
)

// newCassette builds the splash piece.
func newCassette() *cassette { return &cassette{} }

// scale fits the reference canvas into the region, centred: s is the region
// cells per reference cell, and (ox, oy, bw, bh) the centred art box. The
// deck background extends past the box to the region's edges, so only the
// box's origin matters, never its edge.
func scale(w, h int) (s float64, ox, oy, bw, bh int) {
	s = math.Min(float64(w)/canW, float64(h)/canH)
	if s < 1e-6 {
		s = 1e-6
	}
	bw = int(math.Min(canW*s, float64(w)))
	bh = int(math.Min(canH*s, float64(h)))
	if bw < 1 {
		bw = 1
	}
	if bh < 1 {
		bh = 1
	}
	ox = (w - bw) / 2
	oy = (h - bh) / 2
	return
}

// canon maps a region cell to its centre in the reference canvas' (col, row)
// space, through the art box's origin and scale.
func canon(ox, oy int, s float64, x, row int) (cx, cy float64) {
	cx = (float64(x) + 0.5 - float64(ox)) / s
	cy = (float64(row) + 0.5 - float64(oy)) / s
	return
}

// cell is the region cell whose centre is nearest the reference point
// (xc, yc) — the inverse of canon, for the single-cell elements (the
// screws, the holes, the strip's content).
func cell(ox, oy int, s float64, xc, yc float64) (x, row int) {
	x = int(math.Round(float64(ox) + (xc+0.5)*s - 0.5))
	row = int(math.Round(float64(oy) + (yc+0.5)*s - 0.5))
	return
}

// clamp01 clamps v to [0,1], the reference's clamp.
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// put writes a glyph and palette entry at a region cell, bounds-checked:
// every draw path funnels through it, so a layout fraction that overruns a
// small region can never overflow the grid. ci is a cassetteHexes index.
func put(grid []rune, idx []uint8, w, h, x, row int, g rune, ci int) {
	if x < 0 || x >= w || row < 0 || row >= h {
		return
	}
	i := row*w + x
	grid[i] = g
	idx[i] = uint8(ci)
}

// textScaled writes a string from the reference cell (x, y) into the grid:
// each glyph keeps its own cell (the writing is text, not pixels — it never
// stretches with the shell), and a glyph that lands on a cell an earlier
// glyph already owns (the piece scaled down) is dropped rather than
// overwriting it. The label's writing takes this rule: a mix name scaled
// down reads as itself, a few letters thin.
func textScaled(grid []rune, idx []uint8, w, h, ox, oy int, s float64, x, y int, str string, ci int) {
	prev := -1
	for i, r := range []rune(str) {
		cx, cy := cell(ox, oy, s, float64(x+i), float64(y))
		if cx == prev {
			continue // this cell is spoken for: drop the glyph
		}
		prev = cx
		put(grid, idx, w, h, cx, cy, r, ci)
	}
}

// textFit writes a string only if every glyph lands on its own cell, else
// not at all: a scaled-down word that loses a letter is a different word
// (COUNT → CUNT), and a counter that loses a digit is a wrong number, so
// the strip's semantic content (its label, counter, buttons and transport
// word) is all-or-nothing — below the scale that holds it, the strip shows
// face, edge and head block only.
func textFit(grid []rune, idx []uint8, w, h, ox, oy int, s float64, x, y int, str string, ci int) {
	rs := []rune(str)
	cx := make([]int, len(rs))
	_, cy := cell(ox, oy, s, float64(x), float64(y)) // y is shared, so the row is one value
	for i := range rs {
		cx[i], _ = cell(ox, oy, s, float64(x+i), float64(y))
		for j := 0; j < i; j++ {
			if cx[i] == cx[j] {
				return // a collision: drop the whole string
			}
		}
	}
	for i, r := range rs {
		put(grid, idx, w, h, cx[i], cy, r, ci)
	}
}

// Render draws one frame of the deck. It rebuilds the static when the size
// or the mono flag changed, advances the phase clock (unless the frame is
// paused, which holds it — the house pause cue), turns the reference's
// closed-form cycle into the spools' radii and angles and the exposed tape's
// scroll, and encodes the result.
func (c *cassette) Render(f splashFrame) string {
	w, h := f.w, f.h
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if c.w != w || c.h != h || c.mono != current.mono || len(c.sGrid) != w*h {
		c.buildStatic(w, h)
	}
	if cap(c.grid) < w*h {
		c.grid = make([]rune, w*h)
		c.idx = make([]uint8, w*h)
	}
	c.grid = c.grid[:w*h]
	c.idx = c.idx[:w*h]
	copy(c.grid, c.sGrid)
	copy(c.idx, c.sIdx)

	// The clocks: the reference's t, closed form. A paused frame holds
	// every clock, so it re-draws the last frame byte for byte.
	if !f.paused {
		c.t += cassetteFrame
	}
	t := c.t
	cyc := math.Mod(t, playDur+rewDur)
	rew := cyc >= playDur
	u := cyc / playDur
	if rew {
		u = 1 - (cyc-playDur)/rewDur
	}
	// The spools' radii, the reference's area-conserving exchange: the tape
	// unspools from the left exactly as it winds on the right.
	move := reelRMax*reelRMax - reelRMin*reelRMin
	rL := math.Sqrt(reelRMax*reelRMax - u*move)
	rR := math.Sqrt(reelRMin*reelRMin + u*move)
	// The reels' angles, the reference's closed form: the tape speed over
	// the radius, integrated — the small spool turns fast, like real tape.
	// On the rewind both spools back together.
	k := move / playDur
	const v = 2.2
	var aL, aR float64
	if !rew {
		aR = (2 * v / k) * (math.Sqrt(reelRMin*reelRMin+k*cyc) - reelRMin)
		aL = (2 * v / k) * (reelRMax - math.Sqrt(reelRMax*reelRMax-k*cyc))
	} else {
		ss := (cyc - playDur) * 9
		aR = -1.1 * ss
		aL = -0.9 * ss
	}

	s, ox, oy, _, _ := scale(w, h)
	c.drawReels(w, h, ox, oy, s, rL, rR, aL, aR)
	c.drawTape(w, h, ox, oy, s, t, rew)
	c.drawStripLive(w, h, ox, oy, s, u, rew)
	return c.encode(w, h)
}

// buildStatic renders the frame's time-independent cells at (w, h): the deck
// background over the whole region, the cassette (shell, label, window,
// screws, writing) and the deck strip — everything but the reels, the
// exposed tape and the strip's live indicators, which Render draws over the
// static each frame. It re-runs when the size or the mono flag changes.
func (c *cassette) buildStatic(w, h int) {
	n := w * h
	if cap(c.sGrid) < n {
		c.sGrid = make([]rune, n)
		c.sIdx = make([]uint8, n)
	}
	c.sGrid = c.sGrid[:n]
	c.sIdx = c.sIdx[:n]
	c.w, c.h, c.mono = w, h, current.mono

	s, ox, oy, _, bh := scale(w, h)

	// The deck background, over the whole region: the reference's fbm
	// texture at the piece's scale, so the art box's edge is a texture
	// edge, not a border (the reference fills its own canvas the same way).
	for row := 0; row < h; row++ {
		for x := 0; x < w; x++ {
			cx, cy := canon(ox, oy, s, x, row)
			v := clamp01(0.4 + (kaleidoFbm(cx*0.03, cy*0.6, 2)-0.5)*0.6)
			level := int(math.Floor(v * 4))
			if level > 3 {
				level = 3
			}
			g := rune('▒')
			if c.mono {
				g = deckGlyphs[level]
			}
			put(c.sGrid, c.sIdx, w, h, x, row, g, deckBase+level)
		}
	}

	// The cassette, when the region holds the shell: below the minimum the
	// shell, the window and the reels read as noise, so the background and
	// the strip alone carry the piece (a one-row region still reads as a
	// deck with a counter, not a torn drawing).
	if (shellX1-shellX0+1)*s >= 14 && (shellY1-shellY0+1)*s >= 8 {
		c.drawShell(w, h, ox, oy, s)
	}

	// The deck strip, to the region's edges: the reference's full-width
	// strip, its face at the art box's bottom.
	top, hh := stripBounds(w, h, oy, bh, s)
	for row := top; row < top+hh; row++ {
		for x := 0; x < w; x++ {
			put(c.sGrid, c.sIdx, w, h, x, row, '▓', deckBase+1)
		}
	}
	for x := 0; x < w; x++ {
		put(c.sGrid, c.sIdx, w, h, x, top, '▀', deckBase+3)
	}
	// The head block: the reference's 12x2 window in the strip's middle, the
	// play head against the exposed tape above it.
	headH := int(math.Round(2 * s))
	if headH < 1 {
		headH = 1
	}
	if headH > hh {
		headH = hh
	}
	hx0 := ox + int(math.Round(40*s))
	hx1 := ox + int(math.Round(52*s))
	if hx1 <= hx0 {
		hx1 = hx0 + 1
	}
	for row := top; row < top+headH; row++ {
		for x := hx0; x < hx1; x++ {
			put(c.sGrid, c.sIdx, w, h, x, row, '█', hubBase+2)
		}
	}
	// The "HEAD" caption over the block: all-or-nothing (a scaled-down
	// caption that loses a letter is a different word), on the block's
	// bottom row.
	textFit(c.sGrid, c.sIdx, w, h, ox, oy, s, 43, 29, "HEAD", deckBase)
	// The strip's content row: the "COUNT" label is static, the counter,
	// the buttons, the play/rewind word and the lamp are live (Render). The
	// content needs the reference's 4-row strip scaled up; below that the
	// strip is face and edge only (drawStripLive shares the guard).
	if hh >= 3 {
		textFit(c.sGrid, c.sIdx, w, h, ox, oy, s, 3, 30, "COUNT", uiBase+1)
	}
}

// stripBounds is the strip's region rows: full region width, pinned to the
// art box's bottom, its height the reference's 4 rows scaled.
func stripBounds(w, h, oy, bh int, s float64) (top, hh int) {
	hh = int(math.Round(4 * s))
	if hh < 1 {
		hh = 1
	}
	if hh > h {
		hh = h
	}
	top = oy + bh - hh
	if top < 0 {
		top = 0
	}
	if top+hh > h {
		top = h - hh
	}
	return
}

// drawShell renders the cassette body in the static: the fbm-shaded shell,
// the label (its field, its stripe, its writing), the window, the trapezoid
// chin, the screws and the bottom holes — the reference's base, verbatim,
// through the art box's origin and scale.
func (c *cassette) drawShell(w, h, ox, oy int, s float64) {
	xs := ox + int(math.Floor(float64(shellX0-0.5)*s))
	xe := ox + int(math.Ceil(float64(shellX1+0.5)*s))
	ys := oy + int(math.Floor(float64(shellY0-0.5)*s))
	ye := oy + int(math.Ceil(float64(shellY1+0.5)*s))
	for row := ys; row <= ye; row++ {
		for x := xs; x <= xe; x++ {
			if x < 0 || x >= w || row < 0 || row >= h {
				continue
			}
			cx, cy := canon(ox, oy, s, x, row)
			if cx < float64(shellX0)-0.5 || cx > float64(shellX1)+0.5 ||
				cy < float64(shellY0)-0.5 || cy > float64(shellY1)+0.5 {
				continue
			}
			// The shell's 2x1 corner notches, to the background
			// (the reference's inShell).
			if (cx-float64(shellX0) < 2 || float64(shellX1)-cx < 2) &&
				(cy < float64(shellY0)+0.5 || cy > float64(shellY1)-0.5) {
				continue
			}
			// The shell's fbm shade: the reference's v — the edge
			// darkened, the top band lifted.
			edge := cx < float64(shellX0)+0.5 || cx > float64(shellX1)-0.5 ||
				cy < float64(shellY0)+0.5 || cy > float64(shellY1)-0.5
			v := 0.5 + (kaleidoFbm(cx*0.2, cy*0.3, 3)-0.5)*0.3
			if edge {
				v -= 0.3
			}
			if cy < 4 {
				v += 0.15
			}
			level := int(math.Floor(clamp01(v) * 4))
			if level > 3 {
				level = 3
			}
			g := rune('█')
			if c.mono {
				g = shellGlyphs[level]
			}
			ci := shellBase + level
			// The label: the bright field, its darker lower half, its
			// stripe (the rows the window does not cover show the label
			// on either side of it, the way the reference's does).
			if cx >= float64(labelX0)-0.5 && cx <= float64(labelX1)+0.5 &&
				cy >= float64(labelY0)-0.5 && cy <= float64(labelY1)+0.5 {
				switch r := int(math.Round(cy)); r {
				case 15:
					ci = labelBase + 2
				case 16:
					ci = labelBase + 3
				case 17:
					ci = labelBase + 4
				default:
					if r > 17 {
						ci = labelBase + 1
					} else {
						ci = labelBase
					}
				}
			} else if cy > 21.5 {
				// The trapezoid chin: the tapered band, its step marked.
				taper := (cy-21)*2 + 4
				if cx-float64(shellX0) < taper || float64(shellX1)-cx < taper {
					ci = shellBase + 1
				}
				if math.Abs(cx-float64(shellX0)-taper) < 0.5 ||
					math.Abs(float64(shellX1)-cx-taper) < 0.5 {
					g = '▓'
					ci = shellBase + 3
				}
			}
			put(c.sGrid, c.sIdx, w, h, x, row, g, ci)
			// The window over the label: the dark opening, its corners
			// back to the label, its upper half a step lighter.
			if cx >= float64(winX0)-0.5 && cx <= float64(winX1)+0.5 &&
				cy >= float64(winY0)-0.5 && cy <= float64(winY1)+0.5 {
				if (cx-float64(winX0) < 2 || float64(winX1)-cx < 2) &&
					(cy < float64(winY0)+0.5 || cy > float64(winY1)-0.5) {
					continue // the corner notch: the label shows through
				}
				ci := winBase
				if int(math.Round(cy)) < 11 {
					ci = winBase + 1
				}
				put(c.sGrid, c.sIdx, w, h, x, row, '▒', ci)
			}
		}
	}
	// The screws, the bottom holes, and the label's writing — the reference
	// writes its mix name here; ours reads "bandcamp fav mix" (Alister's
	// 2026-11-29 call, name settled 2026-11-30).
	for _, p := range [][2]float64{{8, 2}, {83, 2}, {8, 26}, {83, 26}, {45, 24}} {
		x, row := cell(ox, oy, s, p[0], p[1])
		put(c.sGrid, c.sIdx, w, h, x, row, '●', hubBase+2)
	}
	for _, hx := range []float64{26, 34, 56, 64} {
		x, row := cell(ox, oy, s, hx, 25)
		put(c.sGrid, c.sIdx, w, h, x, row, '■', winBase)
	}
	textScaled(c.sGrid, c.sIdx, w, h, ox, oy, s, shellX0+6, 4, "A", labelBase+4)
	textScaled(c.sGrid, c.sIdx, w, h, ox, oy, s, shellX0+10, 4, "bandcamp fav mix", labelBase+6)
	textScaled(c.sGrid, c.sIdx, w, h, ox, oy, s, shellX1-10, 4, "C60", labelBase+5)
	textScaled(c.sGrid, c.sIdx, w, h, ox, oy, s, shellX0+6, 21, "SIDE A", uiBase)
	textScaled(c.sGrid, c.sIdx, w, h, ox, oy, s, shellX1-15, 21, "NR  ·  TYPE I", uiBase+1)
}

// drawReels draws the two spools in the window over the static: the wound
// tape (its rings) and the fixed hubs (their turning teeth, the dark centre
// the window showing through), each cell the reel it belongs to, clipped to
// the window.
func (c *cassette) drawReels(w, h, ox, oy int, s, rL, rR, aL, aR float64) {
	xs := ox + int(math.Floor(float64(winX0-0.5)*s))
	xe := ox + int(math.Ceil(float64(winX1+0.5)*s))
	ys := oy + int(math.Floor(float64(winY0-0.5)*s))
	ye := oy + int(math.Ceil(float64(winY1+0.5)*s))
	if xs < 0 {
		xs = 0
	}
	if xe >= w {
		xe = w - 1
	}
	if ys < 0 {
		ys = 0
	}
	if ye >= h {
		ye = h - 1
	}
	for row := ys; row <= ye; row++ {
		for x := xs; x <= xe; x++ {
			cx, cy := canon(ox, oy, s, x, row)
			if cx < float64(winX0)-0.5 || cx > float64(winX1)+0.5 ||
				cy < float64(winY0)-0.5 || cy > float64(winY1)+0.5 {
				continue
			}
			// The reels' packs never overlap (their centres sit 29 rows
			// apart, their radii sum to at most 14.8), so a cell belongs
			// to at most one; the hub it may also carry is always inside
			// its own pack (the hub's 3 under the spool's 3.6 minimum).
			for _, reel := range [][3]float64{{reelLX, rL, aL}, {reelRX, rR, aR}} {
				dx := (cx - reel[0]) / 2
				dy := cy - reelCY
				d := math.Hypot(dx, dy)
				if d > reel[1] {
					continue
				}
				g, ci := reelCell(d, dx, dy, reel[2])
				c.grid[row*w+x] = g
				c.idx[row*w+x] = uint8(ci)
			}
		}
	}
}

// reelCell is the reference's reel shading at a cell: the dark hub centre
// (the window showing through), the turning teeth, the rim, and the wound
// tape with its rings beyond. It returns a cassetteHexes index.
func reelCell(d, dx, dy, ang float64) (rune, int) {
	switch {
	case d < hubHole:
		return '█', winBase
	case d < hubTooth:
		if math.Cos(6*(math.Atan2(dy, dx)-ang)) > 0.35 {
			return '█', hubBase
		}
		return '▒', winBase + 1
	case d < hubRim:
		return '█', hubBase + 1
	}
	g := rune('█')
	q := d / reelRMax * 3
	if math.Sin(d*5) > 0.3 {
		g = '▓'
		q++
	}
	if q > 3 {
		q = 3
	}
	return g, tapeBase + int(math.Floor(q))
}

// drawTape scrolls the exposed tape: the reference's ▄ row along the
// shell's bottom edge, its dashes marching with the wind — backward at 6
// cells/s while the tape plays, forward at 40 while it rewinds (both rates
// keep the scroll continuous across the cycle: 6·26 and 40·4 are both
// multiples of the 4-cell period).
func (c *cassette) drawTape(w, h, ox, oy int, s, t float64, rew bool) {
	rate := 6.0
	dir := -1.0
	if rew {
		rate, dir = 40.0, 1.0
	}
	// cell returns (x, row) — the row, not the x, is the tape's line.
	_, row := cell(ox, oy, s, 30, tapeY)
	xs := ox + int(math.Floor(float64(tapeX0-0.5)*s))
	xe := ox + int(math.Ceil(float64(tapeX1+0.5)*s))
	if xs < 0 {
		xs = 0
	}
	if xe >= w {
		xe = w - 1
	}
	if row < 0 || row >= h {
		return
	}
	for x := xs; x <= xe; x++ {
		cx, _ := canon(ox, oy, s, x, row)
		m := int(math.Floor(cx+dir*t*rate)) % 4
		if m < 0 {
			m += 4
		}
		ci := tapeBase + 1
		if m == 0 {
			ci = tapeBase + 3
		}
		c.grid[row*w+x] = '▄'
		c.idx[row*w+x] = uint8(ci)
	}
}

// drawStripLive draws the strip's moving parts over the static: the counter
// (the reference's tape counter, 0-640), the transport buttons, the
// play/rewind word and the lamp. The "COUNT" label is static, and below the
// strip's content scale there is nothing live to draw.
func (c *cassette) drawStripLive(w, h, ox, oy int, s, u float64, rew bool) {
	_, _, _, _, bh := scale(w, h)
	top, hh := stripBounds(w, h, oy, bh, s)
	// The content row must be inside the strip: at the reference's scale the
	// 4-row strip holds it; below that the scaled strip is too short.
	if hh < 3 {
		return
	}
	_, row := cell(ox, oy, s, 9, 30)
	if row < top || row >= top+hh {
		return
	}
	textFit(c.grid, c.idx, w, h, ox, oy, s, 9, 30, fmt.Sprintf("%04d", int(math.Floor(u*640))), uiBase+4)
	c.stripButton(w, h, ox, oy, s, 58, "◄◄", rew)
	c.stripButton(w, h, ox, oy, s, 63, "►", !rew)
	c.stripButton(w, h, ox, oy, s, 67, "►►", false)
	c.stripButton(w, h, ox, oy, s, 72, "■", false)
	word := "PLAY  "
	ci := uiBase + 3
	if rew {
		word, ci = "REWIND", uiBase+4
	}
	textFit(c.grid, c.idx, w, h, ox, oy, s, 78, 30, word, ci)
	lx, ly := cell(ox, oy, s, 86, 30)
	lamp := uiBase + 3
	if rew {
		lamp = uiBase + 4
	}
	put(c.grid, c.idx, w, h, lx, ly, '●', lamp)
}

// stripButton is one transport button on the strip's content row: the
// engaged one glows, the others sit dark.
func (c *cassette) stripButton(w, h, ox, oy int, s float64, x int, glyph string, on bool) {
	ci := uiBase + 5
	if on {
		ci = uiBase + 3
	}
	textFit(c.grid, c.idx, w, h, ox, oy, s, x, 30, glyph, ci)
}

// encode turns the grid into the frame: one style per run of equal palette
// entry, so a row is a handful of SGR switches instead of one per cell (the
// visualizers' run encoding, over the piece's own palette).
func (c *cassette) encode(w, h int) string {
	var out strings.Builder
	out.Grow(w * (h + 1))
	for y := 0; y < h; y++ {
		x := 0
		for x < w {
			ci := c.idx[y*w+x]
			end := x + 1
			for end < w && c.idx[y*w+end] == ci {
				end++
			}
			out.WriteString(cassetteStyles[ci].Render(string(c.grid[y*w+x : y*w+end])))
			x = end
		}
		if y < h-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
