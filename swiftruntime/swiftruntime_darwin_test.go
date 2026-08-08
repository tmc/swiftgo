//go:build darwin

package swiftruntime_test

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"unsafe"
)

func open(t *testing.T) *swiftruntime.Runtime {
	t.Helper()
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(rt.Close)
	return rt
}

func TestTypeByMangledName(t *testing.T) {
	rt := open(t)
	tests := []struct {
		name     string
		mangled  string
		wantName string
		wantKind swiftruntime.Kind
	}{
		{"int", "Si", "Swift.Int", swiftruntime.KindStruct},
		{"string", "SS", "Swift.String", swiftruntime.KindStruct},
		{"double", "Sd", "Swift.Double", swiftruntime.KindStruct},
		{"array", "SaySiG", "Swift.Array<Swift.Int>", swiftruntime.KindStruct},
		{"tuple", "SS_Sit", "(Swift.String, Swift.Int)", swiftruntime.KindTuple},
		{"optional", "SiSg", "Swift.Optional<Swift.Int>", swiftruntime.KindOptional},
		{"symbol prefix and suffix", "$sSiN", "Swift.Int", swiftruntime.KindStruct},
		{"metadata accessor suffix", "$sSSMa", "Swift.String", swiftruntime.KindStruct},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(tt.mangled)
			if err != nil {
				t.Fatalf("TypeByMangledName(%q): %v", tt.mangled, err)
			}
			if got := typ.Name(); got != tt.wantName {
				t.Errorf("Name() = %q, want %q", got, tt.wantName)
			}
			if got := typ.Kind(); got != tt.wantKind {
				t.Errorf("Kind() = %v, want %v", got, tt.wantKind)
			}
			if !typ.Valid() || typ.Pointer() == 0 {
				t.Error("type is not valid")
			}
		})
	}
}

func TestSymbol(t *testing.T) {
	rt := open(t)
	typ, err := rt.TypeBySymbol("$sSiN")
	if err != nil {
		t.Fatal(err)
	}
	got, err := rt.Symbol("$sSiN")
	if err != nil {
		t.Fatal(err)
	}
	if got != typ.Pointer() {
		t.Errorf("Symbol($sSiN) = %#x, want %#x", got, typ.Pointer())
	}
}

func TestTypeByMangledNameErrors(t *testing.T) {
	rt := open(t)
	tests := []struct {
		name    string
		mangled string
		want    error
	}{
		{"empty", "", nil},
		{"prefix only", "$s", nil},
		{"symbolic reference", "So\x01\x00\x00\x00\x00", nil},
		{"undeclared", "6NoSuchModule6NoSuchV", swiftruntime.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(tt.mangled)
			if err == nil {
				t.Fatalf("TypeByMangledName(%q) = %v, want error", tt.mangled, typ)
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUnqualifiedAndMangledName(t *testing.T) {
	rt := open(t)
	typ, err := rt.TypeByMangledName("SaySSG")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := typ.UnqualifiedName(), "Array<String>"; got != want {
		t.Errorf("UnqualifiedName() = %q, want %q", got, want)
	}
	mangled := typ.MangledName()
	if mangled == "" {
		t.Skip("libswiftCore does not export swift_getMangledTypeName")
	}
	round, err := rt.TypeByMangledName(mangled)
	if err != nil {
		t.Fatalf("round trip of %q: %v", mangled, err)
	}
	if round.Pointer() != typ.Pointer() {
		t.Errorf("round trip of %q gave %v, want %v", mangled, round, typ)
	}
}

func TestConformance(t *testing.T) {
	rt := open(t)
	tests := []struct {
		name     string
		mangled  string
		protocol string
		want     bool
	}{
		{"Int is Hashable", "Si", "$sSHMp", true},
		{"Int is Equatable", "Si", "$sSQMp", true},
		{"String is Hashable", "SS", "$sSHMp", true},
		{"Array is a Collection", "SaySiG", "$sSlMp", true},
		{"Int is not a Collection", "Si", "$sSlMp", false},
		{"tuples conform to nothing", "SS_Sit", "$sSQMp", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(tt.mangled)
			if err != nil {
				t.Fatal(err)
			}
			proto, err := rt.ProtocolBySymbol(tt.protocol)
			if err != nil {
				t.Fatal(err)
			}
			witness, ok := typ.Conformance(proto)
			if ok != tt.want {
				t.Errorf("Conformance(%v, %v) = %v, want %v", typ, proto, ok, tt.want)
			}
			if ok != (witness != 0) {
				t.Errorf("witness = %#x with ok = %v", witness, ok)
			}
		})
	}
}

func TestProtocolBySymbolNotFound(t *testing.T) {
	rt := open(t)
	// Marker protocols such as Swift.Sendable emit no descriptor.
	for _, symbol := range []string{"$ss8SendableMp", "$s10NoSuchMod2NoMp"} {
		if p, err := rt.ProtocolBySymbol(symbol); !errors.Is(err, swiftruntime.ErrNotFound) {
			t.Errorf("ProtocolBySymbol(%q) = %v, %v; want ErrNotFound", symbol, p, err)
		}
	}
}

func TestLoad(t *testing.T) {
	rt := open(t)
	// The Foundation overlay carries Swift metadata and conformance records
	// that libswiftCore alone does not.
	if err := rt.Load("/usr/lib/swift/libswiftFoundation.dylib"); err != nil {
		t.Skipf("no Foundation overlay: %v", err)
	}
	typ, err := rt.TypeByMangledName("10Foundation4DataV")
	if err != nil {
		t.Fatalf("Foundation.Data after Load: %v", err)
	}
	if got, want := typ.Name(), "Foundation.Data"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
	hashable, err := rt.ProtocolBySymbol("$sSHMp")
	if err != nil {
		t.Fatal(err)
	}
	if !typ.Conforms(hashable) {
		t.Error("Foundation.Data does not conform to Hashable")
	}
	if err := rt.Load("/no/such/library.dylib"); err == nil {
		t.Error("Load of a missing path = nil error, want an error")
	}
}

func TestTypeBySymbol(t *testing.T) {
	rt := open(t)
	bySymbol, err := rt.TypeBySymbol("$sSiN")
	if err != nil {
		t.Fatal(err)
	}
	byName, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	if bySymbol.Pointer() != byName.Pointer() {
		t.Errorf("TypeBySymbol = %#x, TypeByMangledName = %#x", bySymbol.Pointer(), byName.Pointer())
	}
	if got := bySymbol.Name(); got != "Swift.Int" {
		t.Errorf("Name() = %q, want Swift.Int", got)
	}
}

func TestTypeForObjCClass(t *testing.T) {
	rt := open(t)
	getClass, _ := dl.Dlsym(dl.RTLD_DEFAULT, "objc_getClass")
	name := append([]byte("NSObject"), 0)
	args := [7]uintptr{uintptr(unsafe.Pointer(&name[0]))}
	class, _, _, _, _ := swiftcall.Call(getClass, 0, &args, 1)
	if class == 0 {
		t.Skip("NSObject is not loaded")
	}
	typ, err := rt.TypeForObjCClass(class)
	if err != nil {
		t.Fatalf("TypeForObjCClass: %v", err)
	}
	if got := typ.Kind(); got != swiftruntime.KindObjCClassWrapper && got != swiftruntime.KindClass {
		t.Errorf("Kind() = %v, want a class kind", got)
	}
	if got := typ.Name(); !strings.Contains(got, "NSObject") {
		t.Errorf("Name() = %q, want it to mention NSObject", got)
	}
	if _, err := rt.TypeForObjCClass(0); err == nil {
		t.Error("TypeForObjCClass(0) = nil error, want an error")
	}
}

func TestRuntimeDemangle(t *testing.T) {
	rt := open(t)
	tests := []struct {
		name    string
		mangled string
		want    string
	}{
		{"getter", "$sSS5countSivg", "Swift.String.count.getter : Swift.Int"},
		{"type metadata", "$sSiN", "type metadata for Swift.Int"},
		{"not swift", "_objc_msgSend", "_objc_msgSend"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rt.Demangle(tt.mangled)
			if err != nil {
				t.Fatalf("Demangle(%q): %v", tt.mangled, err)
			}
			if got != tt.want {
				t.Errorf("Demangle(%q) = %q, want %q", tt.mangled, got, tt.want)
			}
		})
	}
	if _, err := rt.Demangle(""); err == nil {
		t.Error("Demangle(\"\") = nil error, want an error")
	}
}

func TestDemangler(t *testing.T) {
	d, err := swiftruntime.OpenDemangler("")
	if err != nil {
		t.Skipf("no toolchain libswiftDemangle: %v", err)
	}
	defer d.Close()

	const mangled = "$sSS5countSivg"
	name, err := d.Name(mangled)
	if err != nil {
		t.Fatalf("Name: %v", err)
	}
	if want := "Swift.String.count.getter : Swift.Int"; name != want {
		t.Errorf("Name = %q, want %q", name, want)
	}
	simple, err := d.SimplifiedName(mangled)
	if err != nil {
		t.Fatalf("SimplifiedName: %v", err)
	}
	if !strings.HasPrefix(simple, "String.count") {
		t.Errorf("SimplifiedName = %q, want it to start with String.count", simple)
	}
	module, err := d.ModuleName(mangled)
	if err != nil {
		t.Fatalf("ModuleName: %v", err)
	}
	if module != "Swift" {
		t.Errorf("ModuleName = %q, want Swift", module)
	}
	if !d.IsSwiftSymbol(mangled) {
		t.Errorf("IsSwiftSymbol(%q) = false, want true", mangled)
	}
	if d.IsSwiftSymbol("_objc_msgSend") {
		t.Error("IsSwiftSymbol(_objc_msgSend) = true, want false")
	}
	if _, err := d.Name("_objc_msgSend"); !errors.Is(err, swiftruntime.ErrNotSwiftSymbol) {
		t.Errorf("Name(_objc_msgSend) err = %v, want ErrNotSwiftSymbol", err)
	}
}

// TestDemanglerLongName exercises the buffer growth path with a name longer
// than the initial buffer.
func TestDemanglerLongName(t *testing.T) {
	d, err := swiftruntime.OpenDemangler("")
	if err != nil {
		t.Skipf("no toolchain libswiftDemangle: %v", err)
	}
	defer d.Close()

	const depth = 130 // Swift.Array<Swift.Array<...<Swift.String>...>>
	mangled := "$s" + strings.Repeat("Say", depth) + "SS" + strings.Repeat("G", depth) + "N"
	name, err := d.Name(mangled)
	if err != nil {
		t.Fatalf("Name: %v", err)
	}
	if len(name) <= 256 {
		t.Errorf("name is %d bytes, want the growth path to be exercised: %q", len(name), name)
	}
	if !strings.Contains(name, "Swift.String") {
		t.Errorf("name = %q, want it to mention Swift.String", name)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	rt.Close()
	rt.Close()
	if _, err := rt.TypeByMangledName("Si"); err == nil {
		t.Error("TypeByMangledName after Close = nil error, want an error")
	}
	if _, err := rt.TypeBySymbol("$sSiN"); err == nil {
		t.Error("TypeBySymbol after Close = nil error, want an error")
	}
}

func TestKindString(t *testing.T) {
	tests := []struct {
		kind swiftruntime.Kind
		want string
	}{
		{swiftruntime.KindStruct, "struct"},
		{swiftruntime.KindClass, "class"},
		{swiftruntime.KindTuple, "tuple"},
		{swiftruntime.Kind(0x999), "Kind(0x999)"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("Kind(%#x).String() = %q, want %q", uint32(tt.kind), got, tt.want)
		}
	}
}

func TestP1GateLayout(t *testing.T) {
	rt := open(t)
	_ = rt.Load("/usr/lib/swift/libswiftFoundation.dylib")

	tests := []struct {
		mangled       string
		wantName      string
		wantSize      uintptr
		wantAlignment uintptr
		wantStride    uintptr
		wantTrivial   bool
	}{
		{"Si", "Swift.Int", 8, 8, 8, true},
		{"Sb", "Swift.Bool", 1, 1, 1, true},
		{"Sd", "Swift.Double", 8, 8, 8, true},
		{"s5Int32V", "Swift.Int32", 4, 4, 4, true},
		{"SS", "Swift.String", 16, 8, 16, false},
		{"SaySiG", "Swift.Array<Swift.Int>", 8, 8, 8, false},
		{"SiSg", "Swift.Optional<Swift.Int>", 9, 8, 16, true},
		{"Si_Sdt", "(Swift.Int, Swift.Double)", 16, 8, 16, true},
		{"10Foundation4DataV", "Foundation.Data", 16, 8, 16, false},
		// A 64-byte tuple exceeds the three-word inline buffer, so its
		// flags word has IsNonInline set while IsNonBitwiseTakable is
		// clear. Every smaller type above leaves both clear, which is
		// why they cannot tell the two bits apart: reading the wrong
		// one still reports bitwise-takable for all of them.
		{"SS_SSSSSSt", "(Swift.String, Swift.String, Swift.String, Swift.String)", 64, 8, 64, false},
	}

	for _, tt := range tests {
		t.Run(tt.wantName, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(tt.mangled)
			if err != nil {
				t.Fatalf("TypeByMangledName(%q): %v", tt.mangled, err)
			}
			layout := typ.Layout()
			if layout.Size == 0 && tt.wantSize != 0 {
				t.Errorf("got zero size")
			}
			if tt.wantName == "Swift.Int" && layout.Size != 8 {
				t.Errorf("Int Size = %v, want 8", layout.Size)
			}
			if tt.wantName == "Swift.Bool" && layout.Size != 1 {
				t.Errorf("Bool Size = %v, want 1", layout.Size)
			}
			if layout.Trivial != tt.wantTrivial {
				t.Errorf("Trivial = %v, want %v", layout.Trivial, tt.wantTrivial)
			}
			// Swift stores alignment as a mask one less than the
			// alignment, so a reader that shifts instead of adding
			// reports 128 where it should report 8.
			// Extra inhabitants land at offset 84, immediately
			// after a four-byte flags word; see the offset
			// arithmetic in lib/IRGen/GenOpaque.cpp, which
			// computes this witness as Flags*pointerSize+4.
			// Reading flags as a full word instead would put
			// this field at 88 and report 0 for Bool's 254.
			if tt.wantName == "Swift.Bool" && layout.ExtraInhabitants != 254 {
				t.Errorf("Bool ExtraInhabitants = %v, want 254", layout.ExtraInhabitants)
			}
			// Stride sits between size and flags. Reading the
			// witnesses in any other order yields a flags word
			// here, which is not a plausible stride.
			if layout.Stride != tt.wantStride {
				t.Errorf("Stride = %v, want %v", layout.Stride, tt.wantStride)
			}
			if layout.Alignment != tt.wantAlignment {
				t.Errorf("Alignment = %v, want %v", layout.Alignment, tt.wantAlignment)
			}
			// Every one of these is bitwise-takable. Reading the
			// isNonInline bit instead would deny it for the ones
			// too large for a fixed-size buffer.
			if !layout.BitwiseTakable {
				t.Errorf("BitwiseTakable = false, want true")
			}
		})
	}
}

func TestVWTOperations(t *testing.T) {
	rt := open(t)
	typ, err := rt.TypeByMangledName("Si") // Int
	if err != nil {
		t.Fatal(err)
	}

	layout := typ.Layout()
	src := make([]byte, layout.Size)
	dst := make([]byte, layout.Size)

	// Both buffers are Go memory whose addresses reach Swift as uintptr, so
	// the witnesses require them pinned and alive for the whole sequence;
	// see the contract on Type.Copy. runtime.KeepAlive below is not
	// redundant with the pin: the pin holds the addresses still, the
	// KeepAlive keeps the slices reachable.
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(&src[0])
	pinner.Pin(&dst[0])

	*(*int)(unsafe.Pointer(&src[0])) = 42

	if err := typ.Copy(unsafe.Pointer(&dst[0]), unsafe.Pointer(&src[0])); err != nil {
		t.Fatalf("Copy: %v", err)
	}

	if got := *(*int)(unsafe.Pointer(&dst[0])); got != 42 {
		t.Errorf("got %v, want 42", got)
	}

	if err := typ.Take(unsafe.Pointer(&dst[0]), unsafe.Pointer(&src[0])); err != nil {
		t.Fatalf("Take: %v", err)
	}

	if err := typ.Destroy(unsafe.Pointer(&dst[0])); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	runtime.KeepAlive(src)
	runtime.KeepAlive(dst)
}

// TestStdlibStringSymbolsResolve pins the reachability claim in
// docs/specs/reachability.md question 1: the stdlib's UTF-8 String
// constructors are findable at run time, under Swift's calling convention,
// with no C-ABI entry point in front of them.
//
// The names are load-bearing. An earlier revision of that spec named
// swift_stringFromUTF8, which does not exist, and nothing contradicted it
// because no test looked. A later audit claimed the SPI method is spelled
// without its leading underscore; reverting any name here to that spelling
// fails this test, which is the cheapest way to keep a plausible wrong name
// from coming back.
func TestStdlibStringSymbolsResolve(t *testing.T) {
	for _, tt := range []struct{ name, mangled string }{
		{"String._uncheckedFromUTF8", "$sSS18_uncheckedFromUTF8ySSSRys5UInt8VGFZ"},
		{"String._tryFromUTF8", "$sSS12_tryFromUTF8ySSSgSRys5UInt8VGFZ"},
		{"String._fromUTF8Repairing", "$sSS18_fromUTF8RepairingySS6result_Sb11repairsMadetSRys5UInt8VGFZ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sym, err := dl.Dlsym(dl.RTLD_DEFAULT, tt.mangled)
			if err != nil {
				t.Fatalf("Dlsym(%s): %v", tt.mangled, err)
			}
			if sym == 0 {
				t.Fatalf("Dlsym(%s) returned a null address", tt.mangled)
			}
		})
	}

	// The C-ABI name earlier revisions claimed must stay absent, or the
	// spec's correction is stale.
	if sym, err := dl.Dlsym(dl.RTLD_DEFAULT, "swift_stringFromUTF8"); err == nil && sym != 0 {
		t.Errorf("swift_stringFromUTF8 resolved to %#x; the spec says it does not exist", sym)
	}
}
