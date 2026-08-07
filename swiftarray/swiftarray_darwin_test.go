//go:build darwin && arm64

package swiftarray_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var libPath string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "swiftfixture")
	if err != nil {
		fmt.Fprintf(os.Stderr, "temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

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

// TestReadHeaderNative reads the buffer header out of an array Swift built.
// The hand-laid test agrees with whatever layout the Go struct declares; only
// a native array can say the layout is right.
func TestReadHeaderNative(t *testing.T) {
	// The handle is deliberately not closed: the resolved symbol stays valid
	// only while the library is mapped. See swiftcall's getSymbol.
	handle, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	sym, err := dl.Dlsym(handle, "$s12swiftfixture12makeIntArrayySaySiGSiF")
	if err != nil {
		t.Fatalf("Dlsym: %v", err)
	}

	const count = 7
	args := [7]uintptr{count}
	r1, _, _, _, err := swiftcall.Call(sym, 0, &args, 1)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if r1 == 0 {
		t.Fatal("nil array word")
	}
	t.Logf("array word = %#x", r1)

	// makeIntArray returns the Array at +1 under the owned convention, so
	// this test holds the only reference and must release it. That happens
	// through Array<Int>'s own destroy witness below, once the header and
	// elements have been read; until then the reference keeps the buffer
	// alive and the word is safe to treat as a pointer. unsafe.Add avoids
	// the uintptr-to-pointer conversion that vet rightly flags elsewhere.
	buffer := unsafe.Add(nil, r1)

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()
	arrayType, err := rt.TypeByMangledName("SaySiG")
	if err != nil {
		t.Fatalf("TypeByMangledName(Array<Int>): %v", err)
	}
	defer func() {
		// The Array value is one word: the buffer pointer. Destroying
		// that word releases the buffer. Reading the header first is
		// deliberate -- after this runs, buffer may be freed.
		word := r1
		if err := arrayType.Destroy(unsafe.Pointer(&word)); err != nil {
			t.Errorf("Destroy array: %v", err)
		}
	}()

	hdr, err := swiftarray.ReadHeader(buffer)
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	t.Logf("metadata=%#x refcounts=%#x count=%d capAndFlags=%#x capacity=%d",
		hdr.Metadata, hdr.RefCounts, hdr.Count, hdr.CapacityAndFlags, hdr.Capacity())

	if hdr.Count != count {
		t.Errorf("Count = %d, want %d", hdr.Count, count)
	}
	if hdr.Capacity() < count {
		t.Errorf("Capacity() = %d, want at least %d", hdr.Capacity(), count)
	}
	if hdr.BridgedVerbatim() {
		t.Error("BridgedVerbatim() = true for an array of Int")
	}
	if hdr.Metadata == 0 {
		t.Error("Metadata = 0, want the storage class metadata")
	}

	// The elements follow the 32-byte header. Reading them proves the
	// header's size as well as its fields: a header one word short would
	// put this pointer inside the last header word.
	data := unsafe.Add(buffer, unsafe.Sizeof(swiftarray.Header{}))
	for i := 0; i < count; i++ {
		p := swiftarray.ElementPointer(data, i, unsafe.Sizeof(int(0)))
		if got, want := *(*int)(p), i*10; got != want {
			t.Errorf("element %d = %d, want %d", i, got, want)
		}
	}
}
