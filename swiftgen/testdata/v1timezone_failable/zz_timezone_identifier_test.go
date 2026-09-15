package foundation

import (
	"testing"
)

// The rows below were measured on this host with swiftc against the live
// Foundation, not reasoned about. The probe printed, for
// Foundation.TimeZone.init?(identifier:):
//
//	""                 -> nil
//	"america/new_york" -> nil          (the lookup is case sensitive)
//	"Not/AZone"        -> nil
//	"Z"                -> nil
//	"UTC"              -> some, identifier "GMT"
//	"GMT"              -> some, identifier "GMT"
//	"America/New_York" -> some, identifier "America/New_York"
//	"GMT+0100"         -> some, identifier "GMT+0100"
//	"US/Pacific"       -> some, identifier "US/Pacific"
//
// The .some rows are the load-bearing half. A binding that reads the Optional
// discriminator inverted, or that treats every argument as unparseable,
// answers nil everywhere and passes a table of nil rows alone. The two rows
// whose identifier is NOT the argument -- "UTC" and "GMT" both answer "GMT" --
// are load-bearing in the other direction: they cannot be produced by echoing
// the argument back.
var timeZoneIdentifierRows = []struct {
	arg  string
	want string // the identifier Swift answers, or "" for .none
}{
	{"", ""},
	{"america/new_york", ""},
	{"Not/AZone", ""},
	{"Z", ""},
	{"UTC", "GMT"},
	{"GMT", "GMT"},
	{"America/New_York", "America/New_York"},
	{"GMT+0100", "GMT+0100"},
	{"US/Pacific", "US/Pacific"},
}

// TestTimeZoneFailableIdentifier calls the bound
// Foundation.TimeZone.init?(identifier:) on every measured row and requires
// the answer to match what swiftc printed for the same argument.
//
// The Go contract for Swift's .none is (nil, nil): a nil receiver and a nil
// error. An error is a different answer and is a failure here, because it
// would mean the call did not complete rather than that it answered .none.
func TestTimeZoneFailableIdentifier(t *testing.T) {
	requireImage(t)
	none, some, closed := 0, 0, 0
	for _, row := range timeZoneIdentifierRows {
		z, err := lib.NewTimeZone(row.arg)
		if err != nil {
			t.Fatalf("NewTimeZone(%q): %v", row.arg, err)
		}
		if row.want == "" {
			if z != nil {
				_ = z.Close()
				t.Errorf("NewTimeZone(%q) = non-nil, want nil: Swift answers .none for this identifier", row.arg)
				continue
			}
			none++
			continue
		}
		if z == nil {
			t.Errorf("NewTimeZone(%q) = nil, want identifier %q", row.arg, row.want)
			continue
		}
		got, err := z.Identifier()
		if err != nil {
			t.Fatalf("NewTimeZone(%q).Identifier(): %v", row.arg, err)
		}
		if got != row.want {
			t.Errorf("NewTimeZone(%q).Identifier() = %q, want %q", row.arg, got, row.want)
		}
		some++
		if err := z.Close(); err != nil {
			t.Fatalf("NewTimeZone(%q).Close(): %v", row.arg, err)
		}
		closed++
	}
	if none != 4 || some != 5 {
		t.Fatalf("the table ran %d none rows and %d some rows, want 4 and 5: the population this test claims is not the one it executed", none, some)
	}
	t.Logf("timezone identifier work: rows=%d none=%d some=%d closed=%d", len(timeZoneIdentifierRows), none, some, closed)
}

// There is no ownership-balance gate in this package, deliberately.
//
// swiftgen.Balance was tried here and refused to report a pass: handed 2048
// deliberately leaked TimeZone values per window it measured zero block growth
// in all eight windows, so it fatalled rather than certify a measurement that
// could not have failed. Two things hide the leak. swiftruntime.NewManagedValue
// backs a boxed value with a Go make([]byte, ...), which swiftgen.LiveBlocks --
// malloc_zone_statistics over the default malloc zone -- cannot see at all. And
// Foundation returns an interned instance for a repeated identifier, so
// retaining it a further 2048 times allocates nothing in that zone either. The
// URL failable package can make this claim (TestURLFailableOwnershipBalances)
// because an NSURL is freshly allocated per call; TimeZone is not that shape.
//
// So this package makes no footprint claim. The semantic gate above and the
// generated differential are what it does measure.
