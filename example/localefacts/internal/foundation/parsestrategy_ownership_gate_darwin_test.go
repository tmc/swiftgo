//go:build darwin

package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The parse inputs are longer than a small string, so each travels as heap
// storage the binding must release, and so does the URL the good one answers.
// The strict style requires every component and the bad input has no user,
// port, query or fragment, so it throws; the loose style requires none.
const (
	parseOwnershipGood = "https://ann:pw@h.example.com:8443/a/long/enough/path?q=1#frag"
	parseOwnershipBad  = "https://h.example.com/a/path/long/enough/to/live/on/the/heap"
)

// parseOwnershipStrategy builds a style with every option .always (strict)
// or .never (loose), reads its parse strategy and closes the style.
func parseOwnershipStrategy(t *testing.T, strict bool) *URLParseStrategy {
	t.Helper()
	component := lib.URLFormatStyleComponentDisplayOptionNever
	host := lib.URLFormatStyleHostDisplayOptionNever
	if strict {
		component = lib.URLFormatStyleComponentDisplayOptionAlways
		host = lib.URLFormatStyleHostDisplayOptionAlways
	}
	var opts []*URLFormatStyleComponentDisplayOption
	for range 7 {
		o, err := component()
		if err != nil {
			t.Fatal(err)
		}
		opts = append(opts, o)
	}
	h, err := host()
	if err != nil {
		t.Fatal(err)
	}
	style, err := lib.NewURLFormatStyle(opts[0], opts[1], opts[2], h, opts[3], opts[4], opts[5], opts[6])
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range opts {
		if err := o.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	ps, err := style.ParseStrategy()
	if cerr := style.Close(); cerr != nil {
		t.Fatal(cerr)
	}
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

// parseOwnershipThrows parses the bad input with a strict strategy and
// requires a Swift throw and no value.
func parseOwnershipThrows(t *testing.T, strict *URLParseStrategy) {
	t.Helper()
	u, err := strict.Parse(parseOwnershipBad)
	var thrown *swiftruntime.SwiftError
	if !errors.As(err, &thrown) || u != nil {
		t.Fatalf("strict Parse(%q) = %v, %v; want a Swift throw and no value", parseOwnershipBad, u, err)
	}
}

// parseOwnershipParses parses the good input with a loose strategy and
// checks the answer; leak, when set, retains a copy of the answer's storage
// that nothing releases, which is the control's one deliberate leak.
func parseOwnershipParses(t *testing.T, loose *URLParseStrategy, leak bool) {
	t.Helper()
	u, err := loose.Parse(parseOwnershipGood)
	if err != nil || u == nil {
		t.Fatalf("loose Parse(%q) = %v, %v", parseOwnershipGood, u, err)
	}
	if leak {
		leaked, err := swiftruntime.NewManagedValue(u.value.Type())
		if err != nil {
			t.Fatal(err)
		}
		if err := leaked.InitializeCopy(u.value.Pointer()); err != nil {
			leaked.Discard()
			t.Fatal(err)
		}
		leaked.Discard()
	}
	got, err := u.AbsoluteString()
	if cerr := u.Close(); cerr != nil {
		t.Fatal(cerr)
	}
	if err != nil || got != parseOwnershipGood {
		t.Fatalf("parsed absoluteString = %q, %v; want %q", got, err, parseOwnershipGood)
	}
}

// TestURLParseStrategyOwnership checks the conventions ParseStrategy and
// Parse bind. The getter borrows the style (@in_guaranteed) and answers an
// owned strategy (@out). Parse borrows the String and the strategy and
// answers an owned URL through x8 -- or throws, and then the callee has not
// initialized that storage, so the binding must discard it without a
// destroy and must release the error box exactly once.
//
// A destroy of the uninitialized answer on a throw releases whatever the
// storage held, and the strategies here are reused across every cycle, so
// such a fault surfaces within the loop. A strategy the binding wrongly
// handed over to be consumed is freed on the first cycle and read on the
// next. An answer or an error box never released leaves an allocation behind
// per cycle, which Balance sees against a control that leaks one parsed URL
// per cycle.
func TestURLParseStrategyOwnership(t *testing.T) {
	t.Run("reused", func(t *testing.T) {
		strict := parseOwnershipStrategy(t, true)
		defer strict.Close()
		loose := parseOwnershipStrategy(t, false)
		defer loose.Close()
		before, err := loose.HashValue()
		if err != nil {
			t.Fatal(err)
		}
		for range 2000 {
			parseOwnershipThrows(t, strict)
			parseOwnershipParses(t, loose, false)
		}
		after, err := loose.HashValue()
		if err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("loose strategy after 2000 parses: hashValue = %d, want %d", after, before)
		}
	})

	t.Run("balance", func(t *testing.T) {
		cycle := func(t *testing.T, leak bool) {
			strict := parseOwnershipStrategy(t, true)
			loose := parseOwnershipStrategy(t, false)
			parseOwnershipThrows(t, strict)
			parseOwnershipParses(t, loose, leak)
			if err := strict.Close(); err != nil {
				t.Fatal(err)
			}
			if err := loose.Close(); err != nil {
				t.Fatal(err)
			}
		}
		swiftgen.Balance(t, 8000, func(n int) {
			for range n {
				cycle(t, false)
			}
		}, func(n int) {
			for range n {
				cycle(t, true)
			}
		})
	})
}
