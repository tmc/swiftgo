package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// The F0 admission tests over the generator, as opposed to over the classifier.
// swiftinterface decides which declarations are the measured shape; this file
// decides what the generator does with one, and what it does with a shape whose
// symbol it can name and whose call it cannot make.

// mfStatic is a module whose one type carries the F0 shape and the two things
// most easily confused with it.
const mfStatic = `public struct Host {
  public static var tag: Swift.Int {
    get
  }
  public static var text: Swift.String {
    get
  }
}
`

// generateStatic parses and generates src as module and returns the binding for
// name, or the reason it was refused.
func generateStatic(t *testing.T, module, src, name string, imported map[string]swiftinterface.ImportedNominal) (*Binding, string) {
	t.Helper()
	parsed, err := swiftinterface.Parse(strings.NewReader(src), module)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	if imported != nil {
		swiftinterface.ResolveImportedExtensions(decls, module, imported)
	}
	for i := range decls {
		decls[i].Module = module
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{Module: module, Header: testHeader(module), MinimumMacOS: "26.0",
		Library: "lib" + module + ".dylib", Decls: decls, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for i := range res.Bound {
		if res.Bound[i].SwiftName == name {
			return &res.Bound[i], ""
		}
	}
	for _, r := range res.Refused {
		if r.Name == name {
			return nil, r.Reason
		}
	}
	t.Fatalf("%s is neither bound nor refused", name)
	return nil, ""
}

// TestF0BindsTheStaticGetterInTheTypesOwnBody is the positive control, and it
// pins the three facts the call rests on: the Z-suffixed symbol, the metadata
// acquisition, and that the metadata is what goes in the self register.
func TestF0BindsTheStaticGetterInTheTypesOwnBody(t *testing.T) {
	b, why := generateStatic(t, "mf", mfStatic, "tag", nil)
	if why != "" {
		t.Fatalf("Host.tag is refused %q", why)
	}
	if got, want := b.Symbol, "$s2mf4HostV3tagSivgZ"; got != want {
		t.Errorf("symbol = %q, want %q", got, want)
	}
	if got, want := b.GoName, "HostTag"; got != want {
		t.Errorf("Go name = %q, want %q", got, want)
	}
	if got, want := b.SwiftReceiver, "mf.Host"; got != want {
		t.Errorf("Swift receiver = %q, want %q", got, want)
	}
	if !b.SelfMetatype {
		t.Error("the binding does not place a metatype in the self register")
	}
	if got := b.Plan.Self; got != swiftcall.SelfMetatype {
		t.Errorf("plan self kind = %v, want SelfMetatype", got)
	}
	if len(b.Plan.Args) != 0 {
		t.Errorf("the plan takes %d arguments; a property getter takes none", len(b.Plan.Args))
	}
	if len(b.Metadata) != 1 {
		t.Fatalf("the binding has %d metadata acquisitions, want 1", len(b.Metadata))
	}
	if got, want := b.Metadata[0].Symbol, "$s2mf4HostVMa"; got != want {
		t.Errorf("metadata accessor = %q, want %q", got, want)
	}
	if got, want := b.Result, "int"; got != want {
		t.Errorf("Go result = %q, want %q", got, want)
	}
}

// TestF0StaticGetterAcrossAModuleBoundary is the CoreAI shape: the type belongs
// to one module and the extension declaring the member to another, so the
// symbol carries the extension-context component after the type.
func TestF0StaticGetterAcrossAModuleBoundary(t *testing.T) {
	const src = `extension Other::Model {
  public static var text: Swift.String {
    get
  }
}
`
	imported := map[string]swiftinterface.ImportedNominal{
		"Other.Model": {Kind: swiftinterface.KindStruct, Public: true},
	}
	b, why := generateStatic(t, "Ext", src, "text", imported)
	if why != "" {
		t.Fatalf("Other.Model.text is refused %q", why)
	}
	if got, want := b.Symbol, "$s5Other5ModelV3ExtE4textSSvgZ"; got != want {
		t.Errorf("symbol = %q, want %q", got, want)
	}
	if got, want := b.Metadata[0].Symbol, "$s5Other5ModelVMa"; got != want {
		t.Errorf("metadata accessor = %q, want %q: it must name the type's own module, not the extension's", got, want)
	}
	if got, want := b.SwiftReceiver, "Other.Model"; got != want {
		t.Errorf("Swift receiver = %q, want %q", got, want)
	}

	// Without the imported facts the same source is refused, and the reason
	// says the type's own module was not read rather than that the shape is
	// unsupported.
	_, why = generateStatic(t, "Ext", src, "text", nil)
	if !strings.Contains(why, "extension target is foreign module") {
		t.Errorf("with no imported nominals the refusal is %q, want the foreign-module reason", why)
	}
}

// TestF0StaticGetterResultTypesAreTheOrdinaryOnes checks that the static path
// did not acquire a type lowering of its own. A String comes back in the result
// registers with the ordinary +1 contract; a hashed collection is refused with
// the same words the top-level path refuses it with.
func TestF0StaticGetterResultTypesAreTheOrdinaryOnes(t *testing.T) {
	b, why := generateStatic(t, "mf", mfStatic, "text", nil)
	if why != "" {
		t.Fatalf("Host.text is refused %q", why)
	}
	if got, want := b.Symbol, "$s2mf4HostV4textSSvgZ"; got != want {
		t.Errorf("symbol = %q, want %q", got, want)
	}
	if got, want := b.Result, "string"; got != want {
		t.Errorf("Go result = %q, want %q", got, want)
	}
	if got := b.Plan.Result.Count; got != 2 {
		t.Errorf("the plan reads %d result registers; a String is two", got)
	}

	// A result whose Go lowering is not measured is refused, and refused
	// here rather than by the classifier: the declaration's shape is direct
	// and it is the type that stops it. It is the control that says the
	// static path did not acquire a result convention of its own.
	const resilient = `public struct Host {
  public static var big: mf.Host {
    get
  }
}
`
	_, why = generateStatic(t, "mf", resilient, "big", nil)
	if !strings.Contains(why, `result type "mf.Host"`) {
		t.Errorf("a static getter returning an unlowered struct is refused %q, want a reason naming the result type", why)
	}
}
