package tui

import (
	"fmt"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// The layout does no further sizing: a frame must land exactly w × h for
// every region it could be allotted, including the degenerate small ones
// (the visualizers' TestRenderDimensions, for the splash), and may never
// emit a NUL — an unwritten cell would read as garbage in some terminals.
func TestSplashDimensions(t *testing.T) {
	sizes := [][2]int{{80, 24}, {40, 10}, {15, 8}, {8, 3}, {5, 1}}
	for _, size := range sizes {
		for _, f := range []splashFrame{
			{w: size[0], h: size[1]},
			{w: size[0], h: size[1], paused: true},
		} {
			got := newCassette().Render(f)
			w, h := lipgloss.Size(got)
			if w != size[0] || h != size[1] {
				t.Errorf("splash at %dx%d: got %dx%d", size[0], size[1], w, h)
			}
			if strings.ContainsRune(got, 0) {
				t.Errorf("splash at %dx%d emitted a NUL", size[0], size[1])
			}
		}
	}
}

// The strip is the reference's deck strip: full region width, pinned to the
// art box's bottom (the reference's own place — the deck sits under the
// cassette), its shell flush above it, no gap between the two. Its live
// content is drawn only where it can be lossless; below that scale the
// strip shows face, edge and head block only, never mangled writing.
func TestSplashStrip(t *testing.T) {
	got := strings.Split(stripANSI(newCassette().Render(splashFrame{w: 80, h: 24})), "\n")
	if strings.Count(got[21], "▀") < 40 {
		t.Fatalf("the strip's edge row should sit at the bottom of the region (row 21), got:\n%s", got[21])
	}
	if strings.Count(got[23], "▓") < 40 {
		t.Fatalf("the strip's face should fill the region's bottom row, got:\n%s", got[23])
	}
	if strings.TrimSpace(got[20]) == "" {
		t.Fatal("the shell should rest flush on the strip, with no gap between the two")
	}
	// At this scale (0.75) the content's writing would lose letters, so it
	// must be dropped whole rather than mangled.
	if strings.Contains(got[22], "COUNT") {
		t.Fatalf("a lossy scale must drop the strip's content whole, got:\n%s", got[22])
	}
	// At the reference's own scale the content is whole.
	full := strings.Split(stripANSI(newCassette().Render(splashFrame{w: 92, h: 32})), "\n")
	if !strings.Contains(full[30], "COUNT") {
		t.Fatalf("at the reference scale the strip should carry its COUNT label, got:\n%s", full[30])
	}
	if strings.Count(full[31], "▓") < 40 {
		t.Fatalf("the strip's face should fill the region's bottom row, got:\n%s", full[31])
	}
}

// The exposed tape runs along the shell's bottom edge — the reference's
// ▄ row (Alister's 2026-11-29 point 6: the play head against the moving
// tape), its dashes marching with the wind. It belongs to the shell, so the
// strip's content row never carries one.
func TestSplashExposedTape(t *testing.T) {
	w, h := 100, 30
	s, ox, oy, _, _ := scale(w, h)
	_, row := cell(ox, oy, s, 30, tapeY)
	c := newCassette()
	f := splashFrame{w: w, h: h}
	got := strings.Split(stripANSI(c.Render(f)), "\n")
	if n := strings.Count(got[row], "▄"); n < 20 {
		t.Fatalf("the shell's bottom row (row %d) should carry the exposed tape, got %d ▄:\n%s", row, n, got[row])
	}
	for i, l := range got {
		if strings.Contains(l, "COUNT") && strings.Contains(l, "▄") {
			t.Fatalf("the strip's content row (row %d) must not carry the exposed tape:\n%s", i, l)
		}
	}
	// The dashes march: the reference's scroll is in the colour (the glyph
	// is a constant ▄, the bright tier moves), so the palette pattern — not
	// the stripped text — must shift: a second later the bright tier sits
	// in other cells.
	first := append([]uint8(nil), c.idx[row*w:(row+1)*w]...)
	for i := 0; i < 59; i++ {
		c.Render(f)
	}
	c.Render(f)
	if moved := c.idx[row*w : (row+1)*w]; string(moved) == string(first) {
		t.Fatal("the exposed tape must scroll with the wind")
	}
}

// tapeU is the reference's closed-form wind at time t: 0 → 1 over the
// 26-second play, 1 → 0 over the 4-second rewind.
func tapeU(t float64) float64 {
	cyc := math.Mod(t, playDur+rewDur)
	if cyc < playDur {
		return cyc / playDur
	}
	return 1 - (cyc-playDur)/rewDur
}

// counterOf pulls the strip's tape counter out of a frame: the four-digit
// run on the content row (the row that carries the "COUNT" label).
var counterRe = regexp.MustCompile(`\d{4}`)

func counterOf(t *testing.T, frame string) string {
	t.Helper()
	for _, line := range strings.Split(stripANSI(frame), "\n") {
		if !strings.Contains(line, "COUNT") {
			continue
		}
		if m := counterRe.FindString(line); m != "" {
			return m
		}
		t.Fatal("the four-digit counter is missing from the content row")
	}
	t.Fatal("the counter's content row is missing from the frame")
	return ""
}

// The deck's counter is the reference's tape counter, a pure function of the
// phase clock — no easing, no walk data: it starts at zero, tracks the wind
// to the tape's 640 end at the end of the play, and the rewind takes it back
// to zero.
func TestSplashTapeCounter(t *testing.T) {
	c := newCassette()
	f := splashFrame{w: 92, h: 32} // the reference's scale: the counter is lossless
	var last int
	for k := 1; k <= 1800; k++ { // a whole wind + rewind
		got := c.Render(f)
		// The counter must be the closed form of the internal clock, exactly.
		if want := fmt.Sprintf("%04d", int(math.Floor(tapeU(c.t)*640))); counterOf(t, got) != want {
			t.Fatalf("frame %d: counter = %s, the phase clock says %s", k, counterOf(t, got), want)
		}
		if k <= 1560 { // the play: the counter only climbs
			n, _ := strconv.Atoi(counterOf(t, got))
			if n < last {
				t.Fatalf("frame %d: the counter fell to %d mid-play (was %d)", k, n, last)
			}
			last = n
		}
		switch k { // the anchors, well clear of the cycle's float boundaries
		case 60:
			if gotC := counterOf(t, got); gotC != "0024" {
				t.Fatalf("after 1 s the counter should read 0024, got %s", gotC)
			}
		case 1559:
			if gotC := counterOf(t, got); gotC != "0639" {
				t.Fatalf("at the end of the play the counter should read 0639, got %s", gotC)
			}
		case 1800:
			if gotC := counterOf(t, got); gotC != "0000" {
				t.Fatalf("a completed cycle returns the counter to 0000, got %s", gotC)
			}
		}
	}
}

// tapeHalf counts one reel's wound-tape cells: the tape palette's cells in
// the window band, split at the line between the reel centres — the pack's
// area, so a bigger spool reads as more cells.
func tapeHalf(t *testing.T, c *cassette, right bool) int {
	t.Helper()
	s, ox, oy, _, _ := scale(c.w, c.h)
	var n int
	for row := 0; row < c.h; row++ {
		for x := 0; x < c.w; x++ {
			ci := c.idx[row*c.w+x]
			if ci < tapeBase || ci >= tapeBase+4 {
				continue
			}
			cx, cy := canon(ox, oy, s, x, row)
			if cy < float64(winY0)-0.5 || cy > float64(winY1)+0.5 {
				continue
			}
			if (cx >= (reelLX+reelRX)/2) != right {
				continue
			}
			n++
		}
	}
	return n
}

// The reels wind on the reference's own rhythm: the supply spool unspools
// exactly as the takeup winds, so a finished play leaves the right spool
// packed and the left nearly bare, and a fresh one the reverse.
func TestSplashSpoolWind(t *testing.T) {
	f := splashFrame{w: 80, h: 24}
	finished := newCassette()
	for i := 0; i < 1560; i++ { // one whole 26 s play: u = 1
		finished.Render(f)
	}
	if l, r := tapeHalf(t, finished, false), tapeHalf(t, finished, true); r <= l {
		t.Fatalf("a finished play packs the takeup reel: left %d, right %d", l, r)
	}
	fresh := newCassette()
	fresh.Render(f) // one frame: the supply spool is still full
	if l, r := tapeHalf(t, fresh, false), tapeHalf(t, fresh, true); l <= r {
		t.Fatalf("a fresh spool packs the supply reel: left %d, right %d", l, r)
	}
}

// TestSplashPauseFreeze pins the house pause cue against the deck's clock:
// a paused Render holds it, so the frame is byte-identical to the last, and
// a resumed one moves again.
func TestSplashPauseFreeze(t *testing.T) {
	c := newCassette()
	f := splashFrame{w: 80, h: 24}
	var last string
	for i := 0; i < 120; i++ {
		last = c.Render(f)
	}
	fz := splashFrame{w: 80, h: 24, paused: true}
	frozen := c.Render(fz)
	if frozen != last {
		t.Fatal("a paused frame must hold the clock, byte for byte")
	}
	if got := c.Render(fz); got != frozen {
		t.Fatal("repeated paused frames must be identical")
	}
	// The resumed clock must move the deck. Its motion is quantized (the
	// hub teeth are a handful of cells, the idle turn slow), so a single
	// frame at a phase boundary may raster identically — a burst must not.
	moves := false
	for i := 0; i < 30; i++ {
		if got := c.Render(f); got != frozen {
			moves = true
			break
		}
	}
	if !moves {
		t.Fatal("the resumed clock must move the reels")
	}
}

// The reference's rhythm is the piece: a 26-second wind, a 4-second rewind,
// repeated — so frames over a loop differ, the transport word and the lamp
// read the direction, and the counter returns to zero with each rewind.
func TestSplashCycle(t *testing.T) {
	c := newCassette()
	f := splashFrame{w: 92, h: 32}
	seen := map[string]bool{}
	for i := 1; i <= 1900; i++ { // just over a whole wind + rewind
		got := c.Render(f)
		seen[got] = true
		plain := stripANSI(got)
		switch i {
		case 60: // mid-play
			if !strings.Contains(plain, "PLAY") {
				t.Fatalf("mid-play the deck should read PLAY, got:\n%s", plain)
			}
		case 1570: // inside the rewind
			if !strings.Contains(plain, "REWIND") {
				t.Fatalf("in the rewind the deck should read REWIND, got:\n%s", plain)
			}
		case 1800: // the cycle's end
			if gotC := counterOf(t, got); gotC != "0000" {
				t.Fatalf("a completed cycle returns the counter to 0000, got %s", gotC)
			}
		}
	}
	if len(seen) < 5 {
		t.Fatalf("a whole wind + rewind loop drew only %d distinct frames; the deck must move", len(seen))
	}
}

// The label keeps the reference's writing — where the reference reads "late
// night drive mix" ours reads "bandcamp fav mix" (Alister's 2026-11-29
// call, name settled 2026-11-30) — and carries nothing of the rejected
// v1.7.0 writing: no "bc-radio", no "BUILDING TRACK INDEX", no percentage
// over the C60, no band counter, and no underscore rule under the mix name
// (the label's field is its own colour — Alister's 2026-11-30).
// The progress is the footer's standing line; the deck is the celebration.
func TestSplashLabelWriting(t *testing.T) {
	plain := stripANSI(newCassette().Render(splashFrame{w: 92, h: 32})) // the reference's scale: the writing is lossless
	if !strings.Contains(plain, "bandcamp fav mix") {
		t.Fatalf("the label should carry the mix name, got:\n%s", plain)
	}
	if !strings.Contains(plain, "C60") {
		t.Fatalf("the label should carry the C60, got:\n%s", plain)
	}
	if !strings.Contains(plain, "SIDE A") {
		t.Fatalf("the label should carry SIDE A, got:\n%s", plain)
	}
	for _, banned := range []string{"bc-radio", "BUILDING TRACK INDEX", "STANDBY", "BANDS", "%", "_"} {
		if strings.Contains(plain, banned) {
			t.Errorf("the rejected v1.7.0 writing %q must not appear on the deck", banned)
		}
	}
}

// reSGRParams is one SGR sequence with its parameters, for the mono check:
// every code the mono deck emits must be a weight attribute, never a colour.
var reSGRParams = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// The mono theme's house rule (no colour codes — the weight ladder only):
// the deck's SGR must be faint, bold and their resets, and its fbm fields
// must wear the mono glyph skins (a ▓-free, ▒-only colour deck has no ░).
func TestSplashMonoNoColour(t *testing.T) {
	prev := current
	applyTheme(monoScheme())
	defer applyTheme(prev)

	c := newCassette()
	got := c.Render(splashFrame{w: 92, h: 32})
	for _, m := range reSGRParams.FindAllStringSubmatch(got, -1) {
		for _, p := range strings.Split(m[1], ";") {
			switch p {
			case "0", "1", "2", "22", "23", "": // reset (bare or 0), bold, faint and their negations
			default:
				t.Fatalf("the mono deck emitted a colour SGR %q", m[0])
			}
		}
	}
	if !strings.ContainsRune(stripANSI(got), '░') {
		t.Fatal("the mono deck should wear the glyph skin (a ░ mottle), not the colour skin's constant ▒")
	}
}

// Renders must be a pure function of the input frames: two fresh instances
// fed the same sequence draw identical frames (the visualizers'
// TestVisualizersDeterministic, for the splash).
func TestSplashDeterministic(t *testing.T) {
	run := func() string {
		c := newCassette()
		var out strings.Builder
		for i := 0; i < 130; i++ {
			out.WriteString(c.Render(splashFrame{w: 80, h: 24}))
		}
		return out.String()
	}
	if a, b := run(), run(); a != b {
		t.Fatal("two fresh instances produced different frames for the same input")
	}
}

// The cassette's themable slots (Alister, 2026-12-19): the label's writing
// and the deck's UI text take the scheme's semantic colours, while every
// material entry — the paper, the stripe-less fields, the tape, the window,
// the hubs, the deck plastic and the off buttons — keeps the piece's own
// reference hex.
func TestCassetteColor(t *testing.T) {
	s := scheme{
		accent:       lipgloss.Color("#010000"),
		visual:       lipgloss.Color("#020000"),
		dim:          lipgloss.Color("#030000"),
		warn:         lipgloss.Color("#040000"),
		bad:          lipgloss.Color("#050000"),
		spectrumHigh: lipgloss.Color("#060000"),
	}
	tests := []struct {
		name string
		idx  int
		want color.Color
	}{
		{"stripe row 1", labelBase + 2, s.accent},
		{"stripe row 2", labelBase + 3, s.spectrumHigh},
		{"stripe row 3 and the A glyph", labelBase + 4, s.accent},
		{"C60", labelBase + 5, s.dim},
		{"mix name", labelBase + 6, s.visual},
		{"SIDE A", uiBase, s.accent},
		{"NR TYPE I and COUNT", uiBase + 1, s.dim},
		{"alarm", uiBase + 2, s.bad},
		{"go lamp and PLAY", uiBase + 3, s.visual},
		{"caution lamp and counter", uiBase + 4, s.warn},
		{"off buttons stay material", uiBase + 5, cassetteHexes[uiBase+5]},
		{"label field stays material", labelBase, cassetteHexes[labelBase]},
		{"label dark field stays material", labelBase + 1, cassetteHexes[labelBase+1]},
		{"wound tape stays material", tapeBase + 1, cassetteHexes[tapeBase+1]},
		{"hubs stay material", hubBase, cassetteHexes[hubBase]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cassetteColor(s, tt.idx); got != tt.want {
				t.Errorf("cassetteColor(s, %d) = %v, want %v", tt.idx, got, tt.want)
			}
		})
	}
}

// applyTheme must feed cassetteColor into the splash's per-entry styles —
// the resolver alone changes nothing — and the mono ladder must stay
// untouched by it: mono emits no colour codes at all, so the themed slots
// fall back to weight like every other entry.
func TestApplyThemeCassetteWiring(t *testing.T) {
	old := current
	defer applyTheme(old)

	s := darkScheme()
	s.accent = lipgloss.Color("#010000")
	s.visual = lipgloss.Color("#020000")
	s.dim = lipgloss.Color("#030000")
	applyTheme(s)
	if got := cassetteStyles[labelBase+4].GetForeground(); got != s.accent {
		t.Errorf("the A glyph's style: got foreground %v, want the scheme accent %v", got, s.accent)
	}
	if got := cassetteStyles[labelBase].GetForeground(); got != cassetteHexes[labelBase] {
		t.Errorf("the label field's style: got foreground %v, want the reference hex %v", got, cassetteHexes[labelBase])
	}

	applyTheme(monoScheme())
	frame := newCassette().Render(splashFrame{w: 80, h: 24})
	if strings.Contains(frame, "\x1b[38") {
		t.Fatal("the mono splash emitted a foreground colour code; the weight ladder is the only skin")
	}
}
