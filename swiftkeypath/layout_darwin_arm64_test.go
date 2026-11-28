//go:build darwin && arm64

package swiftkeypath_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftkeypath"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The fixture entry points this file measures against.
//
// The five t3xKeyPath* functions are the calibration oracles: each is the
// compiler's own key path for a property a Go-built pattern also names, so a
// Go-built object is compared against the compiler's rather than trusted.
const (
	symKeyPathS1a      = "$s12swiftfixture13t3xKeyPathS1as08WritablecD0CyAA5AccS1VSiGyF"
	symKeyPathS5e      = "$s12swiftfixture13t3xKeyPathS5es08WritablecD0CyAA5AccS5VSiGyF"
	symKeyPathPackedHi = "$s12swiftfixture18t3xKeyPathPackedHis08WritablecD0CyAA03T3xE0VSbGyF"
	symKeyPathIdentity = "$s12swiftfixture20t3xKeyPathS1Identitys08WritablecD0CyAA03AccE0VAFGyF"
	symKeyPathTracker  = "$s12swiftfixture17t3xKeyPathTrackers08WritablecD0CyAA15NonTrivialValueVAA07DestroyE0CGyF"

	symApplyS1     = "$s12swiftfixture10t3xApplyS1ySis7KeyPathCyAA03AccD0VSiG_AFtF"
	symApplyS5     = "$s12swiftfixture10t3xApplyS5ySis7KeyPathCyAA03AccD0VSiG_AFtF"
	symApplyPacked = "$s12swiftfixture14t3xApplyPackedySbs7KeyPathCyAA03T3xD0VSbG_AFtF"
	symWriteS5     = "$s12swiftfixture10t3xWriteS5ySis15WritableKeyPathCyAA03AccD0VSiG_AFSitF"

	symReadS1a = "$s12swiftfixture16swiftaccxReadS1aySiAA5AccS1VF"
	symReadS5e = "$s12swiftfixture16swiftaccxReadS5eySiAA5AccS5VF"
	// T3xPacked.hi's own getter. It reads the receiver out of the self
	// register rather than taking the root as an argument, which is what
	// the pair table's readSelf says.
	symGetPackedHi = "$s12swiftfixture9T3xPackedV2hiSbvg"

	symMakeNonTrivial   = "$s12swiftfixture19makeNonTrivialValueyAA0cdE0VSiF"
	symGetDestroyCount  = "$s12swiftfixture15getDestroyCountSiyF"
	symInitS1           = "$s12swiftfixture5AccS1V1aACSi_tcfC"
	symInitS5           = "$s12swiftfixture5AccS5V1a1b1c1d1eACSi_S4itcfC"
	symInitPacked       = "$s12swiftfixture9T3xPackedV2lo2hi1nACSi_S2itcfC"
	symMetadataAccS1    = "$s12swiftfixture5AccS1VMa"
	symMetadataAccS5    = "$s12swiftfixture5AccS5VMa"
	symMetadataPacked   = "$s12swiftfixture9T3xPackedVMa"
	nameAccS1           = "12swiftfixture5AccS1V"
	nameAccS5           = "12swiftfixture5AccS5V"
	namePacked          = "12swiftfixture9T3xPackedV"
	nameInt             = "Si"
	nameBool            = "Sb"
	nameNonTrivialValue = "12swiftfixture15NonTrivialValueV"
	nameDestroyTracker  = "12swiftfixture14DestroyTrackerC"
	nameBox             = "12swiftfixture6T3xBoxC"
	nameSimpleEnum      = "12swiftfixture10SimpleEnumO"
)

// The roots' field values. Each Int field is a distinct power of ten so that a
// component reading the neighbouring field, or a root read at the wrong
// indirection, is a recognisable decimal rather than a plausible integer.
//
// T3xPacked's values are chosen for the offset question instead: hi is false at
// offset 1 and n's low byte is 1 at offset 8, so a component that took its
// offset from the field index times eight rather than from the metadata reads
// true where false is correct.
var (
	weightsS1     = []uintptr{6001}
	weightsS5     = []uintptr{1, 20, 300, 4000, 50000}
	weightsPacked = []uintptr{1, 0, 257}
)

var libPath string

func TestMain(m *testing.M) {
	// Cached by the fixture's content and the compiler's version.
	// See internal/fixture: the mutation runner's children would
	// otherwise each rebuild an unchanged 3195-line file.
	dir, err := fixturebuild.Build("-language-mode", "5")
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixture: %v\n", err)
		os.Exit(1)
	}
	libPath = filepath.Join(dir, "libswiftfixture.dylib")
	os.Exit(m.Run())
}

// A rig is the fixture, loaded as an image whose dlsym finds the function
// symbols and into the Swift runtime, whose metadata lookups answer the rest.
type rig struct {
	t     *testing.T
	image *swiftcall.Image
	rt    *swiftruntime.Runtime
	b     *swiftkeypath.Builder
}

func newRig(t *testing.T) *rig {
	t.Helper()
	// The image is opened globally and never closed: a key path object and
	// the metadata inside it are valid only while the image is mapped.
	image, err := swiftcall.Open(libPath)
	if err != nil {
		t.Fatalf("open fixture image: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	if err := rt.Load(libPath); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	b, err := swiftkeypath.New(rt)
	if err != nil {
		t.Fatalf("swiftkeypath.New: %v", err)
	}
	return &rig{t: t, image: image, rt: rt, b: b}
}

func (r *rig) symbol(name string) uintptr {
	r.t.Helper()
	addr, err := r.image.Symbol(name)
	if err != nil {
		r.t.Fatalf("resolve %s: %v", name, err)
	}
	return addr
}

func (r *rig) typeNamed(mangled string) swiftruntime.Type {
	r.t.Helper()
	typ, err := r.rt.TypeByMangledName(mangled)
	if err != nil {
		r.t.Fatalf("metadata %s: %v", mangled, err)
	}
	return typ
}

// call invokes a fixture function of integer arguments returning an Int.
func (r *rig) call(symbol string, args ...uintptr) uintptr {
	r.t.Helper()
	list := make([]swiftcall.Arg, len(args))
	for i, a := range args {
		list[i] = swiftcall.Int(a)
	}
	res, err := swiftcall.Invoke(r.symbol(symbol), 0, 0, list)
	if err != nil {
		r.t.Fatalf("call %s: %v", symbol, err)
	}
	return res.R1
}

// root builds one of the two roots by running the fixture's own initializer
// into an owned buffer, so the layout is Swift's and not this test's.
func (r *rig) root(mangled, metadata, initializer string, fields []uintptr) *swiftruntime.ManagedValue {
	r.t.Helper()
	typ := r.typeNamed(mangled)
	meta, err := swiftcall.Invoke(r.symbol(metadata), 0, 0, nil)
	if err != nil {
		r.t.Fatalf("%s metadata accessor: %v", mangled, err)
	}
	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		r.t.Fatalf("allocate %s: %v", mangled, err)
	}
	args := make([]swiftcall.Arg, len(fields))
	for i, f := range fields {
		args[i] = swiftcall.Int(f)
	}
	if _, err := swiftcall.Invoke(r.symbol(initializer), meta.R1, uintptr(mv.Pointer()), args); err != nil {
		r.t.Fatalf("%s init: %v", mangled, err)
	}
	mv.SetInitialized()
	r.t.Cleanup(func() {
		if err := mv.Destroy(); err != nil {
			r.t.Errorf("destroy %s root: %v", mangled, err)
		}
	})
	return mv
}

// oracleWords reads the first n words of the key path a compiler-emitted
// accessor returns. The accessor hands back a +1 reference, which is released
// once the words are read.
func (r *rig) oracleWords(symbol string, n int) []uintptr {
	r.t.Helper()
	res, err := swiftcall.Invoke(r.symbol(symbol), 0, 0, nil)
	if err != nil {
		r.t.Fatalf("%s: %v", symbol, err)
	}
	if res.R1 == 0 {
		r.t.Fatalf("%s returned nil", symbol)
	}
	out := make([]uintptr, n)
	for i := range out {
		out[i] = *(*uintptr)(rawPointer(res.R1 + uintptr(i)*8))
	}
	r.rt.Release(res.R1)
	return out
}

func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// The words of a key path object this package compares. Word two is left out
// deliberately: it is the lazily computed Objective-C key-path string, which
// the compiler fills in for the identity path and leaves as a sentinel
// otherwise, and it is not a fact about the path.
const (
	wordClass        = 0
	wordBufferHeader = 3
	wordComponent    = 4
)

// pair is one root/value pair under test.
type pair struct {
	name string

	rootName    string
	metadata    string
	initializer string
	fields      []uintptr

	// index is the property's position in the root's field-offset vector,
	// and offset is the byte offset that position must have.
	index  int
	offset uintptr

	// component is the whole component-header word the pattern must carry.
	component uintptr

	// valueName is the runtime mangled name of the property's type, and
	// width is that type's size in bytes: eight for an Int, one for a Bool.
	valueName string
	width     int

	// read is Swift's own reader for the same property, and apply is
	// Swift's own key path application over the same root. readSelf says
	// read is the property's own getter, whose receiver travels in the self
	// register, rather than a free function taking the root as an argument.
	read     string
	readSelf bool
	apply    string

	// oracle is the compiler's own key path for the same property.
	oracle string

	// want is the value the property holds in this pair's root, and written
	// is the value the write half stores into it.
	want    uintptr
	written uintptr
}

// The pairs. They are not one case spelled three ways: the roots differ in size
// (8, 40 and 16), in stored-property count (1, 5 and 3), in the offset of the
// property named (0, 32 and 1), in the whole component-header word, in the
// value type and in the class of the key path object the runtime instantiates.
//
// T3xPacked.hi is the one whose offset is not its index times eight. Without it
// nothing here would separate an offset read from the root's field-offset
// vector from an offset computed as index*8, because every field of AccS1 and
// AccS5 is a word.
var pairs = []pair{
	{
		name: "AccS1.a", rootName: nameAccS1, metadata: symMetadataAccS1,
		initializer: symInitS1, fields: weightsS1,
		index: 0, offset: 0, component: 0x01800000,
		valueName: nameInt, width: 8,
		read: symReadS1a, apply: symApplyS1, oracle: symKeyPathS1a,
		want: 6001, written: 90909,
	},
	{
		name: "AccS5.e", rootName: nameAccS5, metadata: symMetadataAccS5,
		initializer: symInitS5, fields: weightsS5,
		index: 4, offset: 32, component: 0x01800020,
		valueName: nameInt, width: 8,
		read: symReadS5e, apply: symApplyS5, oracle: symKeyPathS5e,
		want: 50000, written: 90909,
	},
	{
		name: "T3xPacked.hi", rootName: namePacked, metadata: symMetadataPacked,
		initializer: symInitPacked, fields: weightsPacked,
		index: 1, offset: 1, component: 0x01800001,
		valueName: nameBool, width: 1,
		read: symGetPackedHi, readSelf: true, apply: symApplyPacked, oracle: symKeyPathPackedHi,
		want: 0, written: 1,
	},
}

// TestT3PairsHaveDifferentLayouts is the precondition of every gate below.
//
// Two pairs that share a layout have tested one case twice. Four respects a key
// path can be built wrongly in are asserted distinct here — the root's size,
// its stored-property count, the named property's byte offset and the whole
// component-header word — and the offset comes from the runtime's own
// field-offset vector rather than from the constants in the table.
func TestT3PairsHaveDifferentLayouts(t *testing.T) {
	r := newRig(t)
	sizes := map[uintptr]string{}
	counts := map[int]string{}
	offsets := map[uintptr]string{}
	components := map[uintptr]string{}
	for _, p := range pairs {
		typ := r.typeNamed(p.rootName)
		got, err := typ.FieldOffsets()
		if err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		if p.index >= len(got) || got[p.index] != p.offset {
			t.Fatalf("%s: field-offset vector %v does not put index %d at %d",
				p.name, got, p.index, p.offset)
		}
		for label, seen := range map[string]bool{
			"size":      record(sizes, typ.Layout().Size, p.name),
			"offset":    record(offsets, p.offset, p.name),
			"component": record(components, p.component, p.name),
		} {
			if seen {
				t.Errorf("%s shares its %s with another pair, so the two are one case tested twice", p.name, label)
			}
		}
		if record(counts, len(got), p.name) {
			t.Errorf("%s shares its field count with another pair", p.name)
		}
	}
	if len(sizes) != len(pairs) || len(counts) != len(pairs) || len(offsets) != len(pairs) || len(components) != len(pairs) {
		t.Fatalf("%d sizes, %d field counts, %d offsets and %d component words over %d pairs",
			len(sizes), len(counts), len(offsets), len(components), len(pairs))
	}
}

// record adds v to seen under name and reports whether it was already there.
func record[K comparable](seen map[K]string, v K, name string) bool {
	if _, dup := seen[v]; dup {
		return true
	}
	seen[v] = name
	return false
}

// TestT3PairsExecuteAgainstTheCompiler is the root/value pair gate.
//
// Each pair is checked three ways, in this order:
//
//  1. Calibration. The Go-built object's class, buffer header and component are
//     compared with the compiler's own key path for the same property. This is
//     what makes the pattern format measured rather than trusted, and it is
//     first so that a transposed Root and Value fail here — a key path claiming
//     KeyPath<Int, AccS5> instantiates a different class — before anything
//     copies forty bytes into an eight-byte buffer. An offset taken from the
//     field index instead of the metadata fails here too, on T3xPacked.hi.
//  2. Reading, against Swift's own reader for the same property and against
//     Swift's own application of a key path over the same root.
//  3. Writing, against Swift's own write through a key path.
func TestT3PairsExecuteAgainstTheCompiler(t *testing.T) {
	r := newRig(t)
	for _, p := range pairs {
		t.Run(p.name, func(t *testing.T) {
			valueType := r.typeNamed(p.valueName)
			root := r.root(p.rootName, p.metadata, p.initializer, p.fields)
			path, err := r.b.Field(r.typeNamed(p.rootName), p.index, valueType, swiftkeypath.Writable)
			if err != nil {
				t.Fatalf("Field: %v", err)
			}
			defer func() {
				if err := path.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			}()

			got, err := path.Words(wordComponent + 1)
			if err != nil {
				t.Fatalf("Words: %v", err)
			}
			want := r.oracleWords(p.oracle, wordComponent+1)
			for _, w := range []struct {
				index int
				what  string
			}{
				{wordClass, "class"},
				{wordBufferHeader, "buffer header"},
				{wordComponent, "component"},
			} {
				if got[w.index] != want[w.index] {
					t.Fatalf("%s word %d (%s) = %#x, the compiler's own key path has %#x",
						p.name, w.index, w.what, got[w.index], want[w.index])
				}
			}
			if got[wordComponent] != p.component {
				t.Fatalf("%s component = %#x, want %#x", p.name, got[wordComponent], p.component)
			}

			// Reading. Swift answers twice, once without a key path
			// and once through one, and both must agree with Go.
			value, err := path.Get(root.Pointer())
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			read := loadWord(value.Pointer(), p.width)
			if err := value.Destroy(); err != nil {
				t.Fatalf("destroy value: %v", err)
			}
			if direct := r.readProperty(p, root.Pointer()); read != direct {
				t.Errorf("Get = %d, Swift's own reader = %d", read, direct)
			}
			if applied := r.call(p.apply, path.Object(), uintptr(root.Pointer())); read != applied {
				t.Errorf("Get = %d, Swift applying the same key path = %d", read, applied)
			}
			if read != p.want {
				t.Errorf("Get = %d, want %d", read, p.want)
			}

			// Writing. The new value is consumed by the setter, so it
			// is handed over and not destroyed here.
			newValue, err := swiftruntime.NewManagedValue(valueType)
			if err != nil {
				t.Fatal(err)
			}
			storeWord(newValue.Pointer(), p.width, p.written)
			newValue.SetInitialized()
			if err := path.Set(root.Pointer(), newValue); err != nil {
				t.Fatalf("Set: %v", err)
			}
			if after := r.readProperty(p, root.Pointer()); after != p.written {
				t.Errorf("after Set, Swift reads %d, want %d", after, p.written)
			}
			if p.name == "AccS5.e" {
				if oracle := r.call(symWriteS5, path.Object(), uintptr(root.Pointer()), p.written); oracle != p.written {
					t.Errorf("Swift writing through the same key path leaves %d, want %d", oracle, p.written)
				}
			}
		})
	}
}

// readProperty asks Swift for the property this pair names, out of the root at
// root, through whichever entry point the pair declares.
func (r *rig) readProperty(p pair, root unsafe.Pointer) uintptr {
	r.t.Helper()
	if !p.readSelf {
		return r.call(p.read, uintptr(root))
	}
	res, err := swiftcall.Invoke(r.symbol(p.read), uintptr(root), 0, nil)
	if err != nil {
		r.t.Fatalf("call %s: %v", p.read, err)
	}
	return res.R1
}

// loadWord and storeWord read and write a value of the given byte width. A Bool
// is one byte and an Int is eight, and reading the wider one out of the
// narrower storage would take seven bytes of whatever follows it.
func loadWord(p unsafe.Pointer, width int) uintptr {
	if width == 1 {
		return uintptr(*(*byte)(p))
	}
	return *(*uintptr)(p)
}

func storeWord(p unsafe.Pointer, width int, v uintptr) {
	if width == 1 {
		*(*byte)(p) = byte(v)
		return
	}
	*(*uintptr)(p) = v
}

// TestT3IdentityKeyPath covers the path with no components at all.
//
// Its buffer header is bare — no component bytes — and its Value type is its
// Root type, so reading through it copies the whole root. It is a class
// instance like any other path and is owned the same way.
func TestT3IdentityKeyPath(t *testing.T) {
	r := newRig(t)
	accS1 := r.typeNamed(nameAccS1)
	path, err := r.b.Identity(accS1)
	if err != nil {
		t.Fatalf("Identity: %v", err)
	}
	defer path.Close()

	got, err := path.Words(wordComponent + 1)
	if err != nil {
		t.Fatal(err)
	}
	want := r.oracleWords(symKeyPathIdentity, wordComponent+1)
	if got[wordClass] != want[wordClass] {
		t.Errorf("identity class = %#x, the compiler's is %#x", got[wordClass], want[wordClass])
	}
	if got[wordBufferHeader] != want[wordBufferHeader] {
		t.Errorf("identity buffer header = %#x, the compiler's is %#x", got[wordBufferHeader], want[wordBufferHeader])
	}
	if got[wordBufferHeader]&0x00ffffff != 0 {
		t.Errorf("identity buffer header %#x claims %d component bytes", got[wordBufferHeader], got[wordBufferHeader]&0x00ffffff)
	}
	if path.Value().Pointer() != path.Root().Pointer() {
		t.Errorf("identity value is %s, not its root %s", path.Value().Name(), path.Root().Name())
	}

	root := r.root(nameAccS1, symMetadataAccS1, symInitS1, weightsS1)
	value, err := path.Get(root.Pointer())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer value.Destroy()
	if got, want := *(*uintptr)(value.Pointer()), weightsS1[0]; got != want {
		t.Errorf("identity Get = %d, want the whole root %d", got, want)
	}
	if got := r.call(symReadS1a, uintptr(value.Pointer())); got != weightsS1[0] {
		t.Errorf("Swift reads %d out of the copy the identity path made, want %d", got, weightsS1[0])
	}
}

// TestT3TranspositionIsSilent is the demonstration behind the calibration gate:
// applying one pair's key path to the other pair's root is a wrong answer with
// no fault and no diagnostic, which is why the class word is asserted before
// any value is read.
//
// The cross-application is done into a buffer of the larger root's type, so the
// read that goes thirty-two bytes into an eight-byte value stays inside memory
// this test owns. That is a courtesy to the test process; the runtime offers no
// such courtesy and no error either.
func TestT3TranspositionIsSilent(t *testing.T) {
	r := newRig(t)
	intType := r.typeNamed(nameInt)

	wide, err := r.b.Field(r.typeNamed(nameAccS5), 4, intType, swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer wide.Close()
	narrow, err := r.b.Field(r.typeNamed(nameAccS1), 0, intType, swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer narrow.Close()

	w, err := wide.Words(wordClass + 1)
	if err != nil {
		t.Fatal(err)
	}
	n, err := narrow.Words(wordClass + 1)
	if err != nil {
		t.Fatal(err)
	}
	if w[wordClass] == n[wordClass] {
		t.Fatalf("both pairs instantiate class %#x, so a transposition between them is invisible in the object", w[wordClass])
	}

	// A forty-byte buffer whose first eight bytes are the narrow root's
	// value. Reading it as AccS5.e reaches offset 32, which is in the
	// buffer and is not the answer.
	scratch, err := swiftruntime.NewManagedValue(r.typeNamed(nameAccS5))
	if err != nil {
		t.Fatal(err)
	}
	defer scratch.Discard()
	words := (*[5]uintptr)(scratch.Pointer())
	*words = [5]uintptr{weightsS1[0], 0, 0, 0, 444444}

	right, err := narrow.Get(scratch.Pointer())
	if err != nil {
		t.Fatal(err)
	}
	defer right.Destroy()
	wrong, err := wide.Get(scratch.Pointer())
	if err != nil {
		t.Fatalf("applying the wide pair's key path to the narrow root faulted: %v", err)
	}
	defer wrong.Destroy()

	if got := *(*uintptr)(right.Pointer()); got != weightsS1[0] {
		t.Fatalf("the narrow path reads %d, want %d", got, weightsS1[0])
	}
	if got := *(*uintptr)(wrong.Pointer()); got != 444444 {
		t.Fatalf("the transposed read gave %d, want the plausible integer 444444", got)
	}
	t.Log("a key path applied to the wrong root returned 444444 where 6001 was correct, with no fault")
}

// TestT3OwnershipIsRetainRelease is the ownership ledger, in the two halves the
// object and its value need.
//
// A key path is a class instance, so its ownership is a reference count and not
// a value witness destroy. The count has a floor of one that is not a leak:
// swift_getKeyPath instantiates into the pattern's cache and keeps a reference
// there for as long as the pattern is mapped, and the package's pattern cache
// holds every pattern for the life of the process. The condition is deterministic — it depends on
// how many times the pattern has been used, not on the host — and the
// assertions below are therefore exact deltas around a scope, never absolute
// counts.
//
// The second half is the value the read produced. swift_getAtKeyPath returns it
// at +1, so a class-valued key path read that is not destroyed leaks, and the
// happy path answers correctly either way. The unbalanced control at the end is
// what makes the balanced run evidence.
func TestT3OwnershipIsRetainRelease(t *testing.T) {
	r := newRig(t)
	accS5 := r.typeNamed(nameAccS5)
	intType := r.typeNamed(nameInt)

	// The object half.
	first, err := r.b.Field(accS5, 4, intType, swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	base, err := first.RetainCount()
	if err != nil {
		t.Fatal(err)
	}
	if base != 2 {
		t.Fatalf("a fresh key path's count is %d, want 2: one for the pattern's cache and one for this Path", base)
	}
	second, err := r.b.Field(accS5, 4, intType, swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	if first.Object() != second.Object() {
		t.Fatalf("the same pattern produced two objects, %#x and %#x", first.Object(), second.Object())
	}
	if got, err := first.RetainCount(); err != nil || got != base+1 {
		t.Fatalf("a second Path over one pattern left the count at %d (%v), want %d", got, err, base+1)
	}
	if err := first.Retain(); err != nil {
		t.Fatal(err)
	}
	if got, _ := first.RetainCount(); got != base+2 {
		t.Fatalf("after Retain the count is %d, want %d", got, base+2)
	}
	r.rt.Release(first.Object())
	if got, _ := first.RetainCount(); got != base+1 {
		t.Fatalf("after the matching release the count is %d, want %d", got, base+1)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := first.RetainCount(); got != base {
		t.Fatalf("after closing the second Path the count is %d, want %d", got, base)
	}
	// Close is exactly once: a second call must not release again.
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := first.RetainCount(); got != base {
		t.Fatalf("a second Close released the object again: count %d, want %d", got, base)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	// The value half. Reading a class out of a struct root produces a +1
	// reference the caller owes, and the fixture's DestroyTracker counts
	// the deinit that proves whether it was given back.
	tracker, err := r.b.Field(r.typeNamed(nameNonTrivialValue), 0, r.typeNamed(nameDestroyTracker), swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer tracker.Close()

	for _, tc := range []struct {
		name    string
		balance bool
		want    int
	}{
		{"balanced", true, 1},
		{"leaked", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := int(r.call(symGetDestroyCount))
			root, err := swiftruntime.NewManagedValue(r.typeNamed(nameNonTrivialValue))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := swiftcall.Invoke(r.symbol(symMakeNonTrivial), 0, uintptr(root.Pointer()), []swiftcall.Arg{swiftcall.Int(7)}); err != nil {
				t.Fatal(err)
			}
			root.SetInitialized()

			value, err := tracker.Get(root.Pointer())
			if err != nil {
				t.Fatal(err)
			}
			if got := int(r.call(symGetDestroyCount)); got != before {
				t.Fatalf("reading a class out of the root ran %d deinits", got-before)
			}
			if tc.balance {
				if err := value.Destroy(); err != nil {
					t.Fatal(err)
				}
			} else {
				// Dropping the buffer without the destroy
				// witness is the leak, and it is the control:
				// every answer above is the same either way.
				value.Discard()
			}
			if got := int(r.call(symGetDestroyCount)); got != before {
				t.Fatalf("the root still holds the tracker, yet %d deinits have run", got-before)
			}
			if err := root.Destroy(); err != nil {
				t.Fatal(err)
			}
			if got := int(r.call(symGetDestroyCount)) - before; got != tc.want {
				t.Fatalf("%d deinits over the scope, want %d", got, tc.want)
			}
		})
	}
}

// TestT3Refusals holds the package's refusals to their exact strings. A refusal
// no input can produce is worse than none, so every string here is produced by
// a call this test makes.
func TestT3Refusals(t *testing.T) {
	r := newRig(t)
	accS1 := r.typeNamed(nameAccS1)
	accS5 := r.typeNamed(nameAccS5)
	intType := r.typeNamed(nameInt)
	box := r.typeNamed(nameBox)
	enum := r.typeNamed(nameSimpleEnum)

	cases := []struct {
		name string
		call func() error
		want string
	}{
		{
			name: "a class root, whose key path is reference-writable",
			call: func() error {
				_, err := r.b.Field(box, 0, intType, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: swiftfixture.T3xBox is a class root; only a struct root's stored property is measured",
		},
		{
			name: "an enum root, which has no field-offset vector",
			call: func() error {
				_, err := r.b.Field(enum, 0, intType, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: swiftfixture.SimpleEnum is a enum root; only a struct root's stored property is measured",
		},
		{
			name: "a field index the root does not have",
			call: func() error {
				_, err := r.b.Field(accS1, 3, intType, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: swiftfixture.AccS1 has 1 stored properties; index 3 names none",
		},
		{
			name: "a negative field index",
			call: func() error {
				_, err := r.b.Field(accS5, -1, intType, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: swiftfixture.AccS5 has 5 stored properties; index -1 names none",
		},
		{
			name: "an invalid root type",
			call: func() error {
				_, err := r.b.Field(swiftruntime.Type{}, 0, intType, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: invalid root type",
		},
		{
			name: "an invalid value type",
			call: func() error {
				_, err := r.b.Field(accS1, 0, swiftruntime.Type{}, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: invalid value type",
		},
		{
			name: "writing through a read-only path",
			call: func() error {
				path, err := r.b.Field(accS1, 0, intType, swiftkeypath.ReadOnly)
				if err != nil {
					return err
				}
				defer path.Close()
				value, err := swiftruntime.NewManagedValue(intType)
				if err != nil {
					return err
				}
				value.SetInitialized()
				err = path.Set(r.root(nameAccS1, symMetadataAccS1, symInitS1, weightsS1).Pointer(), value)
				value.Discard()
				return err
			},
			want: "swiftkeypath: key path over swiftfixture.AccS1 is read-only; its component carries no setter",
		},
		{
			name: "setting a value of the wrong type",
			call: func() error {
				path, err := r.b.Field(accS1, 0, intType, swiftkeypath.Writable)
				if err != nil {
					return err
				}
				defer path.Close()
				value, err := swiftruntime.NewManagedValue(accS5)
				if err != nil {
					return err
				}
				value.SetInitialized()
				err = path.Set(r.root(nameAccS1, symMetadataAccS1, symInitS1, weightsS1).Pointer(), value)
				value.Discard()
				return err
			},
			want: "swiftkeypath: value is a swiftfixture.AccS5, not the key path's Swift.Int",
		},
		{
			name: "reading through a closed path",
			call: func() error {
				path, err := r.b.Field(accS1, 0, intType, swiftkeypath.Writable)
				if err != nil {
					return err
				}
				if err := path.Close(); err != nil {
					return err
				}
				_, err = path.Get(r.root(nameAccS1, symMetadataAccS1, symInitS1, weightsS1).Pointer())
				return err
			},
			want: "swiftkeypath: closed or zero key path",
		},
		{
			name: "a nil runtime",
			call: func() error {
				_, err := swiftkeypath.New(nil)
				return err
			},
			want: "swiftkeypath: nil runtime",
		},
		{
			name: "a nil Builder",
			call: func() error {
				var b *swiftkeypath.Builder
				_, err := b.Field(accS1, 0, intType, swiftkeypath.Writable)
				return err
			},
			want: "swiftkeypath: nil Builder",
		},
		{
			name: "a nil root",
			call: func() error {
				path, err := r.b.Field(accS1, 0, intType, swiftkeypath.Writable)
				if err != nil {
					return err
				}
				defer path.Close()
				_, err = path.Get(nil)
				return err
			},
			want: "swiftkeypath: nil root",
		},
		{
			name: "a value that holds nothing",
			call: func() error {
				path, err := r.b.Field(accS1, 0, intType, swiftkeypath.Writable)
				if err != nil {
					return err
				}
				defer path.Close()
				value, err := swiftruntime.NewManagedValue(intType)
				if err != nil {
					return err
				}
				// Never marked initialized: the buffer holds zeroes,
				// which are not a value.
				err = path.Set(r.root(nameAccS1, symMetadataAccS1, symInitS1, weightsS1).Pointer(), value)
				value.Discard()
				return err
			},
			want: "swiftkeypath: no value to set",
		},
		{
			name: "a negative word count",
			call: func() error {
				path, err := r.b.Field(accS1, 0, intType, swiftkeypath.Writable)
				if err != nil {
					return err
				}
				defer path.Close()
				_, err = path.Words(-1)
				return err
			},
			want: "swiftkeypath: -1 words",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("no error")
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
			t.Log(err)
		})
	}
}

// TestT3WriteThroughAReadOnlyPathIsPrevented records what this package does not
// claim.
//
// A read-only component is not a wrong-answer hazard the way a transposed root
// is. The runtime does not check the component's mutable flag against the entry
// point: it jumps to the instantiated component's null setter and the process
// dies at PC zero. So the defect cannot be constructed from outside this
// package at all — Set refuses before the call — and refusing is prevention,
// not gate coverage. The assertion here is that the refusal happens before the
// runtime is reached, which is the only part that can be tested.
func TestT3WriteThroughAReadOnlyPathIsPrevented(t *testing.T) {
	r := newRig(t)
	accS1 := r.typeNamed(nameAccS1)
	intType := r.typeNamed(nameInt)
	root := r.root(nameAccS1, symMetadataAccS1, symInitS1, weightsS1)

	readOnly, err := r.b.Field(accS1, 0, intType, swiftkeypath.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	if got, want := readOnly.Access().String(), "read-only"; got != want {
		t.Errorf("Access = %q, want %q", got, want)
	}

	// The read-only path still reads, and reads the same answer, so the
	// refusal is about the setter and nothing else.
	value, err := readOnly.Get(root.Pointer())
	if err != nil {
		t.Fatalf("Get through a read-only path: %v", err)
	}
	defer value.Destroy()
	if got := *(*uintptr)(value.Pointer()); got != weightsS1[0] {
		t.Errorf("read-only Get = %d, want %d", got, weightsS1[0])
	}

	// The object differs from the writable one in its class, which is what
	// makes the two distinguishable at all.
	writable, err := r.b.Field(accS1, 0, intType, swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer writable.Close()
	ro, err := readOnly.Words(wordComponent + 1)
	if err != nil {
		t.Fatal(err)
	}
	rw, err := writable.Words(wordComponent + 1)
	if err != nil {
		t.Fatal(err)
	}
	if ro[wordClass] == rw[wordClass] {
		t.Errorf("read-only and writable paths share class %#x", ro[wordClass])
	}
	if ro[wordComponent] == rw[wordComponent] {
		t.Errorf("read-only and writable paths share component %#x", ro[wordComponent])
	}
	if ro[wordComponent]&0x00800000 != 0 {
		t.Errorf("the read-only component %#x has the mutable flag set", ro[wordComponent])
	}
}

// TestT3PatternCacheSeparatesTheValueType holds the Root fixed and varies the
// Value, which is the axis the three calibration pairs do not cover.
//
// Those pairs run along a diagonal: AccS1/Int, AccS5/Int, T3xPacked/Bool. Two
// share a Value and none share a Root, so a pattern cache keyed on the Root
// alone answers every one of them correctly. It is wrong all the same — the
// Root and Value mangled names are both written into the pattern, and a cache
// that forgets the Value hands back a pattern whose Value is somebody else's.
// The two paths here differ in nothing but the Value, so a key that drops it
// collapses them into one object.
//
// The second path is a transposition: AccS1's field 0 is an Int, not a Bool.
// Building it is allowed — TestT3TranspositionIsSilent records that the runtime
// does not check — and it is never applied here. What it is for is to be the
// same request with one name changed.
func TestT3PatternCacheSeparatesTheValueType(t *testing.T) {
	r := newRig(t)
	accS1 := r.typeNamed(nameAccS1)

	asInt, err := r.b.Field(accS1, 0, r.typeNamed(nameInt), swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer asInt.Close()
	asBool, err := r.b.Field(accS1, 0, r.typeNamed(nameBool), swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer asBool.Close()

	if asInt.Object() == asBool.Object() {
		t.Fatalf("AccS1/Int and AccS1/Bool instantiate one object %#x, so the pattern cache is blind to the value type", asInt.Object())
	}
	i, err := asInt.Words(wordComponent + 1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := asBool.Words(wordComponent + 1)
	if err != nil {
		t.Fatal(err)
	}

	// The component is byte-identical — same offset, same flags — so the
	// component is not what tells the two apart, and a cache keyed on the
	// component would be just as blind as one keyed on the Root.
	if i[wordComponent] != b[wordComponent] {
		t.Errorf("components differ (%#x, %#x); the two paths were meant to differ only in the value type", i[wordComponent], b[wordComponent])
	}
	if i[wordClass] == b[wordClass] {
		t.Errorf("both paths instantiate class %#x", i[wordClass])
	}
}

func TestPathCloseAfterRuntimeCloseReleasesRefcount(t *testing.T) {
	rt1, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	rtCheck, err := swiftruntime.Open()
	if err != nil {
		rt1.Close()
		t.Fatal(err)
	}
	defer rtCheck.Close()

	kpB, err := swiftkeypath.New(rt1)
	if err != nil {
		rt1.Close()
		t.Fatal(err)
	}
	intT, err := rt1.TypeByMangledName("Si")
	if err != nil {
		rt1.Close()
		t.Fatal(err)
	}
	p, err := kpB.Identity(intT)
	if err != nil {
		rt1.Close()
		t.Fatal(err)
	}
	obj := p.Object()
	rcBefore, err := rtCheck.RetainCount(obj)
	if err != nil {
		_ = p.Close()
		rt1.Close()
		t.Fatal(err)
	}

	// Closing rt1 before p.Close must still release p's +1 KeyPath reference.
	rt1.Close()
	if err := p.Close(); err != nil {
		t.Fatalf("Path.Close after Runtime.Close: %v", err)
	}
	rcAfter, err := rtCheck.RetainCount(obj)
	if err != nil {
		t.Fatal(err)
	}
	if rcAfter != rcBefore-1 {
		t.Fatalf("KeyPath retain count after Close = %d, want %d (before=%d)", rcAfter, rcBefore-1, rcBefore)
	}
	// Second Close must be a no-op and not over-release.
	if err := p.Close(); err != nil {
		t.Fatalf("second Path.Close: %v", err)
	}
	rcAfter2, err := rtCheck.RetainCount(obj)
	if err != nil {
		t.Fatal(err)
	}
	if rcAfter2 != rcAfter {
		t.Fatalf("KeyPath retain count after second Close = %d, want %d", rcAfter2, rcAfter)
	}
}
