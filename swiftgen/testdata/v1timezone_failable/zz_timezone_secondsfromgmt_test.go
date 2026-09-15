package foundation

import "testing"

// Measured on this host with swiftc against the live Foundation, for
// Foundation.TimeZone.init?(secondsFromGMT:):
//
//	0       -> some, "GMT"
//	1       -> some, "GMT"        (sub-minute offsets round to GMT)
//	3600    -> some, "GMT+0100"
//	-3600   -> some, "GMT-0100"
//	50400   -> some, "GMT+1400"   (the largest accepted offset)
//	86399   -> nil
//	86400   -> nil
//	100000  -> nil
//	-100000 -> nil
//
// This is the first failable initializer bound over an INTEGER-word parameter
// rather than a String. The two nil rows just above the accepted range and the
// negative row are what separate a binding that spends the argument in x0 from
// one that ignores it: 3600 and -3600 differ only in sign, and a dropped or
// widened argument reads them alike.
var timeZoneSecondsRows = []struct {
	arg  int
	want string // the identifier Swift answers, or "" for .none
}{
	{0, "GMT"},
	{1, "GMT"},
	{3600, "GMT+0100"},
	{-3600, "GMT-0100"},
	{50400, "GMT+1400"},
	{86399, ""},
	{86400, ""},
	{100000, ""},
	{-100000, ""},
}

// TestTimeZoneFailableSecondsFromGMT calls the bound
// Foundation.TimeZone.init?(secondsFromGMT:) on every measured row and
// requires the answer to match what swiftc printed for the same argument.
func TestTimeZoneFailableSecondsFromGMT(t *testing.T) {
	requireImage(t)
	none, some, closed := 0, 0, 0
	for _, row := range timeZoneSecondsRows {
		z, err := lib.NewTimeZone(row.arg)
		if err != nil {
			t.Fatalf("NewTimeZone(%d): %v", row.arg, err)
		}
		if row.want == "" {
			if z != nil {
				_ = z.Close()
				t.Errorf("NewTimeZone(%d) = non-nil, want nil: Swift answers .none for this offset", row.arg)
				continue
			}
			none++
			continue
		}
		if z == nil {
			t.Errorf("NewTimeZone(%d) = nil, want identifier %q", row.arg, row.want)
			continue
		}
		got, err := z.Identifier()
		if err != nil {
			t.Fatalf("NewTimeZone(%d).Identifier(): %v", row.arg, err)
		}
		if got != row.want {
			t.Errorf("NewTimeZone(%d).Identifier() = %q, want %q", row.arg, got, row.want)
		}
		some++
		if err := z.Close(); err != nil {
			t.Fatalf("NewTimeZone(%d).Close(): %v", row.arg, err)
		}
		closed++
	}
	if none != 4 || some != 5 {
		t.Fatalf("the table ran %d none rows and %d some rows, want 4 and 5: the population this test claims is not the one it executed", none, some)
	}
	t.Logf("timezone secondsFromGMT work: rows=%d none=%d some=%d closed=%d", len(timeZoneSecondsRows), none, some, closed)
}
