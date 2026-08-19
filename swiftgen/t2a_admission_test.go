package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// mpExistential declares the smallest module that has an existential worth
// lowering: one unconstrained single-requirement protocol, a factory that
// returns a value of it, and a function that takes one.
//
// The factory is not decoration. A container carries the payload's metadata and
// its witness table, and nothing on the Go side has a payload to put in one, so
// a parameter of protocol type is admitted only when the module also declares
// something that returns one.
const mpExistential = `public protocol P {
  func code() -> Swift.Int
}
public func mk(_ n: Swift.Int) -> any mp.P
`

// generateT2a parses one module's declarations, hands the generator both the
// declarations and the protocol headers, and returns the reason the named
// declaration was refused, or the empty string when it was bound.
//
// Protocols travel beside Decls because a protocol declares no entry point.
// Whether one is class-constrained, refines another or has an associated type
// is printed on its own header line and nowhere else, and each of those is a
// different container.
func generateT2a(t *testing.T, module, src, name string, withProtocols bool) (*Result, string) {
	t.Helper()
	parsed, err := swiftinterface.Parse(strings.NewReader(src), module)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = module
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{Module: module, Header: testHeader(module), MinimumMacOS: "26.0",
		Library: "lib" + module + ".dylib", Decls: decls, Probe: resolveAll}
	if withProtocols {
		g.Protocols = parsed.Protocols
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, r := range res.Refused {
		if r.Name == name {
			return res, r.Reason
		}
	}
	return res, ""
}

// TestT2aAdmitsTheOpaqueContainer is the positive control the refusal table
// needs: the one existential shape this slice measured is bound, so a row below
// that is refused is refused for its own reason and not because the generator
// declines every value of protocol type.
func TestT2aAdmitsTheOpaqueContainer(t *testing.T) {
	src := mpExistential + "public func call(_ v: any mp.P) -> Swift.Int\n"
	res, why := generateT2a(t, "mp", src, "call", true)
	if why != "" {
		t.Fatalf("call is refused %q", why)
	}
	var bound *Binding
	for i := range res.Bound {
		if res.Bound[i].SwiftName == "call" {
			bound = &res.Bound[i]
		}
	}
	if bound == nil {
		t.Fatal("call is neither bound nor refused")
	}
	s := bound.ParamShapes[0]
	if s.kind != shapeExistential {
		t.Fatalf("parameter 0 has shape kind %v, want shapeExistential", s.kind)
	}
	// The runtime mangled name is what resolves the container's own metadata,
	// whose value witnesses are the ownership. A wrong name here is an Open
	// that fails rather than a wrong forty bytes written at call time.
	if got, want := s.existMangled, "2mp1P_p"; got != want {
		t.Errorf("existential mangled name = %q, want %q", got, want)
	}
	if got, want := s.protoName, "mp.P"; got != want {
		t.Errorf("protocol = %q, want %q", got, want)
	}
	// One integer word: the parameter travels as the address of the
	// container, not as the container's words spread across registers.
	if s.words != 1 || s.width != 8 {
		t.Errorf("the parameter is %d words of %d bytes, want 1 of 8", s.words, s.width)
	}
	// The producer is what makes the argument obtainable at all.
	if len(bound.Producers) != 1 || len(bound.Producers[0]) != 1 {
		t.Fatalf("producers = %v, want one for parameter 0", bound.Producers)
	}
	if got, want := bound.Producers[0][0].SwiftName, "mk"; got != want {
		t.Errorf("producer = %q, want %q", got, want)
	}
}

// TestT2aRefusals is T2a's disclosed-limits table: every existential shape the
// slice does not measure, refused by its own name, with each row produced by
// the machinery that produces it rather than written for a case nothing
// reaches.
//
// The fixture reaches seven of these through real declarations, and the ledger
// carries those seven verbatim. They are repeated here because the table also
// carries the rows no fixture declaration can reach — an unqualified spelling
// and a protocol whose headers were never read — and a table that held only the
// unreachable ones would not show that the reachable ones agree with it.
func TestT2aRefusals(t *testing.T) {
	tests := []struct {
		name string
		// src is appended to mpExistential, which supplies the admitted
		// protocol and its factory.
		src  string
		decl string
		want string
	}{
		{
			name: "a class-constrained protocol",
			src: `public protocol C : AnyObject {
  func code() -> Swift.Int
}
public func call(_ v: any mp.C) -> Swift.Int`,
			decl: "call",
			want: "protocol mp.C is class-constrained; its existential is a sixteen-byte class container rather than the forty-byte opaque one",
		},
		{
			name: "a composition of two protocols",
			src: `public protocol Q {
  func other() -> Swift.Int
}
public func call(_ v: any mp.P & mp.Q) -> Swift.Int`,
			decl: "call",
			want: "is a composition; it carries one witness table per protocol and the order they take in the container is unmeasured",
		},
		{
			name: "a protocol with an associated type",
			src: `public protocol A {
  associatedtype Element
  func code() -> Swift.Int
}
public func call(_ v: any mp.A) -> Swift.Int`,
			decl: "call",
			want: "protocol mp.A has associated type Element; the container is the same size and nothing here derives the associated type, which needs the associated-type walk",
		},
		{
			name: "a protocol that refines another",
			src: `public protocol R : mp.P {
  func refined() -> Swift.Int
}
public func call(_ v: any mp.R) -> Swift.Int`,
			decl: "call",
			want: "protocol mp.R refines mp.P; a refined protocol's own constraints are not read here",
		},
		// "an @objc protocol" stood here as a flat refusal until D2b-3
		// realized an Objective-C class from Go and measured that Swift
		// accepts one as `any P`. It is bound now, so that refusal is
		// satisfied rather than dropped; the admission is asserted in
		// TestD2b3ObjCProtocolIsADelegate below, and the @objc shapes
		// the delegate route still declines are the two cases here,
		// which replace it one for one rather than removing a case.
		{
			name: "an @objc requirement that takes arguments",
			src: `@objc public protocol O {
  func code(with x: Swift.Int) -> Swift.Int
}
public func call(_ v: any mp.O) -> Swift.Int`,
			decl: "call",
			want: "protocol mp.O is @objc and its requirement code takes arguments; only a nullary requirement's constructor is generated here",
		},
		{
			name: "an @objc requirement that is not a method",
			src: `@objc public protocol O {
  var code: Swift.Int { get }
}
public func call(_ v: any mp.O) -> Swift.Int`,
			decl: "call",
			want: "protocol mp.O is @objc and its requirement code is not a method",
		},
		{
			name: "a protocol of another module",
			src:  "public func call(_ v: any Swift.Error) -> Swift.Int",
			decl: "call",
			want: "protocol Swift.Error is declared in module Swift, whose protocol declarations this interface does not print",
		},
		{
			// Not reachable from the fixture, whose interface qualifies
			// every type. It is reachable from any interface that does
			// not, and the alternative to refusing it is treating the
			// protocol's own name as a module name.
			name: "a spelling that names no module",
			src:  "public func call(_ v: any P) -> Swift.Int",
			decl: "call",
			want: "existential any P does not name a module-qualified protocol",
		},
		{
			// A parameter of protocol type with no way to obtain one.
			// The container is a value only Swift can build.
			name: "a protocol this module declares nothing returning",
			src: `public protocol N {
  func code() -> Swift.Int
}
public func call(_ v: any mp.N) -> Swift.Int`,
			decl: "call",
			want: `parameter 0 has type "any mp.N" and this module declares nothing that returns one; a container is a value only Swift can build`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, why := generateT2a(t, "mp", mpExistential+tt.src+"\n", tt.decl, true)
			if why == "" {
				t.Fatalf("%s was bound; T2a must admit only the container it measured", tt.decl)
			}
			if !strings.Contains(why, tt.want) {
				t.Errorf("refusal %q does not contain %q", why, tt.want)
			}
			for _, b := range res.Bound {
				if b.SwiftName == tt.decl {
					t.Errorf("%s is refused and also bound as %s", tt.decl, b.GoName)
				}
			}
		})
	}
}

// TestT2aWithoutProtocolHeadersNothingIsAdmitted is the safe reading of "the
// protocols were not read".
//
// A caller that hands the generator declarations and no protocol headers has
// said nothing about whether a protocol is class-constrained or has an
// associated type, and each of those is a different container. Admitting the
// opaque one on the strength of the spelling alone would write forty bytes into
// a sixteen-byte container. The control is the same source with the headers
// supplied, which binds.
func TestT2aWithoutProtocolHeadersNothingIsAdmitted(t *testing.T) {
	src := mpExistential + "public func call(_ v: any mp.P) -> Swift.Int\n"
	_, why := generateT2a(t, "mp", src, "call", false)
	const want = "no protocol declaration of this module names mp.P"
	if !strings.Contains(why, want) {
		t.Errorf("refusal %q does not contain %q", why, want)
	}
	if _, why := generateT2a(t, "mp", src, "call", true); why != "" {
		t.Errorf("with the headers supplied, call is refused %q; the refusal above must be about the headers and nothing else", why)
	}
}

// TestT2aAProtocolOfTheStandardLibraryHasNoMeasuredExistential covers the one
// mangling refusal, which is reachable only when the module being generated is
// the standard library itself: a protocol of another module is turned away
// earlier, by name, so this branch is what remains.
//
// The standard library's protocols are written with abbreviations, and nothing
// here has measured the existential form of one against the compiler.
func TestT2aAProtocolOfTheStandardLibraryHasNoMeasuredExistential(t *testing.T) {
	src := `public protocol P {
  func code() -> Swift.Int
}
public func mk(_ n: Swift.Int) -> any Swift.P
public func call(_ v: any Swift.P) -> Swift.Int
`
	_, why := generateT2a(t, "Swift", src, "call", true)
	const want = "only a protocol of a named module is encodable"
	if !strings.Contains(why, want) {
		t.Errorf("refusal %q does not contain %q", why, want)
	}
}

// TestD2b3ObjCProtocolIsADelegate is the admission D2b-3 adds, and the
// positive control the two @objc refusals above need: an @objc protocol whose
// requirements the delegate route measured is bound, so a row refused beside it
// is refused for its own reason rather than because the route declines every
// @objc protocol.
//
// What it pins is the LOWERING, not the fact of admission. An @objc protocol
// emits no descriptor and its existential carries no witness table, so the
// value is one word holding an object reference -- not the forty-byte container
// every other existential travels as the address of. Binding it through the
// container path would resolve metadata that does not exist.
func TestD2b3ObjCProtocolIsADelegate(t *testing.T) {
	src := mpExistential + `@objc public protocol O {
  func code() -> Swift.Int
}
public func call(_ v: any mp.O) -> Swift.Int
`
	res, why := generateT2a(t, "mp", src, "call", true)
	if why != "" {
		t.Fatalf("call is refused %q", why)
	}
	var bound *Binding
	for i := range res.Bound {
		if res.Bound[i].SwiftName == "call" {
			bound = &res.Bound[i]
		}
	}
	if bound == nil {
		t.Fatal("call is neither bound nor refused")
	}
	s := bound.ParamShapes[0]
	if s.kind != shapeObjCDelegate {
		t.Fatalf("parameter 0 has shape kind %v, want shapeObjCDelegate", s.kind)
	}
	// One word, the object. Two would displace the next argument, and the
	// address of a container would be an address of nothing.
	if s.words != 1 || s.width != 8 {
		t.Errorf("the parameter is %d words of %d bytes, want 1 of 8", s.words, s.width)
	}
	// The Objective-C protocol name is what objc_getProtocol answers to. A
	// protocol's name carries a trailing underscore a class's does not, so
	// the class spelling is one character away and resolves to nothing.
	if got, want := s.existMangled, "_TtP2mp1O_"; got != want {
		t.Errorf("objc protocol name = %q, want %q", got, want)
	}
	if len(s.delegate) != 1 {
		t.Fatalf("delegate requirements = %v, want one", s.delegate)
	}
	if got, want := s.delegate[0].selector, "code"; got != want {
		t.Errorf("selector = %q, want %q", got, want)
	}
	// A delegate is realized by Go, so unlike a container it needs no
	// producer in the module. That is the whole difference the route makes:
	// "any P" was refused for having nowhere to come from, and now it has
	// somewhere.
	if bound.Producers != nil {
		t.Errorf("producers = %v, want none; a delegate is built by Go", bound.Producers)
	}
}
