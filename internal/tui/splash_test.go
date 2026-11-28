package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// The layout does no further sizing: a frame must land exactly w × h for
// every region it could be allotted, including the degenerate small ones
// (the visualizers' TestRenderDimensions, for the splash).
func TestSplashDimensions(t *testing.T) {
	sizes := [][2]int{{80, 24}, {40, 10}, {15, 8}, {8, 3}, {5, 1}}
	for _, s := range sizes {
		for _, f := range []splashFrame{
			{w: s[0], h: s[1]},                        // the mystery wind (no walk)
			{w: s[0], h: s[1], done: 9, total: 17},    // a reported walk
			{w: s[0], h: s[1], done: 123, total: 456}, // a wide counter
		} {
			w, h := lipgloss.Size(newCassette().Render(f))
			if w != s[0] || h != s[1] {
				t.Errorf("splash at %dx%d: got %dx%d", s[0], s[1], w, h)
			}
		}
	}
}

// The counter is the walk's true count, no easing: the deck says what is
// actually so on the very first frame, and the mystery wind shows the
// unknowable.
func TestSplashCounterTruth(t *testing.T) {
	if got := stripANSI(newCassette().Render(splashFrame{w: 80, h: 14, done: 9, total: 17})); !strings.Contains(got, "09/17") {
		t.Fatalf("a 9/17 walk should read 09/17 in the deck, got:\n%s", got)
	}
	if got := stripANSI(newCassette().Render(splashFrame{w: 80, h: 14})); !strings.Contains(got, "···/···") {
		t.Fatalf("a walk without a total should read ···/··· in the deck, got:\n%s", got)
	}
}

// windowHalf counts the field's non-space cells in one half of the window —
// the pack's area, so a bigger spool reads as more cells.
func windowHalf(t *testing.T, c *cassette, f splashFrame, right bool) int {
	t.Helper()
	lay, ok := c.layout(f.w, f.h)
	if !ok {
		t.Fatal("the test size must hold a shell")
	}
	var n int
	for row := lay.winY0 / 2; row < (lay.winY0+lay.winH)/2; row++ {
		for x := lay.winX0; x < lay.winX0+lay.winW; x++ {
			if right && x < lay.winX0+lay.winW/2 {
				continue
			}
			if !right && x >= lay.winX0+lay.winW/2 {
				continue
			}
			if c.grid[row*f.w+x] != ' ' {
				n++
			}
		}
	}
	return n
}

// The reels respond to the walk: the supply spool unspools as the takeup
// winds, so a finished walk leaves the right spool packed and the left
// nearly bare (and a restarted walk the reverse). The counter is the truth;
// the spools are the picture of it.
func TestSplashSpoolWind(t *testing.T) {
	finished := newCassette()
	for i := 0; i < 600; i++ { // ten seconds: the wind settles at 1
		finished.Render(splashFrame{w: 80, h: 24, done: 20, total: 20})
	}
	if l, r := windowHalf(t, finished, splashFrame{w: 80, h: 24, done: 20, total: 20}, false),
		windowHalf(t, finished, splashFrame{w: 80, h: 24, done: 20, total: 20}, true); r <= l {
		t.Fatalf("a finished walk packs the takeup reel: left %d, right %d", l, r)
	}
	bare := newCassette()
	for i := 0; i < 600; i++ { // the walk has read nothing yet
		bare.Render(splashFrame{w: 80, h: 24, done: 0, total: 20})
	}
	if l, r := windowHalf(t, bare, splashFrame{w: 80, h: 24, done: 0, total: 20}, false),
		windowHalf(t, bare, splashFrame{w: 80, h: 24, done: 0, total: 20}, true); l <= r {
		t.Fatalf("an empty walk packs the supply reel: left %d, right %d", l, r)
	}
}

// TestSplashPauseFreeze pins the house pause cue against the deck's clocks,
// like the visualizers' do: a paused Render holds every clock, so the frame
// is byte-identical to the last one, and a resumed one moves again.
func TestSplashPauseFreeze(t *testing.T) {
	c := newCassette()
	var last string
	for i := 0; i < 120; i++ {
		last = c.Render(splashFrame{w: 80, h: 24, done: 9, total: 17})
	}
	f := splashFrame{w: 80, h: 24, done: 9, total: 17}
	f.paused = true
	frozen := c.Render(f)
	if frozen != last {
		t.Fatal("a paused frame must hold the clocks, byte for byte")
	}
	if got := c.Render(f); got != frozen {
		t.Fatal("repeated paused frames must be identical")
	}
	// The resumed clocks must move the deck. Its motion is quantized (the
	// hub teeth are a handful of cells, the idle turn slow), so a single
	// frame at a phase boundary may raster identically — a burst must not.
	moves := false
	for i := 0; i < 30; i++ {
		if got := c.Render(splashFrame{w: 80, h: 24, done: 9, total: 17}); got != frozen {
			moves = true
			break
		}
	}
	if !moves {
		t.Fatal("the resumed clocks must move the reels")
	}
}

// The mystery wind keeps the deck alive with an unknown position: a slow
// forward wind, then a fast rewind — the issue's "cassette tape rewinding"
// — so frames over the loop differ, and the lamp reads the direction.
func TestSplashMysteryMoves(t *testing.T) {
	c := newCassette()
	seen := map[string]bool{}
	for i := 0; i < 1300; i++ { // just over a whole wind + rewind loop
		seen[c.Render(splashFrame{w: 80, h: 24})] = true
		if i == 60 {
			if got := stripANSI(c.Render(splashFrame{w: 80, h: 24})); !strings.Contains(got, "WINDING") {
				t.Fatalf("mid-wind the lamp should read WINDING, got:\n%s", got)
			}
		}
	}
	if len(seen) < 5 {
		t.Fatalf("the mystery wind drew only %d distinct frames in a whole loop; the deck must move", len(seen))
	}
}

// The progress bar over the tape position fills as the walk advances: a
// further-along walk leaves more of the bar lit (settled, so only the
// position differs).
func TestSplashBarTracksProgress(t *testing.T) {
	bar := func(done int) int {
		c := newCassette()
		for i := 0; i < 300; i++ {
			c.Render(splashFrame{w: 80, h: 24, done: done, total: 17})
		}
		lines := strings.Split(stripANSI(c.Render(splashFrame{w: 80, h: 24, done: done, total: 17})), "\n")
		return strings.Count(lines[len(lines)-1], "█")
	}
	if got, less := bar(9), bar(1); got <= less {
		t.Fatalf("a 9/17 walk lit %d bar cells, a 1/17 lit %d — the bar must fill with the walk", got, less)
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
			f := splashFrame{w: 80, h: 24}
			if i > 40 { // a walk that starts, advances and stalls
				f.done = (i - 40) / 10
				f.total = 17
			}
			out.WriteString(c.Render(f))
		}
		return out.String()
	}
	if a, b := run(), run(); a != b {
		t.Fatal("two fresh instances produced different frames for the same input")
	}
}
