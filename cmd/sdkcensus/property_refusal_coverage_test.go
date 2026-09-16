package main

import (
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The property path's refusal sentences are produced by
// [swiftgen.Generator.propertyBindingRefusal], by the owned-value binder it
// tails into, and by ownedGetterSymbol, which those two call for a symbol.
// Every one of them reaches this census twice over: bare, because
// Generator.derivedPropertyRefusal reports the answer as it got it, and
// prefixed with "owned value property: ", because Generator.ownedValueRefusal
// passes the same answer through.
//
// Which of them a run prints is decided by the SDK, not by the code: on this
// host three of the sixteen appear and thirteen do not. Rules written from a
// census of this host therefore classify a sample and report it as a census,
// and the failure only shows up on someone else's machine or after an SDK
// bump. That is what this gate is for. It reads the return sites out of the
// swiftgen source rather than out of a census, so a new sentence is red here
// the moment it is written, whether or not any declaration reaches it yet.
//
// The pinning is the set of source fragments, not a count: a count says
// something moved, and the set says which. Where a site returns a named
// constant rather than a literal, the representative sentence below is not
// what is checked: the constant's value is read out of the same source and
// used instead, so rewording the constant cannot leave a stale copy here
// passing while the census prints a sentence no rule answers. The entries are
// kept as documentation of what the constant says today.
var propertyRefusalSites = map[string]string{
	// fragment as it appears in the source -> a representative sentence.
	`"not an instance property with one result"`:              "not an instance property with one result",
	`extensionModuleUnread`:                                   "property of an unresolved extension; the extended type's module is unread",
	`extensionTwoModules`:                                     "property of an extension; the accessor mangler carries one module",
	`extensionUnmeasuredShape`:                                "property of a local extension; only a get-only description or debugDescription String getter is measured on one",
	`"no mangling module for the parent type"`:                "no mangling module for the parent type",
	`"coroutine or addressor accessor "`:                      "coroutine or addressor accessor _read",
	`"a setter on a "`:                                        "a setter on a int64 property is unmeasured",
	`"no getter accessor"`:                                    "no getter accessor",
	`"getter mangler: "`:                                      "getter mangler: unsupported nominal kind",
	`"getter symbol "`:                                        "getter symbol $s3FooV3barSivg did not probe: symbol not found",
	`"setter mangler: "`:                                      "setter mangler: unsupported nominal kind",
	`"setter symbol "`:                                        "setter symbol $s3FooV3barSivs did not probe: symbol not found",
	`"unsupported property type "`:                            "unsupported property type Spatial.Angle2D",
	`"resilient struct property with accessor "`:              "resilient struct property with accessor set; only a getter is measured",
	`"resilient struct stored var; its setter is unmeasured"`: "resilient struct stored var; its setter is unmeasured",
	`reason`: "", // ownedGetterSymbol's answer, scanned separately below
}

// ownedValueComposed pins the return sites of Generator.ownedValueRefusal and
// Generator.ownedValuePropertyRefusal that build a sentence rather than
// relaying propertyBindingRefusal's. Keying on the return EXPRESSION rather
// than on the sentence is deliberate: these are assembled at run time from a
// count, a type spelling or a Go name, so there is no literal in the source to
// resolve the way a constant is resolved above. The expression is what the
// scan can see change.
//
// This half of the scan was missing when the table was first written, and a
// rule went dead without any gate noticing: rule 89 matched the sentence
// "the parent declares N initializer(s) the receiver path refused", 2e7bb1f8
// deleted the branch that emitted it, and nothing here was watching that
// function's returns. The empty representative means the sentence is checked
// elsewhere -- the "+ why" site relays a clause already covered bare and
// prefixed by the loop over propertyRefusalSites.
var ownedValueComposed = map[string]string{
	`"owned value property: Go name " + exportedName(d.Name) + " is a method every owned value type declares"`:                                              "owned value property: Go name Description is a method every owned value type declares",
	`"owned value property: a setter on a String or Optional property is unmeasured, and propertyBinding refuses the pair before it could drop the setter"`: "owned value property: a setter on a String or Optional property is unmeasured, and propertyBinding refuses the pair before it could drop the setter",
	`"owned value property: the getter did not bind"`: "owned value property: the getter did not bind",
	`"owned value property: " + why`:                  "",
	`"owned value property: result " + pb.ValueResult + " is a resilient struct; an owned value carries no value-chain property"`: "owned value property: result Foundation.URL is a resilient struct; an owned value carries no value-chain property",
	`"owned value property: Go name " + pb.GoName + " is already bound by another property"`:                                      "owned value property: Go name Description is already bound by another property",
}

// ownedValueRefusalFuncs are the functions whose composed returns are pinned.
var ownedValueRefusalFuncs = []string{
	"func (g *Generator) ownedValueRefusal",
	"func (g *Generator) ownedValuePropertyRefusal",
}

var ownedValueReturn = regexp.MustCompile(`(?m)^\s*return (.*"owned value property: .*)$`)

// funcBody returns the source of the named function, which is how this gate
// reads return sites without parsing the package.
func funcBody(t *testing.T, src, decl string) string {
	t.Helper()
	start := strings.Index(src, decl)
	if start < 0 {
		t.Fatalf("%s is gone from the sources this gate reads; it is reading the wrong function", decl)
	}
	body := src[start:]
	if end := strings.Index(body[1:], "\nfunc "); end >= 0 {
		body = body[:end+1]
	}
	return body
}

var propertyRefusalReturn = regexp.MustCompile(`return PropertyBinding\{\}, ("(?:[^"\\]|\\.)*"|[A-Za-z_][A-Za-z_0-9]*)`)

var ownedGetterSymbolReturn = regexp.MustCompile(`return "", ("(?:[^"\\]|\\.)*")`)

// constAssignment matches the declaration of a string constant returned by one
// of the refusal sites, so the sentence checked is the one the code emits.
func constAssignment(ident string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(ident) + `\s*=\s*("(?:[^"\\]|\\.)*")`)
}

func readRepoFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// TestPropertyRefusalClausesAreClassified is the gate. It fails when the
// property path grows a refusal sentence the rule table does not answer for,
// and it fails when a pinned sentence stops being classified.
func TestPropertyRefusalClausesAreClassified(t *testing.T) {
	bindMember := readRepoFile(t, "../../swiftgen/bind_member.go")
	valueChain := readRepoFile(t, "../../swiftgen/valuechain.go")

	found := map[string]bool{}
	sites := 0
	for _, src := range []string{bindMember, valueChain} {
		for _, m := range propertyRefusalReturn.FindAllStringSubmatch(src, -1) {
			found[m[1]] = true
			sites++
		}
	}

	// ownedGetterSymbol is reached only through the two `reason` sites
	// above, so its own literals have to be read out of its body rather
	// than out of a return of PropertyBinding.
	start := strings.Index(valueChain, "func (g *Generator) ownedGetterSymbol")
	if start < 0 {
		t.Fatal("ownedGetterSymbol is gone from swiftgen/valuechain.go; this gate is reading the wrong function")
	}
	body := valueChain[start:]
	if end := strings.Index(body[1:], "\nfunc "); end >= 0 {
		body = body[:end+1]
	}
	getterSites := 0
	for _, m := range ownedGetterSymbolReturn.FindAllStringSubmatch(body, -1) {
		found[m[1]] = true
		getterSites++
	}

	// A scan that matched nothing agrees with any pinned set.
	t.Logf("%d PropertyBinding refusal sites, %d ownedGetterSymbol refusal sites, %d distinct fragments",
		sites, getterSites, len(found))
	if sites == 0 || getterSites == 0 {
		t.Fatalf("empty scan: %d PropertyBinding sites, %d ownedGetterSymbol sites", sites, getterSites)
	}

	var added, removed []string
	for fragment := range found {
		if _, ok := propertyRefusalSites[fragment]; !ok {
			added = append(added, fragment)
		}
	}
	for fragment := range propertyRefusalSites {
		if !found[fragment] {
			removed = append(removed, fragment)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	for _, fragment := range added {
		t.Errorf("swiftgen refuses a property with %s and no rule in this table was written for it; "+
			"add the clause to the rule table and a representative sentence here, do not widen a neighbouring rule", fragment)
	}
	for _, fragment := range removed {
		t.Errorf("%s no longer appears in the property path; retire its rule and this entry together", fragment)
	}

	checked := 0
	for fragment, sentence := range propertyRefusalSites {
		if sentence == "" {
			continue
		}
		// A fragment that is not a quoted literal names a constant. Its
		// value, not this table's copy of it, is the sentence the census
		// will see.
		if !strings.HasPrefix(fragment, `"`) {
			m := constAssignment(fragment).FindStringSubmatch(bindMember + valueChain)
			if m == nil {
				t.Fatalf("%s is returned as a refusal but its value is not declared in the sources this gate reads; "+
					"an unresolved constant is the blindness this gate exists to remove", fragment)
			}
			value, err := strconv.Unquote(m[1])
			if err != nil {
				t.Fatalf("%s = %s: %v", fragment, m[1], err)
			}
			if value != sentence {
				t.Logf("%s now reads %q; the entry in propertyRefusalSites still says %q and is only documentation",
					fragment, value, sentence)
			}
			sentence = value
		}
		checked++
		if _, ok := Classify(sentence); !ok {
			t.Errorf("%s produces %q, which no rule classifies", fragment, sentence)
		}
		prefixed := "owned value property: " + sentence
		if _, ok := Classify(prefixed); !ok {
			t.Errorf("%s produces %q on the owned-value route, which no rule classifies", fragment, prefixed)
		}
	}
	// The composed half: pin the return sites themselves, so a site that is
	// added or deleted is reported even though its sentence is assembled at
	// run time and cannot be read out of the source.
	composed := map[string]bool{}
	for _, decl := range ownedValueRefusalFuncs {
		for _, m := range ownedValueReturn.FindAllStringSubmatch(funcBody(t, valueChain, decl), -1) {
			composed[strings.TrimSpace(m[1])] = true
		}
	}
	if len(composed) == 0 {
		t.Fatal("empty scan: no composed owned-value refusal return site was found")
	}
	for expr := range composed {
		if _, ok := ownedValueComposed[expr]; !ok {
			t.Errorf("Generator.ownedValueRefusal grew the return site `return %s` and no representative sentence is pinned for it; "+
				"add one here and a rule for the sentence it builds", expr)
		}
	}
	for expr := range ownedValueComposed {
		if !composed[expr] {
			t.Errorf("`return %s` no longer appears in the owned-value refusal path; retire its rule and this entry together", expr)
		}
	}
	for expr, sentence := range ownedValueComposed {
		if sentence == "" {
			continue
		}
		checked++
		if _, ok := Classify(sentence); !ok {
			t.Errorf("`return %s` composes %q, which no rule classifies", expr, sentence)
		}
	}
	t.Logf("%d composed owned-value refusal return sites", len(composed))
	if checked < len(propertyRefusalSites) {
		t.Fatalf("checked %d sentences for %d pinned fragments", checked, len(propertyRefusalSites))
	}
}
