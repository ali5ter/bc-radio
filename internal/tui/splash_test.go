package tui

import (
	"fmt"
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
