//go:build darwin

package foundation

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftruntime"
)

// formatStyleOwnershipURL is formatted with a host option that omits "www",
// so the answer names the option as well as the URL. Both the URL and the
// answer are longer than a small string, so the answer is heap storage the
// binding must release.
const (
	formatStyleOwnershipURL  = "https://www.example.com:8443/a/b?q=1#frag"
	formatStyleOwnershipWant = "https://example.com:8443/a/b?q=1#frag"
)

// formatStyleOwnershipHost builds a host option holding a Set of heap
// strings, so a retain the binding fails to balance keeps an allocation alive
// rather than only a count.
func formatStyleOwnershipHost(t *testing.T) *URLFormatStyleHostDisplayOption {
	t.Helper()
	h, err := lib.URLFormatStyleHostDisplayOptionOmitSpecificSubdomains([]string{"www", "a subdomain long enough to live on the heap"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TestURLFormatStyleOwnership checks the two conventions NewURLFormatStyle
// and Format bind: the initializer consumes each of its eight options (@in),
// so the binding hands it a copy and must not destroy that copy afterwards;
// format borrows the URL (@in_guaranteed) and answers an owned String the
// binding must release.
//
// A copy destroyed after the callee consumed it is a release too many on the
// option's storage, and the option here is reused for every cycle, so the
// storage is freed long before the loop ends: the description read afterwards
// and the answer of the last format are the witnesses. A URL the binding
// wrongly handed over to be consumed is destroyed by the callee on every
// cycle in the same way. A copy the callee did not consume, or an answer
// never released, leaves an allocation behind per cycle, which Balance sees
// against a control that leaks exactly such a copy.
func TestURLFormatStyleOwnership(t *testing.T) {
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
	u, err := lib.NewURLWithString(formatStyleOwnershipURL)
	if err != nil || u == nil {
		t.Fatalf("URL(string:) = %v, %v", u, err)
	}
	defer u.Close()

	format := func(t *testing.T, host *URLFormatStyleHostDisplayOption) string {
		style, err := lib.NewURLFormatStyle(always, never, never, host, always, always, always, always)
		if err != nil {
			t.Fatal(err)
		}
		got, err := style.Format(u)
		if cerr := style.Close(); cerr != nil {
			t.Fatal(cerr)
		}
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	t.Run("reused", func(t *testing.T) {
		host := formatStyleOwnershipHost(t)
		defer host.Close()
		before, err := host.Description()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2000; i++ {
			if got := format(t, host); got != formatStyleOwnershipWant {
				t.Fatalf("cycle %d: Format = %q, want %q", i, got, formatStyleOwnershipWant)
			}
		}
		after, err := host.Description()
		if err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("host option after 2000 styles: description = %q, want %q", after, before)
		}
		if got, err := u.AbsoluteString(); err != nil || got != formatStyleOwnershipURL {
			t.Fatalf("URL after 2000 formats: absoluteString = %q, %v, want %q", got, err, formatStyleOwnershipURL)
		}
	})

	t.Run("balance", func(t *testing.T) {
		cycle := func(t *testing.T, leak bool) {
			host := formatStyleOwnershipHost(t)
			defer func() {
				if err := host.Close(); err != nil {
					t.Error(err)
				}
			}()
			if leak {
				leaked, err := swiftruntime.NewManagedValue(host.value.Type())
				if err != nil {
					t.Fatal(err)
				}
				if err := leaked.InitializeCopy(host.value.Pointer()); err != nil {
					leaked.Discard()
					t.Fatal(err)
				}
				leaked.Discard()
			}
			if got := format(t, host); got != formatStyleOwnershipWant {
				t.Fatalf("Format = %q, want %q", got, formatStyleOwnershipWant)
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
