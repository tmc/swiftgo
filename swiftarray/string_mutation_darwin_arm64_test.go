//go:build darwin && arm64

package swiftarray_test

import (
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// buildStrings transfers each owned String into the returned array. The caller
// owns the array and must release it. It does not hide the tested array lifetime.
func buildStrings(t testing.TB, builder *swiftarray.Builder, text []string) swiftarray.Value {
	t.Helper()
	values := make([]swiftstring.String, len(text))
	defer func() {
		for _, value := range values {
			if err := value.Release(); err != nil {
				t.Error(err)
			}
		}
	}()
	for i, s := range text {
		value, err := swiftstring.FromUTF8(s)
		if err != nil {
			t.Fatal(err)
		}
		values[i] = value
	}
	array, err := builder.Build(len(values), func(p unsafe.Pointer) {
		for i, value := range values {
			*(*swiftstring.String)(swiftarray.ElementPointer(p, i, builder.Stride())) = value
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	values = nil
	return array
}

func readStrings(t testing.TB, array swiftarray.Value) []string {
	t.Helper()
	count, err := array.Count()
	if err != nil {
		t.Fatal(err)
	}
	text := make([]string, count)
	for i := range text {
		p, err := array.Element(i)
		if err != nil {
			t.Fatal(err)
		}
		// The element is borrowed; GoString copies its text without releasing it.
		text[i], err = (*swiftstring.String)(p).GoString()
		if err != nil {
			t.Fatal(err)
		}
	}
	return text
}

func TestStringArraySharedAppend(t *testing.T) {
	dir, err := fixturebuild.BuildAs("arrayprobe", filepath.Join("testdata", "string_mutation.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "String array fixture: %v", err)
		return
	}
	handle, err := dl.Dlopen(filepath.Join(dir, "libarrayprobe.dylib"), dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	// arrayprobe.append(inout [String], String) -> ()
	fn, err := dl.Dlsym(handle, "$s10arrayprobe6appendyySaySSGz_SStF")
	if err != nil {
		t.Fatal(err)
	}
	builder, err := swiftarray.NewBuilder("SS")
	if err != nil {
		t.Fatal(err)
	}
	if builder.Stride() != 16 {
		t.Fatalf("String stride = %d, want 16", builder.Stride())
	}
	const first = "first heap String 🌱"
	const second = "second heap String e\u0301"
	const last = "appended\x00heap String 🇺🇸"
	tests := []struct {
		name    string
		initial []string
		want    []string
	}{
		{"empty", nil, []string{last}},
		{"shared", []string{first, second}, []string{first, second, last}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			array := buildStrings(t, builder, tt.initial)
			defer func() {
				if err := array.Release(); err != nil {
					t.Error(err)
				}
			}()
			alias, err := array.Copy()
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := alias.Release(); err != nil {
					t.Error(err)
				}
			}()
			if alias.Word() != array.Word() {
				t.Fatal("copy did not share storage")
			}
			value, err := swiftstring.FromUTF8(last)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := value.Release(); err != nil {
					t.Error(err)
				}
			}()
			// Move the owned array word into pinned inout storage. Swift may
			// replace and release that word; adopt only its resulting value.
			word := array.Word()
			array = swiftarray.Value{}
			var pin runtime.Pinner
			pin.Pin(&word)
			_, callErr := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
				swiftcall.Int(uintptr(unsafe.Pointer(&word))),
				swiftcall.Int(uintptr(value.CountAndFlags)),
				swiftcall.Int(value.Object),
			})
			runtime.KeepAlive(&word)
			pin.Unpin()
			array = builder.Wrap(word)
			if callErr != nil {
				t.Fatal(callErr)
			}
			if err := value.Release(); err != nil {
				t.Fatal(err)
			}
			value = swiftstring.String{}
			if array.Word() == alias.Word() {
				t.Error("append did not separate shared storage")
			}
			if got := readStrings(t, alias); !slices.Equal(got, tt.initial) {
				t.Errorf("original = %q, want %q", got, tt.initial)
			}
			text := readStrings(t, array)
			if !slices.Equal(text, tt.want) {
				t.Errorf("appended array = %q, want %q", text, tt.want)
			}
			if err := array.Release(); err != nil {
				t.Fatal(err)
			}
			array = swiftarray.Value{}
			if got := readStrings(t, alias); !slices.Equal(got, tt.initial) {
				t.Errorf("original after result destruction = %q, want %q", got, tt.initial)
			}
			if err := alias.Release(); err != nil {
				t.Fatal(err)
			}
			alias = swiftarray.Value{}
			if !slices.Equal(text, tt.want) {
				t.Errorf("copied text after destruction = %q, want %q", text, tt.want)
			}
		})
	}
}
