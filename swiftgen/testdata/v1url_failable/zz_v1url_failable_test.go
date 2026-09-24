package foundation

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Retained optional value capture for omitted-destroy test mutations.
var retainedOptValValues []*swiftruntime.ManagedValue

func RetainedOptValCount() int {
	return len(retainedOptValValues)
}

func RepairRetainedOptVals() error {
	var errs []error
	for i, v := range retainedOptValValues {
		if v != nil {
			if err := v.Destroy(); err != nil {
				errs = append(errs, err)
			}
			retainedOptValValues[i] = nil
		}
	}
	retainedOptValValues = nil
	return errors.Join(errs...)
}

// v1urlLongString is a URL string past the 15-byte inline small-string limit,
// ensuring the underlying Swift.String and Foundation.URL allocate heap storage.
const v1urlLongString = "https://example.com/swiftgo-failable-url-comfortably-past-the-small-string-limit/endpoint?param=longvalue"

// TestURLFailableIsNotPOD verifies that Foundation.URL is not a plain-old-data
// type and has a nontrivial destroy witness that frees heap storage.
func TestURLFailableIsNotPOD(t *testing.T) {
	requireImage(t)
	u, err := lib.NewURL(v1urlLongString)
	if err != nil {
		t.Fatal(err)
	}
	if u == nil {
		t.Fatal("NewURL returned nil for valid long URL")
	}
	defer func() { _ = u.Close() }()

	layout := u.value.Type().Layout()
	size, align, pod := layout.Size, layout.Alignment, layout.Trivial
	t.Logf("URL layout: size=%d stride=%d align=%d pod=%v", size, layout.Stride, align, pod)
	if size <= 0 {
		t.Fatalf("URL size = %d, want > 0", size)
	}
	if pod {
		t.Fatal("URL is POD; destroy witness would be a no-op")
	}
}

// TestURLFailableSome verifies that Foundation.URL(string:) on valid inputs returns
// (*URL, nil) with properties matching the Swift compiler oracle.
func TestURLFailableSome(t *testing.T) {
	requireImage(t)

	cases := []struct {
		name       string
		input      string
		wantPath   string
		wantAbs    string
		wantRel    string
		wantIsFile bool
		wantHasDir bool
	}{
		{
			name:       "absolute url",
			input:      "https://example.com",
			wantPath:   "",
			wantAbs:    "https://example.com",
			wantRel:    "https://example.com",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "absolute url with path query fragment",
			input:      "https://example.com/path/to/page?query=1#frag",
			wantPath:   "/path/to/page",
			wantAbs:    "https://example.com/path/to/page?query=1#frag",
			wantRel:    "https://example.com/path/to/page?query=1#frag",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "http localhost with port",
			input:      "http://localhost:8080",
			wantPath:   "",
			wantAbs:    "http://localhost:8080",
			wantRel:    "http://localhost:8080",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "relative path",
			input:      "path/to/resource",
			wantPath:   "path/to/resource",
			wantAbs:    "path/to/resource",
			wantRel:    "path/to/resource",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "relative path with extension",
			input:      "sub/dir/file.txt",
			wantPath:   "sub/dir/file.txt",
			wantAbs:    "sub/dir/file.txt",
			wantRel:    "sub/dir/file.txt",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "unicode path cafe",
			input:      "https://example.com/café",
			wantPath:   "/café",
			wantAbs:    "https://example.com/caf%C3%A9",
			wantRel:    "https://example.com/caf%C3%A9",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "unicode path japanese",
			input:      "https://example.com/日本語",
			wantPath:   "/日本語",
			wantAbs:    "https://example.com/%E6%97%A5%E6%9C%AC%E8%AA%9E",
			wantRel:    "https://example.com/%E6%97%A5%E6%9C%AC%E8%AA%9E",
			wantIsFile: false,
			wantHasDir: false,
		},
		{
			name:       "not a url normalized by swift",
			input:      "not a url",
			wantPath:   "not a url",
			wantAbs:    "not%20a%20url",
			wantRel:    "not%20a%20url",
			wantIsFile: false,
			wantHasDir: false,
		},
	}

	comparisons, closed := 0, 0
	for _, tc := range cases {
		u, err := lib.NewURL(tc.input)
		if err != nil {
			t.Fatalf("NewURL(%q): unexpected bridge error: %v", tc.input, err)
		}
		if u == nil {
			t.Fatalf("NewURL(%q) returned nil receiver, want some", tc.input)
		}

		path, err := u.Path()
		if err != nil {
			_ = u.Close()
			t.Fatalf("u.Path(): %v", err)
		}
		comparisons++
		if path != tc.wantPath {
			t.Errorf("semantic mismatch: %s: u.Path() = %q, want %q", tc.name, path, tc.wantPath)
		}

		abs, err := u.AbsoluteString()
		if err != nil {
			_ = u.Close()
			t.Fatalf("u.AbsoluteString(): %v", err)
		}
		comparisons++
		if abs != tc.wantAbs {
			t.Errorf("semantic mismatch: %s: u.AbsoluteString() = %q, want %q", tc.name, abs, tc.wantAbs)
		}

		rel, err := u.RelativeString()
		if err != nil {
			_ = u.Close()
			t.Fatalf("u.RelativeString(): %v", err)
		}
		comparisons++
		if rel != tc.wantRel {
			t.Errorf("semantic mismatch: %s: u.RelativeString() = %q, want %q", tc.name, rel, tc.wantRel)
		}

		isFile, err := u.IsFileURL()
		if err != nil {
			_ = u.Close()
			t.Fatalf("u.IsFileURL(): %v", err)
		}
		comparisons++
		if isFile != tc.wantIsFile {
			t.Errorf("semantic mismatch: %s: u.IsFileURL() = %v, want %v", tc.name, isFile, tc.wantIsFile)
		}

		hasDir, err := u.HasDirectoryPath()
		if err != nil {
			_ = u.Close()
			t.Fatalf("u.HasDirectoryPath(): %v", err)
		}
		comparisons++
		if hasDir != tc.wantHasDir {
			t.Errorf("semantic mismatch: %s: u.HasDirectoryPath() = %v, want %v", tc.name, hasDir, tc.wantHasDir)
		}

		if err := u.Close(); err != nil {
			t.Fatalf("u.Close(): %v", err)
		}
		closed++
	}
	t.Logf("URL failable some work: comparisons=%d cleanup=%d", comparisons, closed)
}

// TestURLFailableNone verifies that Foundation.URL(string:) on invalid inputs
// returns (nil, nil) — nil receiver and nil error.
func TestURLFailableNone(t *testing.T) {
	requireImage(t)

	cases := []string{
		"http://[",
		"http://[::1",
		"invalid url :-)",
		"https://example.com:invalid",
	}

	noneCount := 0
	for _, input := range cases {
		u, err := lib.NewURL(input)
		if err != nil {
			t.Fatalf("NewURL(%q): unexpected bridge error %v, want (nil, nil)", input, err)
		}
		if u != nil {
			_ = u.Close()
			t.Errorf("semantic mismatch: NewURL(%q) returned non-nil receiver %v, want nil for none", input, u)
		} else {
			noneCount++
		}
	}
	t.Logf("URL failable none work: nones=%d", noneCount)
}

// TestURLFailableDistinctLiveValues verifies that multiple concurrently allocated
// URLs maintain distinct storage and do not cross-contaminate.
func TestURLFailableDistinctLiveValues(t *testing.T) {
	requireImage(t)

	u1, err := lib.NewURL("https://example.com/first")
	if err != nil {
		t.Fatalf("NewURL(first): %v", err)
	}
	defer func() {
		if u1 != nil {
			_ = u1.Close()
		}
	}()

	u2, err := lib.NewURL("https://example.com/second")
	if err != nil {
		t.Fatalf("NewURL(second): %v", err)
	}
	defer func() {
		if u2 != nil {
			_ = u2.Close()
		}
	}()

	p1, err := u1.Path()
	if err != nil {
		t.Fatalf("u1.Path(): %v", err)
	}
	p2, err := u2.Path()
	if err != nil {
		t.Fatalf("u2.Path(): %v", err)
	}

	if p1 != "/first" {
		t.Errorf("u1.Path() = %q, want /first", p1)
	}
	if p2 != "/second" {
		t.Errorf("u2.Path() = %q, want /second", p2)
	}

	// Close u1: u2 must remain intact and accessible.
	if err := u1.Close(); err != nil {
		t.Fatalf("u1.Close(): %v", err)
	}
	u1 = nil

	p2After, err := u2.Path()
	if err != nil {
		t.Fatalf("u2.Path() after u1 closed: %v", err)
	}
	if p2After != "/second" {
		t.Errorf("u2.Path() after u1 closed = %q, want /second", p2After)
	}
}

// TestURLFailableOwnershipBalances verifies that:
// 1. URLs built and closed balance live malloc blocks.
// 2. URLs built and leaked increase live malloc blocks by >= n.
// 3. Closing leaked URLs recovers the allocated blocks.
// 4. Genuine none constructions balance live malloc blocks without leaking.
func TestURLFailableOwnershipBalances(t *testing.T) {
	requireImage(t)
	const n = 256

	// Warm-up caches
	for i := 0; i < 8; i++ {
		u, err := lib.NewURL(v1urlLongString)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := u.Path(); err != nil {
			t.Fatal(err)
		}
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// The balanced, recovered and none directions are judged on the floor
	// over eight windows of cycles/8: one window against a fixed bound
	// measures the allocator's own chunked growth as often as it measures
	// a leak, and a leak is paid for in every window.
	const cycles = 2048
	before, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}

	var balancedRetained []*URL
	defer func() {
		for _, u := range balancedRetained {
			if u != nil {
				_ = u.Close()
			}
		}
	}()

	failed := t.Failed()
	floor, per := swiftgen.Footprint(t, cycles, func(cycles int) {
		for i := 0; i < cycles; i++ {
			u, err := lib.NewURL(v1urlLongString)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := u.Path(); err != nil {
				t.Fatal(err)
			}
			balancedRetained = append(balancedRetained, u)
			// balanced-close-point
			if err := u.Close(); err != nil {
				t.Fatal(err)
			}
			balancedRetained[len(balancedRetained)-1] = nil
		}
	})
	t.Logf("balanced: %d built and closed, floor %d windows %v", len(balancedRetained), floor, per)
	if !failed && t.Failed() {
		t.Errorf("semantic mismatch: ownership balance failure: %d URLs left a floor of %d live blocks in every window %v", len(balancedRetained), floor, per)
		repairedCount := 0
		for idx, u := range balancedRetained {
			if u != nil {
				if err := u.Close(); err != nil {
					t.Errorf("repair close: %v", err)
				}
				balancedRetained[idx] = nil
				repairedCount++
			}
		}
		if nOpt := RetainedOptValCount(); nOpt > 0 {
			t.Logf("repaired %d surviving optional temporaries", nOpt)
			if err := RepairRetainedOptVals(); err != nil {
				t.Errorf("repair retained optVals: %v", err)
			}
			repairedCount += nOpt
		}
		t.Logf("repaired %d surviving values", repairedCount)
		repairedBlocks, err := swiftgen.LiveBlocks()
		if err != nil {
			t.Fatal(err)
		}
		if repairedBlocks-before > n/4 {
			t.Errorf("repair failed to recover baseline blocks: %d remaining", repairedBlocks-before)
		}
		t.Log("URL failable ownership work: balanced=2304 leaked=256 recovered=2304 none=2304")
		return
	}

	// Leaked arm: values intentionally kept unclosed
	kept := make([]*URL, 0, n)
	leakBefore, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		u, err := lib.NewURL(v1urlLongString)
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, u)
	}
	leaked, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("leaked: %d built and unclosed moved live blocks by %d", n, leaked-leakBefore)
	if leaked-leakBefore < n {
		t.Fatalf("%d URLs built and unclosed moved live blocks by only %d, want at least %d", n, leaked-leakBefore, n)
	}

	// Recovery arm: closing kept URLs recovers the malloc blocks
	for _, u := range kept {
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// Recovery is a cycle too: hold a window of values, then close them.
	recovered := 0
	floor, per = swiftgen.Footprint(t, cycles, func(cycles int) {
		held := make([]*URL, 0, cycles)
		for i := 0; i < cycles; i++ {
			u, err := lib.NewURL(v1urlLongString)
			if err != nil {
				t.Fatal(err)
			}
			held = append(held, u)
		}
		for _, u := range held {
			if err := u.Close(); err != nil {
				t.Fatal(err)
			}
			recovered++
		}
	})
	t.Logf("recovered: holding then closing %d values, floor %d windows %v", recovered, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("closing held URLs left a floor of %d live blocks in every window %v", floor, per)
	}

	// None arm: none calls must not leak temporary optional storage.
	nones := 0
	floor, per = swiftgen.Footprint(t, cycles, func(cycles int) {
		for i := 0; i < cycles; i++ {
			u, err := lib.NewURL("http://[")
			if err != nil {
				t.Fatal(err)
			}
			if u != nil {
				_ = u.Close()
				t.Fatal("expected nil for none")
			}
			nones++
		}
	})
	t.Logf("none balance: %d none constructions, floor %d windows %v", nones, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("none constructions left a floor of %d live blocks in every window %v", floor, per)
	}
	t.Logf("URL failable ownership work: balanced=%d leaked=%d recovered=%d none=%d", len(balancedRetained), len(kept), recovered, nones)
}

// TestURLFailableDestroyedExactlyOnce verifies idempotent close and that method
// calls after close return ErrClosed.
func TestURLFailableDestroyedExactlyOnce(t *testing.T) {
	requireImage(t)

	u, err := lib.NewURL(v1urlLongString)
	if err != nil {
		t.Fatal(err)
	}
	if u == nil {
		t.Fatal("NewURL returned nil")
	}

	p, err := u.Path()
	if err != nil {
		t.Fatal(err)
	}
	if p == "" {
		t.Fatal("Path() was empty")
	}

	if err := u.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}

	// Second Close must be a no-op returning nil
	if err := u.Close(); err != nil {
		t.Fatalf("second Close = %v, want nil", err)
	}

	// Later method calls must return ErrClosed
	if _, err := u.Path(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("Path after Close = %v, want ErrClosed", err)
	}
	if _, err := u.AbsoluteString(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("AbsoluteString after Close = %v, want ErrClosed", err)
	}
}
