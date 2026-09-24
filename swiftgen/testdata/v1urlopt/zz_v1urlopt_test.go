package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
)

// The Optional<Foundation.URL> result gate.
//
// The generated package's own differential already compares every witness of
// URL.baseURL and URLComponents.url against the Swift compiler. What it
// cannot state is the part of the (*URL, error) signature that has no Swift
// counterpart: which of the two nil answers means .none. That is this file.
//
// Two receivers are needed rather than one, and the reason is a measurement
// rather than a preference. Nothing in Go can build a Foundation.URL that
// HAS a base: every Foundation route to one --
// init?(string:relativeTo:), init(fileURLWithPath:relativeTo:),
// init?(dataRepresentation:relativeTo:) -- takes a Foundation.URL?
// PARAMETER, and an optional resilient struct as an argument is a different,
// unbound mechanism. So URL.baseURL can only ever answer .none here, and a
// differential built on it alone would compare "nil" against "nil" and pass
// for a getter that called nothing at all. URLComponents.url is the same
// shape -- a getter-only property of a resilient struct of the module
// answering Optional<URL> -- and it answers .some, which is what makes the
// .none row above refutable.

// v1urloptNonePath is a file URL built with no base. Its baseURL is .none.
const v1urloptNonePath = "/tmp/x/y.txt"

// v1urloptSomeString parses as URLComponents whose url is .some, and whose
// absoluteString is deliberately not "nil".
const v1urloptSomeString = "https://example.com/a/b?q=1"

// TestURLOptionalOwnedResultAgainstSwift is the differential: the two arms of
// the same getter shape, each against the same expression compiled by swiftc.
//
// The equal-answer trap is closed explicitly. Both arms render a String, and
// "nil" is a legal String, so a binding that answered .none for everything
// would satisfy an arm pair whose two expectations happened to agree. The two
// are therefore required to differ, which is the precedent
// docs/specs/owned-value-property-getters-2026-09-02.md set for a row whose
// expectation could be produced by doing nothing.
func TestURLOptionalOwnedResultAgainstSwift(t *testing.T) {
	requireImage(t)
	var none, some string
	swiftgen.Verify(t, swiftgen.Config{Module: "Foundation"}, []swiftgen.Case{
		{
			Name:  "URL.baseURL/none",
			Swift: `{ () -> String in if let b = URL(fileURLWithPath: "` + v1urloptNonePath + `").baseURL { return "\(b.absoluteString)" } else { return "nil" } }()`,
			Go: func() string {
				u, err := lib.NewURL(v1urloptNonePath)
				if err != nil {
					t.Fatalf("NewURL(%q): %v", v1urloptNonePath, err)
				}
				b, err := u.BaseURL()
				if err != nil {
					t.Fatalf("BaseURL: %v", err)
				}
				if b == nil {
					none = "nil"
				} else {
					none, err = b.AbsoluteString()
					if err != nil {
						t.Fatalf("AbsoluteString: %v", err)
					}
					if err := b.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if err := u.Close(); err != nil {
					t.Fatal(err)
				}
				return none
			},
		},
		{
			Name:  "URLComponents.url/some",
			Swift: `{ () -> String in if let c = URLComponents(string: "` + v1urloptSomeString + `"), let u = c.url { return "\(u.absoluteString)" } else { return "nil" } }()`,
			Go: func() string {
				c, err := lib.NewURLComponents(v1urloptSomeString)
				if err != nil {
					t.Fatalf("NewURLComponents(%q): %v", v1urloptSomeString, err)
				}
				if c == nil {
					t.Fatalf("NewURLComponents(%q) answered .none; this row cannot measure .some", v1urloptSomeString)
				}
				u, err := c.Url()
				if err != nil {
					t.Fatalf("Url: %v", err)
				}
				if u == nil {
					some = "nil"
				} else {
					some, err = u.AbsoluteString()
					if err != nil {
						t.Fatalf("AbsoluteString: %v", err)
					}
					if err := u.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if err := c.Close(); err != nil {
					t.Fatal(err)
				}
				return some
			},
		},
	})
	t.Logf("optional owned result work: none=%q some=%q", none, some)
	if none == "" || some == "" {
		t.Fatal("a row did not run, so nothing above was compared")
	}
	if none == some {
		t.Errorf("semantic mismatch: both arms answered %q, so a getter that always answered .none would satisfy this differential", none)
	}
}

// TestURLOptionalNoneIsNotAnError is the distinction the (*URL, error)
// signature demands and the differential cannot make: (nil, nil) means Swift
// answered .none, and a dead handle is an error rather than a second spelling
// of .none.
func TestURLOptionalNoneIsNotAnError(t *testing.T) {
	requireImage(t)
	u, err := lib.NewURL(v1urloptNonePath)
	if err != nil {
		t.Fatalf("NewURL(%q): %v", v1urloptNonePath, err)
	}
	b, err := u.BaseURL()
	if err != nil {
		t.Fatalf("BaseURL on a live value = (%v, %v), want (nil, nil) for .none", b, err)
	}
	if b != nil {
		_ = b.Close()
		t.Fatalf("semantic mismatch: BaseURL of a URL built with no base answered a value")
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = u.BaseURL()
	if b != nil {
		_ = b.Close()
		t.Fatal("semantic mismatch: BaseURL on a closed value answered a value")
	}
	if !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("semantic mismatch: BaseURL on a closed value = (nil, %v), want swiftcall.ErrClosed; "+
			"a binding that answered (nil, nil) here would spell a dead handle the way it spells Swift's .none", err)
	}
	t.Logf("optional none-versus-error work: none=(nil,nil) closed=%v", err)
}

// TestURLOptionalOwnershipBalances is the two-directional block-count gate
// for the optional getter, in both of its arms.
//
// The optional read allocates an Optional<URL> buffer on every call and, on
// .some, a second buffer for the payload copied out of it. The .none arm owes
// one destroy and the .some arm owes two, and neither debt is visible to the
// Go heap: [swiftgen.LiveBlocks] counts malloc blocks, which is what the leak
// is. The leaked direction is what makes the balanced one mean anything.
func TestURLOptionalOwnershipBalances(t *testing.T) {
	requireImage(t)
	const n = 256

	// Warm the lazy allocations the first call of each shape makes --
	// Foundation's own caches, the runtime's type records for URL and for
	// Optional<URL> -- so the measured loops differ in the destroys alone.
	for i := 0; i < 8; i++ {
		u, err := lib.NewURL(v1urloptNonePath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := u.BaseURL(); err != nil {
			t.Fatal(err)
		}
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
		c, err := lib.NewURLComponents(v1urloptSomeString)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Url()
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// The balanced arms and the recovery are judged on the floor over
	// eight windows: one window against a fixed bound measures the
	// allocator's own chunked growth as often as it measures a leak.
	// Footprint forces a collection around each window; the generated
	// package no longer leaves a pinned value outstanding (ed0c03e9).
	const cycles = 2048
	if _, err := swiftgen.LiveBlocks(); err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}
	failed := t.Failed()
	nones := 0
	floor, per := swiftgen.Footprint(t, cycles, func(cycles int) {
		for i := 0; i < cycles; i++ {
			u, err := lib.NewURL(v1urloptNonePath)
			if err != nil {
				t.Fatal(err)
			}
			b, err := u.BaseURL()
			if err != nil {
				t.Fatal(err)
			}
			if b != nil {
				_ = b.Close()
				t.Fatalf("semantic mismatch: BaseURL(%q) answered a value", v1urloptNonePath)
			}
			nones++
			if err := u.Close(); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Logf("none arm: %d optional reads answering .none, floor %d windows %v", nones, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("semantic mismatch: .none reads left a floor of %d live blocks in every window %v; the optional buffer a .none read allocates owes one destroy", floor, per)
	}

	somes := 0
	floor, per = swiftgen.Footprint(t, cycles, func(cycles int) {
		for i := 0; i < cycles; i++ {
			c, err := lib.NewURLComponents(v1urloptSomeString)
			if err != nil {
				t.Fatal(err)
			}
			p, err := c.Url()
			if err != nil {
				t.Fatal(err)
			}
			if p == nil {
				t.Fatalf("semantic mismatch: Url(%q) answered .none", v1urloptSomeString)
			}
			somes++
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Logf("some arm: %d optional reads answering .some, floor %d windows %v", somes, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("semantic mismatch: .some reads left a floor of %d live blocks in every window %v; a .some read owes the payload copy and the optional buffer", floor, per)
	}

	// The direction that moves: the same .some reads with the answer held
	// rather than closed. Without it, "the count did not move" above would
	// be consistent with a getter that allocated nothing.
	kept := make([]*URL, 0, n)
	leakBefore, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		c, err := lib.NewURLComponents(v1urloptSomeString)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Url()
		if err != nil {
			t.Fatal(err)
		}
		if p == nil {
			t.Fatalf("semantic mismatch: Url(%q) answered .none", v1urloptSomeString)
		}
		kept = append(kept, p)
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	leaked, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("leaked: %d .some answers held and NOT closed moved the live block count by %d", n, leaked-leakBefore)
	if leaked-leakBefore < n {
		t.Fatalf("semantic mismatch: %d held .some answers moved the live block count by only %d, want at least %d; "+
			"if not destroying is invisible then the balanced directions above prove nothing", n, leaked-leakBefore, n)
	}
	for _, p := range kept {
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// Recovery is a cycle too: hold a window of answers, then close them.
	recovered := 0
	floor, per = swiftgen.Footprint(t, cycles, func(cycles int) {
		held := make([]*URL, 0, cycles)
		for i := 0; i < cycles; i++ {
			c, err := lib.NewURLComponents(v1urloptSomeString)
			if err != nil {
				t.Fatal(err)
			}
			p, err := c.Url()
			if err != nil {
				t.Fatal(err)
			}
			if p == nil {
				t.Fatalf("semantic mismatch: Url(%q) answered .none", v1urloptSomeString)
			}
			held = append(held, p)
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range held {
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			recovered++
		}
	})
	t.Logf("recovered: holding then closing %d answers, floor %d windows %v", recovered, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("semantic mismatch: closing held answers left a floor of %d live blocks in every window %v", floor, per)
	}
	t.Logf("URL optional ownership work: none=%d some=%d held=%d", nones, somes, len(kept))
}
