//go:build darwin

package foundation

import (
	"fmt"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

// TestURLFormatStyleBuilderOwnership checks the convention the eight
// URL.FormatStyle builders bind, measured in SIL as
// (@in_guaranteed Option, @in_guaranteed URL.FormatStyle) -> @out URL.FormatStyle:
// the builder borrows its option and its receiver, and answers a new style the
// caller owns and must Close.
//
// Host is the builder weighed here because its option can hold heap storage,
// a Set of strings, and the eight bodies are emitted by one path. A borrowed
// option or receiver the binding wrongly destroyed is a release too many on
// storage reused for every cycle, so the option's description and the
// receiver's own format, read after the loop, are the witnesses. An answer the
// caller never releases keeps a fresh option's storage alive per cycle, which
// the footprint sees: the "unreleased" subtest requires that it does.
func TestURLFormatStyleBuilderOwnership(t *testing.T) {
	always, err := lib.URLFormatStyleComponentDisplayOptionAlways()
	if err != nil {
		t.Fatal(err)
	}
	defer always.Close()
	never, err := lib.URLFormatStyleComponentDisplayOptionNever()
	if err != nil {
		t.Fatal(err)
	}
	defer never.Close()
	hostAlways, err := lib.URLFormatStyleHostDisplayOptionAlways()
	if err != nil {
		t.Fatal(err)
	}
	defer hostAlways.Close()
	u, err := lib.NewURLWithString(formatStyleOwnershipURL)
	if err != nil || u == nil {
		t.Fatalf("URL(string:) = %v, %v", u, err)
	}
	defer u.Close()

	// base shows the host in full, so only the builder's option can drop
	// "www" from the answer: a builder that ignored its argument answers
	// formatStyleOwnershipURL.
	base, err := lib.NewURLFormatStyle(always, never, never, hostAlways, always, always, always, always)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	if got, err := base.Format(u); err != nil || got != formatStyleOwnershipURL {
		t.Fatalf("base Format = %q, %v, want %q", got, err, formatStyleOwnershipURL)
	}

	// build answers base.host(host).format(u), and releases the new style
	// unless leak is set, in which case it frees only the Go storage and
	// leaves the Swift value, and whatever it retains, alive.
	build := func(host *URLFormatStyleHostDisplayOption, leak bool) error {
		style, err := base.Host(host)
		if err != nil {
			return err
		}
		got, err := style.Format(u)
		if leak {
			style.value.Discard()
		} else if cerr := style.Close(); cerr != nil {
			return cerr
		}
		if err != nil {
			return err
		}
		if got != formatStyleOwnershipWant {
			return fmt.Errorf("host(_:).format(_:) = %q, want %q", got, formatStyleOwnershipWant)
		}
		return nil
	}
	cycle := func(t *testing.T, leak bool) {
		host := formatStyleOwnershipHost(t)
		err := build(host, leak)
		if cerr := host.Close(); cerr != nil {
			t.Fatal(cerr)
		}
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("reused", func(t *testing.T) {
		host := formatStyleOwnershipHost(t)
		defer host.Close()
		before, err := host.Description()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2000; i++ {
			if err := build(host, false); err != nil {
				t.Fatalf("cycle %d: %v", i, err)
			}
		}
		after, err := host.Description()
		if err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("host option after 2000 builds: description = %q, want %q", after, before)
		}
		if got, err := base.Format(u); err != nil || got != formatStyleOwnershipURL {
			t.Fatalf("receiver after 2000 builds: Format = %q, %v, want %q", got, err, formatStyleOwnershipURL)
		}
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
	// loop that never releases the style the builder answered.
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

// recordingReporter counts Errorf calls instead of failing the test, so a
// gate can require that a footprint judgment fails.
type recordingReporter struct {
	*testing.T
	errors int
}

func (r *recordingReporter) Errorf(format string, args ...any) {
	r.errors++
	r.T.Logf("recorded: "+format, args...)
}
