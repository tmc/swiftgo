//go:build darwin

package foundation

import (
	"fmt"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

// The default user is longer than a small string, so the component strategy
// that carries it holds heap storage, and the parsed URL shows it only if the
// builder read its argument: the loose strategy parses parseBuilderBare as
// itself.
const (
	parseBuilderUser = "a-default-user-long-enough-for-heap"
	parseBuilderBare = "https://h.example.com/a/path"
	parseBuilderWant = "https://" + parseBuilderUser + "@h.example.com/a/path"
)

// parseBuilderOption builds .defaultValue(parseBuilderUser).
func parseBuilderOption(t *testing.T) *URLParseStrategyComponentParseStrategyString {
	t.Helper()
	o, err := lib.URLParseStrategyComponentParseStrategyStringDefaultValue(parseBuilderUser)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// TestURLParseStrategyBuilderOwnership checks the convention the eight
// URL.ParseStrategy builders bind,
// (@in_guaranteed ComponentParseStrategy<C>, @in_guaranteed URL.ParseStrategy)
// -> @out URL.ParseStrategy: the builder borrows its option and its receiver
// and answers a new strategy the caller owns and must Close. It also checks
// the component factory: .defaultValue moves its String into the enum, which
// owns it until Close.
//
// User is the builder weighed here because its option carries a heap String
// and the eight bodies are emitted by one path. A borrowed option the binding
// wrongly destroyed, or a payload the factory released after storing it, is
// freed storage read on the next cycle; the parsed URL, which spells the
// default user, is the witness. A strategy the caller never releases keeps a
// fresh option's String alive per cycle, which the footprint sees: the
// "unreleased" subtest requires that it does.
func TestURLParseStrategyBuilderOwnership(t *testing.T) {
	loose := parseOwnershipStrategy(t, false)
	defer loose.Close()
	parsesBare := func(t *testing.T) {
		t.Helper()
		u, err := loose.Parse(parseBuilderBare)
		if err != nil || u == nil {
			t.Fatalf("loose Parse(%q) = %v, %v", parseBuilderBare, u, err)
		}
		defer u.Close()
		if got, err := u.AbsoluteString(); err != nil || got != parseBuilderBare {
			t.Fatalf("loose Parse(%q) = %q, %v; want the input", parseBuilderBare, got, err)
		}
	}
	parsesBare(t)

	// build answers loose.user(option).parse(parseBuilderBare), and releases
	// the new strategy unless leak is set, in which case it frees only the Go
	// storage and leaves the Swift value, and the String it retains, alive.
	build := func(option *URLParseStrategyComponentParseStrategyString, leak bool) error {
		ps, err := loose.User(option)
		if err != nil {
			return err
		}
		u, err := ps.Parse(parseBuilderBare)
		if leak {
			ps.value.Discard()
		} else if cerr := ps.Close(); cerr != nil {
			return cerr
		}
		if err != nil {
			return err
		}
		got, err := u.AbsoluteString()
		if cerr := u.Close(); cerr != nil {
			return cerr
		}
		if err != nil {
			return err
		}
		if got != parseBuilderWant {
			return fmt.Errorf("user(_:).parse(_:) = %q, want %q", got, parseBuilderWant)
		}
		return nil
	}
	cycle := func(t *testing.T, leak bool) {
		option := parseBuilderOption(t)
		err := build(option, leak)
		if cerr := option.Close(); cerr != nil {
			t.Fatal(cerr)
		}
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("reused", func(t *testing.T) {
		option := parseBuilderOption(t)
		defer option.Close()
		for i := 0; i < 2000; i++ {
			if err := build(option, false); err != nil {
				t.Fatalf("cycle %d: %v", i, err)
			}
		}
		parsesBare(t)
	})

	t.Run("balance", func(t *testing.T) {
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

	// unreleased is the tooth for the answer's ownership, stated as a red:
	// the same footprint judgment that passes the balanced loop must fail a
	// loop that never releases the strategy the builder answered.
	t.Run("unreleased", func(t *testing.T) {
		var r recordingReporter
		r.T = t
		floor, per := swiftgen.Footprint(&r, 8000, func(n int) {
			for range n {
				cycle(t, true)
			}
		})
		if r.errors == 0 {
			t.Fatalf("not releasing the answer passed the footprint: floor=%d per-window=%v", floor, per)
		}
		t.Logf("not releasing the answer is red: floor=%d per-window=%v", floor, per)
	})
}
