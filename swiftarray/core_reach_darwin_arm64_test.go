//go:build darwin && arm64

package swiftarray_test

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftstring"
)

// TestStringValueElements checks nontrivial value elements, rather than the
// scalars and class references covered by the other array tests. Construction
// transfers each String's owned reference into the array. Copy retains the
// array buffer, and releasing the original must leave its copy usable.
func TestStringValueElements(t *testing.T) {
	builder, err := swiftarray.NewBuilder("SS")
	if err != nil {
		t.Fatal(err)
	}
	if got := builder.Stride(); got != 16 {
		t.Fatalf("String stride = %d, want 16", got)
	}
	tests := []struct {
		text       string
		characters int
	}{
		{"", 0},
		{"short", 5},
		{"1234567890123456", 16},
		{strings.Repeat("e\u0301", 20), 20},
		{strings.Repeat("🇺🇸", 10), 10},
	}
	values := make([]swiftstring.String, len(tests))
	// Until Build succeeds, this scope owns the values. After the transfer the
	// array owns them; releasing the Go copies as well would be a double release.
	defer func() {
		for _, v := range values {
			if err := v.Release(); err != nil {
				t.Error(err)
			}
		}
	}()
	for i, tt := range tests {
		values[i], err = swiftstring.FromUTF8(tt.text)
		if err != nil {
			t.Fatal(err)
		}
	}
	array, err := builder.Build(len(values), func(p unsafe.Pointer) {
		for i, v := range values {
			*(*swiftstring.String)(swiftarray.ElementPointer(p, i, builder.Stride())) = v
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	values = nil
	defer func() {
		if err := array.Release(); err != nil {
			t.Error(err)
		}
	}()
	copied, err := array.Copy()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := copied.Release(); err != nil {
			t.Error(err)
		}
	}()
	if copied.Word() != array.Word() {
		t.Fatal("array copy did not share the buffer")
	}
	if err := array.Release(); err != nil {
		t.Fatal(err)
	}
	array = swiftarray.Value{}
	gotCount, err := copied.Count()
	if err != nil || gotCount != len(tests) {
		t.Fatalf("copied array count = %d, %v, want %d", gotCount, err, len(tests))
	}
	wantCharacters := 0
	copiedText := make([]string, len(tests))
	for i, tt := range tests {
		p, err := copied.Element(i)
		if err != nil {
			t.Fatal(err)
		}
		// This is a borrowed String; its storage is owned by the array.
		v := *(*swiftstring.String)(p)
		copiedText[i], err = v.GoString()
		if err != nil {
			t.Fatal(err)
		}
		wantCharacters += tt.characters
	}
	// The existing fixture counts Swift Characters, not UTF8 bytes or Unicode
	// scalars. Combining sequences and flag pairs distinguish all three counts.
	const symbol = "$s12swiftfixture15b3cxJoinLengthsySiSaySSGF"
	got, _ := call1(t, fixture(t, symbol), copied.Word())
	if int(got) != wantCharacters {
		t.Errorf("Swift character total = %d, want %d", got, wantCharacters)
	}
	if err := copied.Release(); err != nil {
		t.Fatal(err)
	}
	copied = swiftarray.Value{}
	for i, tt := range tests {
		if copiedText[i] != tt.text {
			t.Errorf("element %d after array destruction = %q, want %q", i, copiedText[i], tt.text)
		}
	}
}
