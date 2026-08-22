//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"math"
	"testing"
	"time"
)

// T39 controls the four remaining instances of the register-file defect that
// docs/specs/render-harness-requalification-2026-08-21.md enumerates but did
// not repair. probeMsgSend appends every argument to one integer sequence and
// returns x0; the arm64 procedure call standard passes floating-point
// arguments in v0-v7 and returns them in v0-v3.
//
// Each selector gets its OWN control here, and none is repaired on the
// strength of the pattern. A shared cause is a reason to look, not a licence
// to assume: the 22 probes failing across t10/t13/t16/t17/t21/t23 remain a
// hypothesis with a strong prior until a control turns each into a result.
//
// Every test below compares the two dispatch paths against an INDEPENDENT
// expectation — Go's own clock, or the geometry that was requested — so that
// "the two paths disagree" cannot be mistaken for "the corrected path is
// right".

// TestT39DoubleReturn controls the return-value instance:
// -[NSDate timeIntervalSinceReferenceDate] returns a Double in v0, and
// t21PressAt reinterprets probeMsgSend's x0 as a float64.
//
// The independent expectation is Go's own clock. Swift's reference date is
// 2001-01-01 UTC, so the two must agree to within a second.
func TestT39DoubleReturn(t *testing.T) {
	onMain(t, func(t testT) {
		reference := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
		want := time.Now().Sub(reference).Seconds()

		sel := probeSel("timeIntervalSinceReferenceDate")
		class := probeGetClass("NSDate")
		viaV0 := probeMsgSendDouble(class, sel, nil, nil)
		rawX0 := probeMsgSend(class, sel)
		viaX0 := math.Float64frombits(uint64(rawX0))

		t.Logf("timeIntervalSinceReferenceDate: Go clock says %.1f; v0 reads %.1f; x0 reinterpreted reads %g",
			want, viaV0, viaX0)

		if math.Abs(viaV0-want) > 1 {
			t.Fatalf("the v0 read disagrees with Go's clock: %.3f vs %.3f", viaV0, want)
		}
		if math.Abs(viaX0-want) <= 1 {
			t.Fatalf("the x0 reinterpretation also matched the clock (%g); this control cannot "+
				"distinguish the register files and proves nothing", viaX0)
		}
	})
}

// TestT39DoubleArgument controls the argument instance:
// -[NSDate dateWithTimeIntervalSinceNow:] takes a Double in v0. The interval
// is what t10WindowForHost uses to bound its run-loop pump, so a garbage value
// there means the pump's duration is unknown rather than 0.3s.
//
// The independent expectation is the requested offset, read back through the
// v0-correct reader that TestT39DoubleReturn just qualified.
func TestT39DoubleArgument(t *testing.T) {
	onMain(t, func(t testT) {
		const offset = 60.0
		class := probeGetClass("NSDate")
		sel := probeSel("dateWithTimeIntervalSinceNow:")
		read := probeSel("timeIntervalSinceReferenceDate")

		now := probeMsgSendDouble(class, probeSel("timeIntervalSinceReferenceDate"), nil, nil)

		correct := probeMsgSendABI(class, sel, nil, []float64{offset})
		if correct == 0 {
			t.Fatal("dateWithTimeIntervalSinceNow: returned nil through the corrected path")
		}
		gotCorrect := probeMsgSendDouble(correct, read, nil, nil) - now

		legacy := probeMsgSend(class, sel, float64(offset))
		gotLegacy := math.NaN()
		if legacy != 0 {
			gotLegacy = probeMsgSendDouble(legacy, read, nil, nil) - now
		}

		t.Logf("dateWithTimeIntervalSinceNow:(%.0f): corrected path yields %+.3fs; probeMsgSend yields %+.3fs",
			offset, gotCorrect, gotLegacy)

		if math.Abs(gotCorrect-offset) > 1 {
			t.Fatalf("the corrected path did not honour the requested interval: %+.3f, want %+.0f",
				gotCorrect, offset)
		}
		if math.Abs(gotLegacy-offset) <= 1 {
			t.Fatalf("probeMsgSend also honoured the interval (%+.3f); this control cannot "+
				"distinguish the register files and proves nothing", gotLegacy)
		}
	})
}

// TestT39RectArgument controls the window-geometry instance:
// -[NSWindow initWithContentRect:styleMask:backing:defer:] takes an NSRect in
// v0-v3. The independent expectation is the requested content size, read back
// from the created window through the v0-v3-correct rect reader.
func TestT39RectArgument(t *testing.T) {
	onMain(t, func(t testT) {
		const wantW, wantH = 320.0, 160.0
		sel := probeSel("initWithContentRect:styleMask:backing:defer:")
		frame := probeSel("frame")

		correct := probeMsgSendABI(probeMsgSend(probeGetClass("NSWindow"), probeSel("alloc")),
			sel, []uintptr{1, 2, 0}, []float64{100, 100, wantW, wantH})
		if correct == 0 {
			t.Fatal("NSWindow.initWithContentRect: returned nil through the corrected path")
		}
		defer t10WindowOrderOut(correct)
		_, _, cw, ch := probeMsgSendRect(correct, frame)

		legacy := probeMsgSend(probeMsgSend(probeGetClass("NSWindow"), probeSel("alloc")),
			sel, float64(100), float64(100), float64(wantW), float64(wantH),
			uintptr(1), uintptr(2), uintptr(0))
		lw, lh := math.NaN(), math.NaN()
		if legacy != 0 {
			defer t10WindowOrderOut(legacy)
			_, _, lw, lh = probeMsgSendRect(legacy, frame)
		}

		t.Logf("initWithContentRect:(%.0fx%.0f): corrected window frame is %.0fx%.0f; probeMsgSend window frame is %gx%g",
			wantW, wantH, cw, ch, lw, lh)

		// The frame is the window frame, so it exceeds the content rect by
		// the title bar. Width is unpadded; height grows by a small amount.
		if cw != wantW || ch < wantH || ch > wantH+64 {
			t.Fatalf("the corrected path did not honour the requested content rect: frame %.1fx%.1f, "+
				"want width %.0f and height in [%.0f, %.0f]", cw, ch, wantW, wantH, wantH+64)
		}
		if lw == cw && lh == ch {
			t.Fatalf("probeMsgSend produced the same window geometry (%gx%g); this control cannot "+
				"distinguish the register files and proves nothing", lw, lh)
		}
	})
}

// TestT39PointArgument controls the synthetic-click instance:
// +[NSEvent mouseEventWithType:location:...] takes an NSPoint in v0-v1 plus a
// Double timestamp and a Double pressure. t21PressAt passes all of them as
// integers, so the click coordinates are garbage.
//
// The independent expectation is the location that was requested, read back
// from the event through -locationInWindow (an NSPoint, returned in v0-v1).
func TestT39PointArgument(t *testing.T) {
	onMain(t, func(t testT) {
		const wantX, wantY = 40.0, 25.0
		class := probeGetClass("NSEvent")
		sel := probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:")
		loc := probeSel("locationInWindow")

		// NSEventTypeLeftMouseDown is 1. Integer arguments in order:
		// type, modifierFlags, windowNumber, context, eventNumber,
		// clickCount. Floating-point: location.x, location.y, timestamp,
		// pressure.
		correct := probeMsgSendABI(class, sel,
			[]uintptr{1, 0, 0, 0, 0, 1},
			[]float64{wantX, wantY, 0, 1})
		if correct == 0 {
			t.Fatal("NSEvent.mouseEventWithType: returned nil through the corrected path")
		}
		cx, cy, _, _ := probeMsgSendRect(correct, loc)

		legacy := probeMsgSend(class, sel,
			uintptr(1), float64(wantX), float64(wantY), uintptr(0), float64(0),
			uintptr(0), uintptr(0), uintptr(0), uintptr(1), float64(1))
		lx, ly := math.NaN(), math.NaN()
		if legacy != 0 {
			lx, ly, _, _ = probeMsgSendRect(legacy, loc)
		}

		t.Logf("mouseEventWithType:location:(%.0f,%.0f): corrected event reports (%.1f,%.1f); "+
			"probeMsgSend event reports (%g,%g)", wantX, wantY, cx, cy, lx, ly)

		if cx != wantX || cy != wantY {
			t.Fatalf("the corrected path did not honour the requested location: (%.1f,%.1f), want (%.0f,%.0f)",
				cx, cy, wantX, wantY)
		}
		if lx == cx && ly == cy {
			t.Fatalf("probeMsgSend produced the same location (%g,%g); this control cannot "+
				"distinguish the register files and proves nothing", lx, ly)
		}
	})
}
