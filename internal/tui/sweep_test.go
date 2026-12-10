package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/ali5ter/bc-radio/internal/contract"
)

// The first sweep is drawn a minute out, ±10 s (issue #18): the jitter
// keeps the flourish off any beat the eye could learn.
func TestSweepGapRange(t *testing.T) {
	app, _, _ := newTestApp()
	if app.sweepNext < 50*time.Second || app.sweepNext >= 70*time.Second {
		t.Fatalf("first sweep at %v; want within [50s, 70s)", app.sweepNext)
	}
}

// Once a sweep has cleared the fill and its tail, the schedule draws the
// next departure a gap out on the same clock.
func TestSweepAdvanceReschedules(t *testing.T) {
	app, _, _ := newTestApp()
	app.width = 100 // fill = 100 - wordmarkWidth
	fill := 100 - wordmarkWidth

	app.sweepClock = app.sweepNext + sweepRun(fill) // the run has just cleared
	app.advanceSweep()
	if got := app.sweepNext - app.sweepClock; got < 50*time.Second || got >= 70*time.Second {
		t.Fatalf("next gap = %v; want within [50s, 70s)", got)
	}

	// Mid-run and before departure the schedule holds.
	hold := app.sweepNext
	app.sweepClock += time.Second
	app.advanceSweep()
	if app.sweepNext != hold {
		t.Errorf("advanceSweep mid-gap rescheduled: %v → %v", hold, app.sweepNext)
	}
}

// The pause cue covers the sweep: a paused app holds the sweep clock, an
// idle or playing one advances it (the house freeze, layout.go sample()).
func TestSweepFreezesWhenPaused(t *testing.T) {
	app, lp, _ := newTestApp()

	_, _ = app.Update(tickMsg{}) // idle: the clock moves
	if app.sweepClock == 0 {
		t.Fatal("an idle tick did not advance the sweep clock")
	}

	lp.setState(contract.State{Track: track("A")}) // loaded, not playing: paused
	before := app.sweepClock
	_, _ = app.Update(tickMsg{})
	_, _ = app.Update(tickMsg{})
	if app.sweepClock != before {
		t.Fatalf("paused ticks moved the sweep clock: %v → %v", before, app.sweepClock)
	}

	lp.setState(contract.State{Track: track("A"), Playing: true})
	_, _ = app.Update(tickMsg{})
	if app.sweepClock == before {
		t.Fatal("resuming playback left the sweep clock held")
	}
}

// headerFill: a plain quiet rule before the sweep departs and after it
// clears; while it runs, the ramp's colours join the fill. The glyph run
// is always exactly the fill wide, sweep or no.
func TestHeaderFill(t *testing.T) {
	app, _, _ := newTestApp()
	const fill = 40
	dashes := strings.Repeat("─", fill)

	if got := app.headerFill(0); got != "" {
		t.Errorf("headerFill(0) = %q; want empty", got)
	}

	plain := app.headerFill(fill) // sweepNext is a minute out
	if stripANSI(plain) != dashes {
		t.Fatalf("plain fill = %q; want %d dashes", stripANSI(plain), fill)
	}

	app.sweepClock = app.sweepNext + 500*time.Millisecond // head at cell 20
	lit := app.headerFill(fill)
	if stripANSI(lit) != dashes {
		t.Fatalf("sweeping fill = %q; want the same %d dashes", stripANSI(lit), fill)
	}
	if lit == plain {
		t.Error("a running sweep rendered identically to the plain rule; the ramp is invisible")
	}

	app.sweepClock = app.sweepNext + sweepRun(fill) // cleared: head past fill+tail
	if got := app.headerFill(fill); got != plain {
		t.Errorf("cleared sweep = %q; want the plain rule back", stripANSI(got))
	}
}

// The ramp's steps: dim through visual to accent, bold at the head.
func TestSweepStepStyle(t *testing.T) {
	for _, tc := range []struct {
		f    float64
		want string
	}{
		{0.1, styleDim.Render("─")},
		{0.5, styleVisual.Render("─")},
		{0.9, styleAccent.Render("─")},
		{1.0, styleAccentB.Render("─")},
	} {
		if got := sweepStepStyle(tc.f).Render("─"); got != tc.want {
			t.Errorf("sweepStepStyle(%v) rendered %q; want %q", tc.f, got, tc.want)
		}
	}
}
