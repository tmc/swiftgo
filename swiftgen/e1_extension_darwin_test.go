//go:build darwin

package swiftgen

import (
	"strings"
	"testing"
)

// e1Symbols indexes one generation's emitted symbols by what emitted them.
type e1Symbols struct {
	receivers map[string]ReceiverBinding
	methods   map[string]MethodBinding // keyed "Type.name(selector)"
	bound     map[string]string        // Swift base name -> symbol
}

func e1Generate(t *testing.T) e1Symbols {
	t.Helper()
	res, _ := generate(t)
	out := e1Symbols{
		receivers: map[string]ReceiverBinding{},
		methods:   map[string]MethodBinding{},
		bound:     map[string]string{},
	}
	for _, r := range res.Receivers {
		out.receivers[r.TypeName] = r
		for _, m := range r.Methods {
			out.methods[r.TypeName+"."+m.SwiftName+"("+swiftSelector(m.Labels)+")"] = m
		}
	}
	for _, b := range res.Bound {
		out.bound[b.SwiftName] = b.Symbol
	}
	return out
}

// TestE1ExtensionMembersBindByteForByte is the gate of record for this slice.
//
// Every string below is what "nm -gU" prints for the compiled fixture, and the
// generator resolved each against the image before emitting it, so the test is
// not the only thing holding them. What the test adds is the *shape* argument
// the census asks for: the strings are asserted together, and they disagree
// with each other in exactly the ways a single wrong rule would flatten.
//
//   - e1xSameModule and e1xMovedMember are two declarations on the same
//     extended type in the same file, and they emit different shapes: one has
//     no extension-context component and the other has one holding E1xMoved.
//     An implementation that always emits the component, one that never emits
//     it, and one that resolves the override by extended type or by file each
//     get one of these two wrong. "The mangling module is not the parsed
//     file's" would pass on both, which is why that is not the assertion.
//
//   - e1xMovedFree and E1xMovedStruct are *not* extensions. They are the
//     ~944-of-2160 share the SDK census measured, and they are here so that an
//     override honored only inside the extension path stays red.
func TestE1ExtensionMembersBindByteForByte(t *testing.T) {
	sym := e1Generate(t)

	// The extension members of E1xHost. The type stays in swiftfixture in
	// every row; only the extension block's own module moves.
	for _, tt := range []struct{ key, want, why string }{
		{"E1xHost.e1xSameModule()", "$s12swiftfixture7E1xHostV13e1xSameModuleSiyF",
			"a same-module extension member carries no extension-context component at all"},
		{"E1xHost.e1xQualifiedSubject()", "$s12swiftfixture7E1xHostV19e1xQualifiedSubjectSiyF",
			"the subject written module-qualified is the same declaration as one written bare"},
		{"E1xHost.e1xMovedMember()", "$s12swiftfixture7E1xHostV0B5MovedE03e1xD6MemberSiyF",
			"the extension moved to E1xMoved while the type stayed, so the component is present and holds E1xMoved"},
		{"E1xHost.e1xOverloaded(a:)", "$s12swiftfixture7E1xHostV13e1xOverloaded1aS2i_tF",
			"the one-argument overload"},
		{"E1xHost.e1xOverloaded(a:b:)", "$s12swiftfixture7E1xHostV13e1xOverloaded1a1bS2i_SitF",
			"the two-argument overload, which differs only in a later parameter"},
		// The non-extension override subjects.
		{"E1xMovedStruct.e1xMovedTwice()", "$s8E1xMoved0aB6StructV03e1xB5TwiceSiyF",
			"the whole struct moved, so its member mangles in E1xMoved with no extension involved"},
	} {
		m, ok := sym.methods[tt.key]
		if !ok {
			t.Errorf("%s is not bound; %s", tt.key, tt.why)
			continue
		}
		if m.Symbol != tt.want {
			t.Errorf("%s symbol = %q, want %q (%s)", tt.key, m.Symbol, tt.want, tt.why)
		}
	}

	// The two shapes on one extended type, asserted against each other
	// rather than only against their own constants. This is the falsifiable
	// form: a rule that decided the component from the file, or from the
	// extended type, would make these two agree.
	same, okSame := sym.methods["E1xHost.e1xSameModule()"]
	moved, okMoved := sym.methods["E1xHost.e1xMovedMember()"]
	if okSame && okMoved {
		if !strings.HasPrefix(same.Symbol, "$s12swiftfixture7E1xHostV") ||
			!strings.HasPrefix(moved.Symbol, "$s12swiftfixture7E1xHostV") {
			t.Error("the two members do not open with the same extended type; the comparison below is then not about the component")
		}
		sameRest := strings.TrimPrefix(same.Symbol, "$s12swiftfixture7E1xHostV")
		movedRest := strings.TrimPrefix(moved.Symbol, "$s12swiftfixture7E1xHostV")
		if strings.HasPrefix(sameRest, "0B5MovedE") {
			t.Error("the same-module member carries an extension-context component; the rule is emitting one unconditionally")
		}
		if !strings.HasPrefix(movedRest, "0B5MovedE") {
			t.Errorf("the moved member does not carry a component holding E1xMoved: %q; the rule is removing it unconditionally", moved.Symbol)
		}
		if same.ManglingModule != "swiftfixture" || moved.ManglingModule != "E1xMoved" {
			t.Errorf("mangling modules = %q and %q, want swiftfixture and E1xMoved; the override is being resolved by file or by extended type",
				same.ManglingModule, moved.ManglingModule)
		}
	}

	// The non-extension share. Neither of these is an extension member, and
	// both go red if the override is honored only inside the extension path.
	if got := sym.bound["e1xMovedFree"]; got != "$s8E1xMoved03e1xB4FreeyS2iF" {
		t.Errorf("e1xMovedFree symbol = %q, want $s8E1xMoved03e1xB4FreeyS2iF; a top-level function carries the attribute as readily as an extension block does", got)
	}
	r, ok := sym.receivers["E1xMovedStruct"]
	if !ok {
		t.Fatal("E1xMovedStruct has no receiver wrapper")
	}
	if r.Metadata != "$s8E1xMoved0aB6StructVMa" {
		t.Errorf("E1xMovedStruct metadata = %q, want $s8E1xMoved0aB6StructVMa", r.Metadata)
	}
	if r.Initializer != "$s8E1xMoved0aB6StructV1vACSi_tcfC" {
		t.Errorf("E1xMovedStruct initializer = %q, want $s8E1xMoved0aB6StructV1vACSi_tcfC", r.Initializer)
	}
	if len(r.Properties) != 1 || r.Properties[0].Getter != "$s8E1xMoved0aB6StructV1vSivg" {
		t.Errorf("E1xMovedStruct property getter = %+v, want $s8E1xMoved0aB6StructV1vSivg", r.Properties)
	}
}

// TestE1OverloadSetBindsBothSignatures requires the two overloads to reach the
// generated package as two methods with two Go names and two symbols.
//
// One of them missing is the failure mode the census calls out: five exported
// symbols named loadFunction, and a binder that resolves by base name picks
// one arbitrarily and is silent about the rest.
func TestE1OverloadSetBindsBothSignatures(t *testing.T) {
	sym := e1Generate(t)
	one, okOne := sym.methods["E1xHost.e1xOverloaded(a:)"]
	two, okTwo := sym.methods["E1xHost.e1xOverloaded(a:b:)"]
	if !okOne || !okTwo {
		t.Fatalf("bound %v of the two e1xOverloaded signatures", okOne != okTwo)
	}
	if one.GoName == two.GoName {
		t.Fatalf("both overloads are named %s", one.GoName)
	}
	if one.Symbol == two.Symbol {
		t.Fatalf("both overloads resolve to %s", one.Symbol)
	}
	if one.GoName != "E1xOverloadedA" || two.GoName != "E1xOverloadedAB" {
		t.Errorf("Go names = %q and %q, want E1xOverloadedA and E1xOverloadedAB", one.GoName, two.GoName)
	}
	// CHANGED IN V1, and disclosed rather than deleted. This assertion used
	// to require the THIRD overload — the one whose second argument is a
	// Swift.String — to be absent, because no Go lowering for a String in
	// receiver-argument position was measured. V1 measures it: a String
	// parameter is two consecutive integer words at +0 guaranteed, and the
	// generated package's own differential compares this very declaration
	// against Swift on six rows. So the value flips from "must be absent"
	// to "must be present, with its own name and its own symbol", and the
	// property the test is about — an overload set reaches the package as
	// several methods rather than one arbitrary winner — is unchanged and
	// now covers all three.
	three, okThree := sym.methods["E1xHost.e1xOverloaded(a:s:)"]
	if !okThree {
		t.Fatal("the String overload is not bound; V1 measured a Swift.String receiver argument and the differential compares this declaration against Swift")
	}
	if three.GoName == one.GoName || three.GoName == two.GoName {
		t.Fatalf("the String overload is named %s, which another overload already holds", three.GoName)
	}
	if three.Symbol == one.Symbol || three.Symbol == two.Symbol {
		t.Fatalf("the String overload resolves to %s, which another overload already holds", three.Symbol)
	}
	if three.GoName != "E1xOverloadedAS" {
		t.Errorf("the String overload is named %q, want E1xOverloadedAS", three.GoName)
	}
}

// TestE1RefusedOverloadIsNotCreditedToItsSiblings is the accounting half of
// the overload question, and the only one a bound-symbol assertion cannot
// reach.
//
// e1xOverloaded has three signatures on E1xHost. Two bind; the third takes a
// Swift.String, which has no measured lowering in receiver-argument position,
// so it is refused. A generator that credits a receiver member to a wrapper by
// base name rather than by signature reports the third accepted and emits
// nothing for it — a declaration the ledger says was bound and the package
// does not contain. Nothing in the emitted symbols shows that; only the
// accounting does.
func TestE1RefusedOverloadIsNotCreditedToItsSiblings(t *testing.T) {
	res, _ := generate(t)
	// CHANGED IN V1, and disclosed rather than deleted. This identity used
	// to be the REFUSED member of the set, and the test required that it be
	// refused and that its siblings survive the refusal. V1 measured a
	// Swift.String in receiver-argument position, so it is now bound — and
	// the property the test exists for is the same one either way: a
	// signature is credited as accepted if and only if the package contains
	// something for it. The direction flips, the invariant does not, and
	// the count below moves from 2 to 3.
	const stringIdentity = "swiftfixture.ext:E1xHost.e1xOverloaded:a=Swift.Int#false:s=Swift.String#false->Swift.Int"
	for _, r := range res.Refused {
		if r.Identity == stringIdentity {
			t.Fatalf("%s is refused (%s); V1 binds a Swift.String receiver argument and the differential compares it against Swift", stringIdentity, r.Reason)
		}
	}
	found := false
	for _, a := range res.Accepted {
		if a.Identity == stringIdentity {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s appears in neither the accepted nor the refused list", stringIdentity)
	}
	// All three of the set are there: binding one must not take its
	// siblings with it, which was the property when one of them was
	// refused and is the property now that none is.
	accepted := 0
	for _, a := range res.Accepted {
		if strings.HasPrefix(a.Identity, "swiftfixture.ext:E1xHost.e1xOverloaded:") {
			accepted++
		}
	}
	if accepted != 3 {
		t.Errorf("accepted %d of the e1xOverloaded signatures, want 3", accepted)
	}
}

// TestE1ForeignExtensionStaysRefused is the disclosure half of the slice.
//
// Foundation.UUID's two extension members mangle correctly in this fixture —
// e1xForeignPlain carries a swiftfixture component and e1xForeignMoved carries
// none — but swiftgen cannot own a UUID value, because the wrapper's storage
// comes from an initializer this module does not declare. They are refused for
// the module their target names, which is a read fact, and not for a spelling
// the parser could not split.
func TestE1ForeignExtensionStaysRefused(t *testing.T) {
	res, _ := generate(t)
	want := map[string]bool{
		"e1xForeignPlain": false,
		"e1xForeignMoved": false,
	}
	for _, r := range res.Refused {
		if _, ok := want[r.Name]; !ok {
			continue
		}
		want[r.Name] = true
		if !strings.Contains(r.Reason, "extension target is foreign module") {
			t.Errorf("%s refused for %q, want the foreign-module reason", r.Name, r.Reason)
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("%s is not in the refusals; it must be refused or bound, never dropped", name)
		}
	}
}
