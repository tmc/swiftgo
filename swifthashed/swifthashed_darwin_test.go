//go:build darwin && arm64

// The tests here are the measurement behind the Dictionary and Set paths. A
// test that builds a collection in Go and reads it back in Go proves only that
// the Go code agrees with itself, so every case hands the collection to Swift
// and compares what Swift computed.
//
// Nothing here depends on iteration order. Swift's Hasher is seeded per
// process unless SWIFT_DETERMINISTIC_HASHING is set, so the bucket a key lands
// in and the order the elements come out differ between runs of the same
// binary. Setting that variable would stabilise the numbers by changing the
// thing being measured, so instead every assertion is on a count, a lookup or
// a sum, each of which is the same whatever the order.

package swifthashed_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftstring"
)

var libPath string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "swiftfixture")
	if err != nil {
		fmt.Fprintf(os.Stderr, "temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	if _, err := exec.LookPath("swiftc"); err != nil {
		fmt.Fprintln(os.Stderr, "swiftc not installed")
		os.Exit(0)
	}
	libPath = filepath.Join(tmpDir, "libswiftfixture.dylib")
	src := filepath.Join("..", "internal", "fixture", "fixture.swift")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "swiftfixture", "-o", libPath, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "swiftc: %v\n%s\n", err, out)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// Fixture symbols. Each takes a Dictionary or a Set as one integer word and
// returns a count, a lookup or a sum.
const (
	countPairsSym    = "$s12swiftfixture14b3dxCountPairsySiSDySSSiGF"
	countIntPairsSym = "$s12swiftfixture17b3dxCountIntPairsySiSDySiSdGF"
	valueForKeySym   = "$s12swiftfixture15b3dxValueForKeyySiSDySSSiG_SStF"
	textForKeySym    = "$s12swiftfixture14b3dxTextForKeyySSSDyS2SG_SStF"
	upsertCountSym   = "$s12swiftfixture15b3dxUpsertCountySiSDySSSiG_SSSitF"
	upsertValueSym   = "$s12swiftfixture15b3dxUpsertValueySiSDySSSiG_SSSitF"
	mixPairsSym      = "$s12swiftfixture12b3dxMixPairsyS2i_SDySSSiGSitF"
	countSetSym      = "$s12swiftfixture12b3dxCountSetySiShySiGF"
	sumSetSym        = "$s12swiftfixture10b3dxSumSetySiShySiGF"
	countTextsSym    = "$s12swiftfixture14b3dxCountTextsySiShySSGF"
	insertCountSym   = "$s12swiftfixture15b3dxInsertCountySiShySiG_SitF"
	mixSetSym        = "$s12swiftfixture10b3dxMixSetyS2i_ShySiGSitF"
)

// fixture resolves a fixture symbol. The handle is deliberately not closed: a
// resolved symbol stays valid only while the library is mapped.
func fixture(t *testing.T, symbol string) uintptr {
	t.Helper()
	handle, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	sym, err := dl.Dlsym(handle, symbol)
	if err != nil {
		t.Fatalf("Dlsym %s: %v", symbol, err)
	}
	return sym
}

// call invokes a fixture function of up to seven words and returns the first
// two result words.
func call(t *testing.T, symbol string, args ...uintptr) (uintptr, uintptr) {
	t.Helper()
	var block [7]uintptr
	copy(block[:], args)
	r1, r2, _, _, err := swiftcall.Call(fixture(t, symbol), 0, &block, len(args))
	if err != nil {
		t.Fatalf("Call %s: %v", symbol, err)
	}
	return r1, r2
}

// text builds a Swift String argument and returns its two words together with
// the release the caller owes.
func text(t *testing.T, s string) (lo, hi uintptr, release func()) {
	t.Helper()
	v, err := swiftstring.FromUTF8(s)
	if err != nil {
		t.Fatalf("FromUTF8(%q): %v", s, err)
	}
	return uintptr(v.CountAndFlags), v.Object, func() { _ = v.Release() }
}

// dictionary builds a Dictionary and registers its release.
func dictionary(t *testing.T, key, value swifthashed.ElemType, keys, values []any) swifthashed.Value {
	t.Helper()
	d, err := swifthashed.NewDictionary(key, value, keys, values)
	if err != nil {
		t.Fatalf("NewDictionary: %v", err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return d
}

// set builds a Set and registers its release.
func set(t *testing.T, elem swifthashed.ElemType, elements []any) swifthashed.Value {
	t.Helper()
	s, err := swifthashed.NewSet(elem, elements)
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return s
}

// TestDictionaryIsOneWord is the representation measurement. A Dictionary
// travels as a single integer register, so a fixture that takes an Int, the
// Dictionary and another Int reads them from x0, x1 and x2. Passing the
// Dictionary as one word and getting the trailing Int back intact is what
// shows it spent exactly one register: a two-word lowering would push b into
// x3 and the fixture would read whatever was left in x2.
func TestDictionaryIsOneWord(t *testing.T) {
	d := dictionary(t, swifthashed.String, swifthashed.Int,
		[]any{"a", "b", "c"}, []any{1, 2, 3})
	got, _ := call(t, mixPairsSym, 7, d.Word(), 5)
	if want := uintptr(7 + 3*10 + 5*1000); got != want {
		t.Fatalf("b3dxMixPairs(7, {3 pairs}, 5) = %d, want %d", got, want)
	}
}

// TestSetIsOneWord is TestDictionaryIsOneWord for a Set.
func TestSetIsOneWord(t *testing.T) {
	s := set(t, swifthashed.Int, []any{10, 20, 30, 40})
	got, _ := call(t, mixSetSym, 7, s.Word(), 5)
	if want := uintptr(7 + 4*10 + 5*1000); got != want {
		t.Fatalf("b3dxMixSet(7, {4 elements}, 5) = %d, want %d", got, want)
	}
}

// TestDictionaryRoundTrip hands Swift a Dictionary Go built and asks it for a
// count and for the value under each key. The lookup is what shows the keys
// were hashed as Swift Strings rather than stored as words Go happened to
// write: a key Swift cannot hash to the bucket it was placed in reports -1.
func TestDictionaryRoundTrip(t *testing.T) {
	keys := []any{"alpha", "beta", "a string comfortably past the fifteen-byte inline limit"}
	values := []any{11, 22, 33}
	d := dictionary(t, swifthashed.String, swifthashed.Int, keys, values)

	if got, _ := call(t, countPairsSym, d.Word()); got != 3 {
		t.Fatalf("b3dxCountPairs = %d, want 3", got)
	}
	for i, k := range keys {
		lo, hi, release := text(t, k.(string))
		got, _ := call(t, valueForKeySym, d.Word(), lo, hi)
		release()
		if want := uintptr(values[i].(int)); got != want {
			t.Errorf("b3dxValueForKey(%q) = %d, want %d", k, got, want)
		}
	}
	lo, hi, release := text(t, "absent")
	defer release()
	if got, _ := call(t, valueForKeySym, d.Word(), lo, hi); int(got) != -1 {
		t.Errorf("b3dxValueForKey(absent) = %d, want -1", int(got))
	}
}

// TestDictionaryStringValues moves a String out of a Dictionary as well as
// into one: the result arrives at +1 and this frame releases it.
func TestDictionaryStringValues(t *testing.T) {
	d := dictionary(t, swifthashed.String, swifthashed.String,
		[]any{"greeting", "farewell"},
		[]any{"a greeting long enough to need the heap", "goodbye"})
	for _, tc := range []struct{ key, want string }{
		{"greeting", "a greeting long enough to need the heap"},
		{"farewell", "goodbye"},
		{"missing", "absent"},
	} {
		lo, hi, release := text(t, tc.key)
		r1, r2 := call(t, textForKeySym, d.Word(), lo, hi)
		release()
		out := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
		got, err := out.GoString()
		if err != nil {
			t.Fatalf("GoString: %v", err)
		}
		if err := out.Release(); err != nil {
			t.Fatalf("Release: %v", err)
		}
		if got != tc.want {
			t.Errorf("b3dxTextForKey(%q) = %q, want %q", tc.key, got, tc.want)
		}
	}
}

// TestDictionaryIntKeysDoubleValues covers the other admitted key and value
// types in one shot.
func TestDictionaryIntKeysDoubleValues(t *testing.T) {
	d := dictionary(t, swifthashed.Int, swifthashed.Double,
		[]any{1, 2, 3, 4}, []any{1.5, 2.5, 3.5, 4.5})
	if got, _ := call(t, countIntPairsSym, d.Word()); got != 4 {
		t.Fatalf("b3dxCountIntPairs = %d, want 4", got)
	}
}

// TestSetRoundTrip hands Swift a Set of Int and asks for its count and its
// sum. The sum is order-free and would be wrong if any element had been
// written into the wrong slot.
func TestSetRoundTrip(t *testing.T) {
	s := set(t, swifthashed.Int, []any{3, 1, 4, 1, 5, 9, 2, 6})
	if got, _ := call(t, countSetSym, s.Word()); got != 7 {
		t.Fatalf("b3dxCountSet = %d, want 7", got)
	}
	if got, _ := call(t, sumSetSym, s.Word()); got != 3+1+4+5+9+2+6 {
		t.Fatalf("b3dxSumSet = %d, want %d", got, 3+1+4+5+9+2+6)
	}
}

// TestSetOfStrings covers the String element type, whose two words per slot is
// the layout most likely to be written wrong.
func TestSetOfStrings(t *testing.T) {
	s := set(t, swifthashed.String, []any{"one", "two", "three", "two",
		"an element comfortably past the fifteen-byte inline limit"})
	if got, _ := call(t, countTextsSym, s.Word()); got != 4 {
		t.Fatalf("b3dxCountTexts = %d, want 4", got)
	}
}

// TestSetDeduplicates is half of the duplicate-semantics measurement: building
// a Set from elements that repeat produces one entry per distinct element, and
// inserting an element that is already present is a no-op.
//
// A test built from distinct elements alone passes against an implementation
// that appends, which is exactly the wrong implementation this case exists to
// catch.
func TestSetDeduplicates(t *testing.T) {
	s := set(t, swifthashed.Int, []any{7, 7, 7, 7})
	if got, _ := call(t, countSetSym, s.Word()); got != 1 {
		t.Fatalf("Set built from four equal elements has count %d, want 1", got)
	}
	if got, _ := call(t, sumSetSym, s.Word()); got != 7 {
		t.Fatalf("sum of that Set is %d, want 7", got)
	}
	if got, _ := call(t, insertCountSym, s.Word(), 7); got != 1 {
		t.Fatalf("inserting the element already present gives count %d, want 1", got)
	}
	if got, _ := call(t, insertCountSym, s.Word(), 8); got != 2 {
		t.Fatalf("inserting a new element gives count %d, want 2", got)
	}
	// The insert ran on a copy inside Swift; the Set here is unchanged.
	if got, _ := call(t, countSetSym, s.Word()); got != 1 {
		t.Fatalf("after the inserts the original Set has count %d, want 1", got)
	}
}

// TestDictionaryReplacesOnDuplicateKey is the other half: assigning a key that
// is already present replaces its value and leaves the count where it was.
func TestDictionaryReplacesOnDuplicateKey(t *testing.T) {
	d := dictionary(t, swifthashed.String, swifthashed.Int,
		[]any{"a", "b"}, []any{1, 2})
	lo, hi, release := text(t, "a")
	defer release()

	if got, _ := call(t, upsertCountSym, d.Word(), lo, hi, 99); got != 2 {
		t.Errorf("re-inserting key \"a\" gives count %d, want 2", got)
	}
	if got, _ := call(t, upsertValueSym, d.Word(), lo, hi, 99); got != 99 {
		t.Errorf("re-inserting key \"a\" leaves value %d, want 99", got)
	}
	// A key that is not present does grow the dictionary, which is what
	// makes the count above evidence rather than a constant.
	nlo, nhi, nrelease := text(t, "c")
	defer nrelease()
	if got, _ := call(t, upsertCountSym, d.Word(), nlo, nhi, 3); got != 3 {
		t.Errorf("inserting a new key gives count %d, want 3", got)
	}
	// The upserts ran on copies; the original still holds 1 under "a".
	if got, _ := call(t, valueForKeySym, d.Word(), lo, hi); got != 1 {
		t.Errorf("original dictionary now holds %d under \"a\", want 1", got)
	}
}

// TestDuplicateKeyRefused pins the reason NewDictionary screens its keys:
// Dictionary.init(dictionaryLiteral:) calls fatalError on a repeated key,
// which would take the process down rather than return an error. The screen is
// in Go so the trap is unreachable.
func TestDuplicateKeyRefused(t *testing.T) {
	if _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int,
		[]any{"a", "a"}, []any{1, 2}); err == nil {
		t.Fatal("NewDictionary accepted a repeated key")
	}
}

// TestRefusedElementTypes pins the refusals by name.
func TestRefusedElementTypes(t *testing.T) {
	if _, err := swifthashed.NewDictionary(swifthashed.Double, swifthashed.Int,
		[]any{1.0}, []any{1}); err == nil {
		t.Error("NewDictionary accepted a Double key")
	}
	if _, err := swifthashed.NewSet(swifthashed.Double, []any{1.0}); err == nil {
		t.Error("NewSet accepted a Double element")
	}
	if _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int,
		[]any{"a"}, []any{1, 2}); err == nil {
		t.Error("NewDictionary accepted mismatched key and value counts")
	}
	if _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int,
		[]any{"a"}, []any{"not an int"}); err == nil {
		t.Error("NewDictionary accepted a value of the wrong Go type")
	}
}

// TestEmptyCollections covers the zero-element path, where the array
// intrinsic hands back the stdlib's shared empty singleton.
func TestEmptyCollections(t *testing.T) {
	d := dictionary(t, swifthashed.String, swifthashed.Int, nil, nil)
	if got, _ := call(t, countPairsSym, d.Word()); got != 0 {
		t.Errorf("empty Dictionary has count %d, want 0", got)
	}
	s := set(t, swifthashed.Int, nil)
	if got, _ := call(t, countSetSym, s.Word()); got != 0 {
		t.Errorf("empty Set has count %d, want 0", got)
	}
}

// TestCloseOfZeroValue reports rather than releasing a word nobody owns.
func TestCloseOfZeroValue(t *testing.T) {
	var v swifthashed.Value
	if err := v.Close(); err == nil {
		t.Fatal("Close of a zero Value returned no error")
	}
}

// TestOwnershipBalance is the only test here that can see a release. Every
// case above reports the right count whether or not the Dictionary and the Set
// are ever released, so they are all blind to ownership; the process footprint
// is not.
//
// A loop that builds a collection, hands it to Swift and closes it must leave
// the heap where it found it, judged against a control that builds the same
// collection and never closes it. If the control does not move the block
// count, Balance stops the comparison rather than let the balanced loop pass
// against a measurement that cannot see a leak.
func TestOwnershipBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation loop")
	}
	keys := []any{"alpha", "beta", "a key comfortably past the fifteen-byte inline limit"}
	values := []any{1, 2, 3}
	elements := []any{1, 2, 3, 4, 5}

	build := func(t *testing.T) (swifthashed.Value, swifthashed.Value) {
		t.Helper()
		d, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int, keys, values)
		if err != nil {
			t.Fatal(err)
		}
		s, err := swifthashed.NewSet(swifthashed.Int, elements)
		if err != nil {
			t.Fatal(err)
		}
		return d, s
	}
	countPairs := fixture(t, countPairsSym)
	countSet := fixture(t, countSetSym)
	use := func(fn, word uintptr) {
		var block [7]uintptr
		block[0] = word
		if _, _, _, _, err := swiftcall.Call(fn, 0, &block, 1); err != nil {
			t.Fatal(err)
		}
	}

	swiftgen.Balance(t, 5000, func(n int) {
		for i := 0; i < n; i++ {
			d, s := build(t)
			use(countPairs, d.Word())
			use(countSet, s.Word())
			if err := d.Close(); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}, func(n int) {
		// The control: build the same storage and never close it.
		for i := 0; i < n; i++ {
			d, s := build(t)
			use(countPairs, d.Word())
			use(countSet, s.Word())
		}
	})
}
