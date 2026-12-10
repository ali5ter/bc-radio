package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/ali5ter/bc-radio/internal/contract"
)

// The first sweep is drawn half a minute out, ±5 s (Alister's "a little
// more often", 2026-12-10, over the issue's minute): the jitter keeps the
// flourish off any beat the eye could learn.
func TestSweepGapRange(t *testing.T) {
	t.Setenv("BC_RADIO_SWEEP_EVERY", "") // the summon override must not leak in
	app, _, _ := newTestApp()
	if app.sweepNext < 25*time.Second || app.sweepNext >= 35*time.Second {
		t.Fatalf("first sweep at %v; want within [25s, 35s)", app.sweepNext)
	}
}

// Once a sweep has cleared the fill and its tail, the schedule draws the
// next departure a gap out on the same clock.
func TestSweepAdvanceReschedules(t *testing.T) {
	app, _, _ := newTestApp()
	app.width = 100

	app.sweepClock = app.sweepNext + sweepCross + time.Duration(headerRows)*sweepStagger
	app.advanceSweep()
	if got := app.sweepNext - app.sweepClock; got < 25*time.Second || got >= 35*time.Second {
		t.Fatalf("next gap = %v; want within [25s, 35s)", got)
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

// dashRun: a plain quiet rule before the sweep departs and after its row
// has finished; while it runs, the ramp's colours join the lit window —
// on every dashed run of every header row. The rows cascade: at a clock
// where row 0 is lit, row 5 (five staggers later) is still plain. The
// glyph run is always exactly n cells wide, sweep or no.
func TestHeaderFill(t *testing.T) {
	app, _, _ := newTestApp()
	const n = 40
	dashes := strings.Repeat("─", n)

	if got := app.dashRun(0, 48, 0); got != "" {
		t.Errorf("dashRun of zero cells = %q; want empty", got)
	}

	plain := app.dashRun(0, 48, n) // sweepNext is half a minute out
	if stripANSI(plain) != dashes {
		t.Fatalf("plain run = %q; want %d dashes", stripANSI(plain), n)
	}

	app.sweepClock = app.sweepNext + sweepCross*6/10 // head over the dash run
	lit := app.dashRun(0, 48, n)
	if stripANSI(lit) != dashes {
		t.Fatalf("sweeping run = %q; want the same %d dashes", stripANSI(lit), n)
	}
	if lit == plain {
		t.Error("a running sweep rendered identically to the plain rule; the ramp is invisible")
	}
	// The cascade: row 5 departs five staggers later; at this clock its
	// elapsed is negative, so its run is still plain.
	if got := app.dashRun(5, 48, n); got != plain {
		t.Error("row 5 lit while row 0 is mid-crossing; the stagger cascade is missing")
	}
	// A dash run off to the right (the info rows' trailing pair) lights as
	// the head reaches it, late in the crossing.
	app.width = 120
	app.sweepClock = app.sweepNext + sweepCross*9/10
	if got := app.dashRun(0, 118, 2); got == styleDim.Render("──") {
		t.Error("the trailing pair never lit late in the crossing")
	}

	app.sweepClock = app.sweepNext + sweepCross // row 0 finished: plain again
	if got := app.dashRun(0, 48, n); got != plain {
		t.Errorf("finished sweep = %q; want the plain rule back", stripANSI(got))
	}
}

// The ramp's steps: dim through visual to accent, bold at the head.
func TestSweepStepStyle(t *testing.T) {
	for _, tc := range []struct {
		f    float64
		want string
	}{
		{0.1, styleVisual.Render("─")}, // no dim step: the lit run must read
		{0.5, styleAccent.Render("─")},
		{0.9, styleAccent.Render("─")},
		{1.0, styleAccentB.Render("─")},
	} {
		if got := sweepStepStyle(tc.f).Render("─"); got != tc.want {
			t.Errorf("sweepStepStyle(%v) rendered %q; want %q", tc.f, got, tc.want)
		}
	}
}

// BC_RADIO_SWEEP_EVERY summons the sweep for verification on a real
// terminal: a fixed cadence, and "0s" departs at once (and re-departs as
// each crossing finishes, so the flourish is impossible to miss).
func TestSweepEnvSummon(t *testing.T) {
	t.Setenv("BC_RADIO_SWEEP_EVERY", "0s")
	app, _, _ := newTestApp()
	if app.sweepNext != 0 {
		t.Fatalf("sweepNext = %v with BC_RADIO_SWEEP_EVERY=0s; want an immediate departure", app.sweepNext)
	}

	t.Setenv("BC_RADIO_SWEEP_EVERY", "7s")
	app2, _, _ := newTestApp()
	if app2.sweepNext != 7*time.Second {
		t.Fatalf("sweepNext = %v with BC_RADIO_SWEEP_EVERY=7s; want 7s", app2.sweepNext)
	}

	t.Setenv("BC_RADIO_SWEEP_EVERY", "nonsense")
	app3, _, _ := newTestApp() // an unparsable value falls back to the jittered half minute
	if app3.sweepNext < 25*time.Second || app3.sweepNext >= 35*time.Second {
		t.Fatalf("sweepNext = %v with an unparsable override; want the jittered half minute", app3.sweepNext)
	}
}
