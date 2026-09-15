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

// ownedValueComposed are the two sentences Generator.ownedValueRefusal builds
// itself rather than relaying. They have no bare form.
var ownedValueComposed = []string{
	"owned value property: result Foundation.URL is a resilient struct; an owned value carries no value-chain property",
	"owned value property: Go name Description is already bound by another property",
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
	for _, sentence := range ownedValueComposed {
		checked++
		if _, ok := Classify(sentence); !ok {
			t.Errorf("Generator.ownedValueRefusal composes %q, which no rule classifies", sentence)
		}
	}
	if checked < len(propertyRefusalSites) {
		t.Fatalf("checked %d sentences for %d pinned fragments", checked, len(propertyRefusalSites))
	}
}
