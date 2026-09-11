//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// TestV1OwnershipMarkerAgainstTheCompiler gates the two ownership markers
// against swiftc rather than against a table written here.
//
// Before V1 this package rejected every ownership spelling outright — parseType
// returns "unsupported type" for one — and swiftgen trimmed the modifier away
// before the spelling ever arrived, so a __shared parameter mangled to the
// PLAIN spelling: well formed, no error, and nothing in the image to resolve.
// The negative half below is what says so.
//
// The four spellings do not group the way the calling convention does. borrowing
// is @in_guaranteed and carries NO marker, exactly as a plain parameter does;
// __shared is @in_guaranteed too and carries h. So a reader who grouped by
// convention would emit h for borrowing and name nothing. This test measures
// each spelling separately for that reason.
func TestV1OwnershipMarkerAgainstTheCompiler(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "v1own.swift")
	if err := os.WriteFile(src, []byte(`
public struct OwnRes {
    public var a: Swift.Int
    public var b: Swift.Int
    public init(a: Swift.Int, b: Swift.Int) { self.a = a; self.b = b }
}

public func ownPlain(_ v: OwnRes) -> Swift.Int { return v.a }
public func ownShared(_ v: __shared OwnRes) -> Swift.Int { return v.a }
public func ownOwned(_ v: __owned OwnRes) -> Swift.Int { return v.a }
public func ownBorrowing(_ v: borrowing OwnRes) -> Swift.Int { return v.a }
public func ownConsuming(_ v: consuming OwnRes) -> Swift.Int { return v.a }

public func ownSharedStr(_ v: __shared Swift.String) -> Swift.Int { return v.count }
public func ownOwnedStr(_ v: __owned Swift.String) -> Swift.Int { return v.count }

public func ownTwo(_ a: __shared OwnRes, _ b: __owned OwnRes) -> Swift.Int { return a.a &+ b.b }
public func ownLabelled(first a: __shared Swift.String, second b: Swift.Int) -> Swift.Int { return a.count &+ b }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libv1own.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "v1own", "-swift-version", "5", "-O",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "v1own.swiftmodule"),
		"-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc v1own: %v\n%s", err, out)
	}
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	exported := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 {
			exported[strings.TrimPrefix(f[2], "_")] = true
		}
	}
	kinds := map[string]Nominal{"v1own.OwnRes": Struct}

	// The marker each spelling carries, measured. A row whose marker is ""
	// mangles identically to the plain declaration, which is a fact about
	// the mangling and not an omission here: the "same" column says which
	// rows are expected to collide.
	for _, tc := range []struct {
		name   string
		params []string
		labels []string
		want   string
		marker string
	}{
		{"plain", []string{"v1own.OwnRes"}, []string{""},
			"$s5v1own8ownPlainySiAA6OwnResVF", ""},
		{"borrowing", []string{"borrowing v1own.OwnRes"}, []string{""},
			"$s5v1own12ownBorrowingySiAA6OwnResVF", ""},
		{"__shared", []string{"__shared v1own.OwnRes"}, []string{""},
			"$s5v1own9ownSharedySiAA6OwnResVhF", "h"},
		{"__owned", []string{"__owned v1own.OwnRes"}, []string{""},
			"$s5v1own8ownOwnedySiAA6OwnResVnF", "n"},
		{"consuming", []string{"consuming v1own.OwnRes"}, []string{""},
			"$s5v1own12ownConsumingySiAA6OwnResVnF", "n"},
		{"__shared String", []string{"__shared Swift.String"}, []string{""},
			"$s5v1own12ownSharedStrySiSShF", "h"},
		{"__owned String", []string{"__owned Swift.String"}, []string{""},
			"$s5v1own11ownOwnedStrySiSSnF", "n"},
		// Two markers in one list, which is where the placement is
		// observable: h and n each follow their own parameter's type and
		// precede the separator, the way inout's z does.
		{"two", []string{"__shared v1own.OwnRes", "__owned v1own.OwnRes"}, []string{"", ""},
			"$s5v1own6ownTwoySiAA6OwnResVh_ADntF", "h"},
		{"labelled", []string{"__shared Swift.String", "Swift.Int"}, []string{"first", "second"},
			"$s5v1own11ownLabelled5first6secondSiSSh_SitF", "h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := map[string]string{
				"plain": "ownPlain", "borrowing": "ownBorrowing", "__shared": "ownShared",
				"__owned": "ownOwned", "consuming": "ownConsuming",
				"__shared String": "ownSharedStr", "__owned String": "ownOwnedStr",
				"two": "ownTwo", "labelled": "ownLabelled",
			}[tc.name]
			got, err := MangleFunc(Func{
				Module: "v1own", Name: name,
				Params: tc.params, Labels: tc.labels, Result: "Swift.Int",
				TypeKinds: kinds,
			})
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != tc.want {
				t.Fatalf("MangleFunc =\n %s\nwant\n %s", got, tc.want)
			}
			if !exported[got] {
				t.Fatalf("%s is not exported by the compiler; the want above is a table this test wrote rather than a symbol swiftc emitted", got)
			}

			// The negative half. The same declaration with the
			// modifier trimmed off — which is exactly what the
			// parser did before V1 — is a symbol the compiler did
			// not emit, unless the marker is empty.
			var bare []string
			for _, p := range tc.params {
				_, rest := ownershipMarker(p)
				bare = append(bare, rest)
			}
			plain, err := MangleFunc(Func{
				Module: "v1own", Name: name,
				Params: bare, Labels: tc.labels, Result: "Swift.Int",
				TypeKinds: kinds,
			})
			if err != nil {
				t.Fatalf("MangleFunc without the modifier: %v", err)
			}
			if tc.marker == "" {
				if plain != got {
					t.Fatalf("this spelling carries no marker, so trimming it must change nothing; got %s and %s", plain, got)
				}
				return
			}
			if plain == got {
				t.Fatalf("trimming %q changed nothing; the marker is not observable", tc.name)
			}
			if exported[plain] {
				t.Fatalf("the modifier-less spelling %s is exported too, so this case cannot show the mistake", plain)
			}
		})
	}

	// borrowing and plain mangle to the SAME symbol, and swift-demangle
	// prints them identically, so nothing downstream of the demangler can
	// tell the two apart. Recorded as a fact rather than left implicit:
	// a later reader who "fixes" borrowing to carry h would name nothing.
	b, err := MangleFunc(Func{Module: "v1own", Name: "ownPlain",
		Params: []string{"borrowing v1own.OwnRes"}, Labels: []string{""},
		Result: "Swift.Int", TypeKinds: kinds})
	if err != nil {
		t.Fatal(err)
	}
	if b != "$s5v1own8ownPlainySiAA6OwnResVF" {
		t.Fatalf("borrowing ownPlain = %s; borrowing is measured to mangle exactly as a plain parameter does", b)
	}

	// inout already carries a convention of its own. Two conventions on one
	// parameter is refused rather than mangled into a symbol whose meaning
	// was never measured.
	if sym, err := MangleFunc(Func{Module: "v1own", Name: "bad",
		Params: []string{"inout __shared Swift.Int"}, Labels: []string{""}}); err == nil {
		t.Errorf("inout __shared mangled to %s; that combination was never measured", sym)
	}
}

// TestV1FoundationURLInitializerSymbol is the reason the marker matters outside
// a fixture: the first argument of both CoreAI model-construction routes is a
// Foundation.URL, and the only initializer that builds one from a path takes
// its String __shared.
//
// This resolves against the Foundation on this host. It is not a claim about
// CoreAI and needs no CoreAI: URL is a Foundation type and Foundation is
// present on DEV.
func TestV1FoundationURLInitializerSymbol(t *testing.T) {
	// Not gated on os.Stat. On macOS 26 the path is a symlink into
	// Versions/Current, whose target does not exist on disk at all: the
	// binary lives only in the dyld shared cache, and dlopen resolves it
	// from there. A Stat gate here skipped, and a skip is not a pass.
	const image = "/System/Library/Frameworks/Foundation.framework/Foundation"
	h, err := dl.Dlopen(image, dl.RTLD_LAZY)
	if err != nil {
		t.Skipf("dlopen Foundation: %v", err)
	}
	defer dl.Dlclose(h)

	sym, err := MangleInitializer(Init{
		Module: "Foundation", Nominal: "URL", NominalKind: Struct,
		Params: []string{"__shared Swift.String"}, Labels: []string{"fileURLWithPath"},
		TypeKinds: map[string]Nominal{"Foundation.URL": Struct},
	})
	if err != nil {
		t.Fatalf("MangleInitializer: %v", err)
	}
	const want = "$s10Foundation3URLV15fileURLWithPathACSSh_tcfC"
	if sym != want {
		t.Fatalf("MangleInitializer = %s, want %s", sym, want)
	}
	if _, err := dl.Dlsym(h, sym); err != nil {
		t.Fatalf("%s does not resolve in Foundation: %v", sym, err)
	}

	// The negative half, and the whole reason this is a defect fix: the
	// same declaration with the modifier trimmed — what swiftgo's parser
	// produced before V1 — is a well-formed symbol that demangles to a
	// plausible declaration and resolves to nothing.
	bad, err := MangleInitializer(Init{
		Module: "Foundation", Nominal: "URL", NominalKind: Struct,
		Params: []string{"Swift.String"}, Labels: []string{"fileURLWithPath"},
		TypeKinds: map[string]Nominal{"Foundation.URL": Struct},
	})
	if err != nil {
		t.Fatalf("MangleInitializer without the modifier: %v", err)
	}
	if bad == sym {
		t.Fatal("the modifier changed nothing on URL's initializer")
	}
	if _, err := dl.Dlsym(h, bad); err == nil {
		t.Fatalf("%s resolves too, so this case cannot show the mistake", bad)
	}
}
