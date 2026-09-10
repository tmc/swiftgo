package swiftgen

import (
	"strings"
	"testing"
)

// The fixture's three lifetime suites used to be selected by a switch on the
// fixture's own type names. These tests pin the property that replaced it:
// selection follows the recorded capability, so renaming a fixture type keeps
// the tooth, and a module that cannot compile a body never gets it emitted.
//
// The receivers below are built with renamed types on purpose. Under the old
// switch every "renamed" case here selected nothing at all, which is the
// silent-coverage-loss this selection exists to prevent.

// accS1Shaped is the fixture's AccS1 shape: a value receiver with a one-Int
// init and a one-Int-to-Int method.
func accS1Shaped(name string) ReceiverBinding {
	return ReceiverBinding{
		TypeName:    name,
		GoName:      name,
		Initializer: "init(a:)",
		InitParams:  []string{"int"},
		InitLabels:  []string{"a"},
		Methods: []MethodBinding{{
			GoName:    "Weighted",
			SwiftName: "weighted",
			Params:    []string{"int"},
			Labels:    []string{""},
			Result:    "int",
		}},
	}
}

// accClassShaped is the fixture's AccClass shape: a class receiver with an
// all-Int init.
func accClassShaped(name string) ReceiverBinding {
	return ReceiverBinding{
		TypeName:     name,
		GoName:       name,
		InitIdentity: "m." + name + ".init(open: Swift.Int, sealed: Swift.Int)",
		IsClass:      true,
		Initializer:  "init(open:sealed:)",
		InitParams:   []string{"int", "int"},
		InitLabels:   []string{"open", "sealed"},
	}
}

func deinitCounterBinding(name string) Binding {
	return Binding{GoName: name, SwiftName: name, Result: "int"}
}

func TestLifetimeReceiverSelectsByCapabilityNotName(t *testing.T) {
	tests := []struct {
		name       string
		receivers  []ReceiverBinding
		wantType   string
		wantMethod string
		wantOK     bool
	}{{
		name:       "fixture name",
		receivers:  []ReceiverBinding{accS1Shaped("AccS1")},
		wantType:   "AccS1",
		wantMethod: "Weighted",
		wantOK:     true,
	}, {
		// The whole point: the old switch emitted nothing here.
		name:       "renamed type keeps the tooth",
		receivers:  []ReceiverBinding{accS1Shaped("ZzS1")},
		wantType:   "ZzS1",
		wantMethod: "Weighted",
		wantOK:     true,
	}, {
		name: "first satisfying receiver wins, in recorded order",
		receivers: []ReceiverBinding{
			accS1Shaped("AaFirst"),
			accS1Shaped("ZzSecond"),
		},
		wantType:   "AaFirst",
		wantMethod: "Weighted",
		wantOK:     true,
	}, {
		name:      "no receivers",
		receivers: nil,
		wantOK:    false,
	}, {
		name: "class receiver is not the value-lifetime case",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.IsClass = true
			return r
		}()},
		wantOK: false,
	}, {
		name: "no initializer means no way to make one",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.Initializer = ""
			return r
		}()},
		wantOK: false,
	}, {
		name: "init arity the body does not write",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.InitParams = []string{"int", "int"}
			return r
		}()},
		wantOK: false,
	}, {
		name: "no method to call across the Close",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.Methods = nil
			return r
		}()},
		wantOK: false,
	}, {
		name: "async method would need a context argument",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.Methods[0].Async = true
			return r
		}()},
		wantOK: false,
	}, {
		name: "mutating method returns nothing to discard",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.Methods[0].Mutating = true
			return r
		}()},
		wantOK: false,
	}, {
		name: "resilient-struct result would need its own Close",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.Methods[0].ValueResult = "ZzBox"
			return r
		}()},
		wantOK: false,
	}, {
		name: "non-Int method result",
		receivers: []ReceiverBinding{func() ReceiverBinding {
			r := accS1Shaped("ZzS1")
			r.Methods[0].Result = "string"
			return r
		}()},
		wantOK: false,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, m, ok := lifetimeReceiver(tt.receivers)
			if ok != tt.wantOK {
				t.Fatalf("lifetimeReceiver ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if r.TypeName != tt.wantType {
				t.Errorf("selected receiver %q, want %q", r.TypeName, tt.wantType)
			}
			if m.GoName != tt.wantMethod {
				t.Errorf("selected method %q, want %q", m.GoName, tt.wantMethod)
			}
		})
	}
}

func TestClassLifetimeReceiverSelectsByCapabilityNotName(t *testing.T) {
	counter := deinitCounterBinding("SwiftaccxClassDeinitCount")
	tests := []struct {
		name        string
		receivers   []ReceiverBinding
		bound       []Binding
		wantType    string
		wantCounter string
		wantOK      bool
	}{{
		name:        "fixture names",
		receivers:   []ReceiverBinding{accClassShaped("AccClass")},
		bound:       []Binding{counter},
		wantType:    "AccClass",
		wantCounter: "SwiftaccxClassDeinitCount",
		wantOK:      true,
	}, {
		// The old switch emitted nothing once the class was renamed.
		name:        "renamed class keeps the tooth",
		receivers:   []ReceiverBinding{accClassShaped("ZzClass")},
		bound:       []Binding{counter},
		wantType:    "ZzClass",
		wantCounter: "SwiftaccxClassDeinitCount",
		wantOK:      true,
	}, {
		name:        "counter may be renamed too, so long as it stays a counter",
		receivers:   []ReceiverBinding{accClassShaped("ZzClass")},
		bound:       []Binding{deinitCounterBinding("ZzModuleDeinitCount")},
		wantType:    "ZzClass",
		wantCounter: "ZzModuleDeinitCount",
		wantOK:      true,
	}, {
		// Without an observer there is nothing to assert, so emitting
		// nothing is the honest answer rather than a weaker test.
		name:      "no deinit counter, no suite",
		receivers: []ReceiverBinding{accClassShaped("ZzClass")},
		bound:     nil,
		wantOK:    false,
	}, {
		name:      "value receiver is not the class case",
		receivers: []ReceiverBinding{accS1Shaped("ZzS1")},
		bound:     []Binding{counter},
		wantOK:    false,
	}, {
		name:      "counter taking arguments is not callable by the body",
		receivers: []ReceiverBinding{accClassShaped("ZzClass")},
		bound: []Binding{func() Binding {
			b := counter
			b.Params = []string{"int"}
			return b
		}()},
		wantOK: false,
	}, {
		name:      "a static member is not a module function",
		receivers: []ReceiverBinding{accClassShaped("ZzClass")},
		bound: []Binding{func() Binding {
			b := counter
			b.SwiftReceiver = "swiftfixture.AccClass"
			return b
		}()},
		wantOK: false,
	}, {
		name:      "non-Int counter cannot be compared with +1",
		receivers: []ReceiverBinding{accClassShaped("ZzClass")},
		bound: []Binding{func() Binding {
			b := counter
			b.Result = "string"
			return b
		}()},
		wantOK: false,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, c, ok := classLifetimeReceiver(tt.receivers, tt.bound, nil)
			if ok != tt.wantOK {
				t.Fatalf("classLifetimeReceiver ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if r.TypeName != tt.wantType {
				t.Errorf("selected class %q, want %q", r.TypeName, tt.wantType)
			}
			if c.GoName != tt.wantCounter {
				t.Errorf("selected counter %q, want %q", c.GoName, tt.wantCounter)
			}
		})
	}
}

// TestLifetimeSelectionIsNameIndependent is the refutation of the old
// behaviour stated directly: the fixture's shapes under fixture names and
// under arbitrary names must select identically. Under the type-name switch
// the renamed column selected nothing.
func TestLifetimeSelectionIsNameIndependent(t *testing.T) {
	bound := []Binding{deinitCounterBinding("SwiftaccxClassDeinitCount")}
	fixtureNames := []ReceiverBinding{accClassShaped("AccClass"), accS1Shaped("AccS1")}
	renamed := []ReceiverBinding{accClassShaped("ZzClass"), accS1Shaped("ZzS1")}

	for _, tt := range []struct {
		name      string
		receivers []ReceiverBinding
	}{
		{"fixture names", fixtureNames},
		{"renamed", renamed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, ok := lifetimeReceiver(tt.receivers); !ok {
				t.Error("value-lifetime suite would not be emitted")
			}
			if _, _, ok := classLifetimeReceiver(tt.receivers, bound, nil); !ok {
				t.Error("class-lifetime suite would not be emitted")
			}
		})
	}

	// And the selections differ only in the names, not in what was chosen.
	gotFixture := describeLifetimeSelection(fixtureNames, bound, nil)
	gotRenamed := describeLifetimeSelection(renamed, bound, nil)
	wantFixture := "lifetime=AccS1.Weighted class=AccClass counter=SwiftaccxClassDeinitCount"
	wantRenamed := "lifetime=ZzS1.Weighted class=ZzClass counter=SwiftaccxClassDeinitCount"
	if gotFixture != wantFixture {
		t.Errorf("fixture selection = %q, want %q", gotFixture, wantFixture)
	}
	if gotRenamed != wantRenamed {
		t.Errorf("renamed selection = %q, want %q", gotRenamed, wantRenamed)
	}
}

// TestLifetimeSampleArgsAreStable pins the emitted literals. They are what
// keeps a regenerated package byte-identical, so a change here is a change to
// every generated verification package.
func TestLifetimeSampleArgsAreStable(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, ""},
		{1, "7"},
		{2, "7, 11"},
		{3, "7, 11, 11"},
	}
	for _, tt := range tests {
		if got := lifetimeSampleArgs(tt.n); got != tt.want {
			t.Errorf("lifetimeSampleArgs(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
	if got := lifetimeSampleInt(0); got != 7 {
		t.Errorf("lifetimeSampleInt(0) = %d, want 7", got)
	}
	if got := lifetimeSampleInt(1); got != 3 {
		t.Errorf("lifetimeSampleInt(1) = %d, want 3", got)
	}
}

// TestDeinitCounterSuffixIsTheContract documents that the class suite's
// selection rests on an exported-name convention, which is the one name
// coupling that remains and is a contract on the MODULE rather than on any
// receiver type.
func TestDeinitCounterSuffixIsTheContract(t *testing.T) {
	if !strings.HasSuffix("SwiftaccxClassDeinitCount", deinitCounterSuffix) {
		t.Fatalf("the fixture's counter no longer matches %q; the class-lifetime suite would stop being emitted", deinitCounterSuffix)
	}
}

// storedProp / computedProp build the two property shapes the setter suite
// contrasts. Before PropertyBinding recorded IsComputed these were
// indistinguishable to any predicate: both are settable Ints.
func storedProp(name string) PropertyBinding {
	return PropertyBinding{Name: name, GoName: exportedName(name), Type: "int", HasSetter: true, IsComputed: false}
}

func computedProp(name string) PropertyBinding {
	return PropertyBinding{Name: name, GoName: exportedName(name), Type: "int", HasSetter: true, IsComputed: true}
}

// withProps returns a one-Int-init value receiver carrying the given properties.
func withProps(name string, props ...PropertyBinding) ReceiverBinding {
	r := accS1Shaped(name)
	r.Methods = nil
	r.Properties = props
	return r
}

func TestSettersReceiversSelectByCapabilityNotName(t *testing.T) {
	tests := []struct {
		name         string
		receivers    []ReceiverBinding
		wantComputed string
		wantCompProp string
		wantStored   string
		wantStorProp string
		wantOK       bool
	}{{
		name: "fixture shapes",
		receivers: []ReceiverBinding{
			withProps("AccComputed", storedProp("base"), computedProp("v")),
			withProps("AccS1", storedProp("a")),
		},
		wantComputed: "AccComputed", wantCompProp: "V",
		wantStored: "AccS1", wantStorProp: "A",
		wantOK: true,
	}, {
		// The point of the model change: renaming the type keeps the tooth,
		// and the computed half still binds the COMPUTED property.
		name: "renamed types keep the tooth",
		receivers: []ReceiverBinding{
			withProps("ZzRenamedComputed", storedProp("base"), computedProp("v")),
			withProps("ZzRenamedS1", storedProp("a")),
		},
		wantComputed: "ZzRenamedComputed", wantCompProp: "V",
		wantStored: "ZzRenamedS1", wantStorProp: "A",
		wantOK: true,
	}, {
		// The refutation of the pre-IsComputed behaviour: a receiver whose
		// settable Int is STORED must never be chosen for the computed half,
		// because the computed expectation is false of a stored property.
		name: "a stored property is never the computed half",
		receivers: []ReceiverBinding{
			withProps("ZzStoredOnly", storedProp("a")),
			withProps("ZzAlsoStored", storedProp("b")),
		},
		wantOK: false,
	}, {
		name: "computed present but nothing stored to contrast it with",
		receivers: []ReceiverBinding{
			withProps("ZzComputedOnly", computedProp("v")),
		},
		wantOK: false,
	}, {
		// A type carrying both must not supply both halves: the suite exists
		// to contrast two properties, and one object cannot contrast itself.
		name: "both halves never land on one type",
		receivers: []ReceiverBinding{
			withProps("ZzBoth", storedProp("base"), computedProp("v")),
		},
		wantOK: false,
	}, {
		name: "read-only computed property has no setter to test",
		receivers: []ReceiverBinding{
			withProps("ZzRO", func() PropertyBinding { p := computedProp("v"); p.HasSetter = false; return p }()),
			withProps("ZzS", storedProp("a")),
		},
		wantOK: false,
	}, {
		name: "non-Int property the body could not compare",
		receivers: []ReceiverBinding{
			withProps("ZzStr", func() PropertyBinding { p := computedProp("v"); p.Type = "string"; return p }()),
			withProps("ZzS", storedProp("a")),
		},
		wantOK: false,
	}, {
		name: "class receiver is not constructible by this body",
		receivers: []ReceiverBinding{
			func() ReceiverBinding { r := withProps("ZzC", computedProp("v")); r.IsClass = true; return r }(),
			withProps("ZzS", storedProp("a")),
		},
		wantOK: false,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sel, ok := settersReceivers(tt.receivers)
			if ok != tt.wantOK {
				t.Fatalf("settersReceivers ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if sel.Computed.TypeName != tt.wantComputed || sel.ComputedProp.GoName != tt.wantCompProp {
				t.Errorf("computed half = %s.%s, want %s.%s", sel.Computed.TypeName, sel.ComputedProp.GoName, tt.wantComputed, tt.wantCompProp)
			}
			if sel.Stored.TypeName != tt.wantStored || sel.StoredProp.GoName != tt.wantStorProp {
				t.Errorf("stored half = %s.%s, want %s.%s", sel.Stored.TypeName, sel.StoredProp.GoName, tt.wantStored, tt.wantStorProp)
			}
			if sel.ComputedProp.IsComputed == sel.StoredProp.IsComputed {
				t.Error("the two halves must differ in IsComputed; that contrast is the suite")
			}
		})
	}
}

// TestSetterExpectationsAreTheMeasuredOnes pins the literals the emitted body
// carries. setterComputedWant is measured from the fixture's Swift arithmetic
// and cannot be derived, so a change here silently changes what every
// generated package asserts.
func TestSetterExpectationsAreTheMeasuredOnes(t *testing.T) {
	if setterInitArg != 7 || setterComputedSet != 11 || setterComputedWant != 165 || setterStoredSet != 13 {
		t.Errorf("setter expectations changed: init=%d set=%d want=%d stored=%d; 165 is base=11*5 then v=base*3 in the fixture",
			setterInitArg, setterComputedSet, setterComputedWant, setterStoredSet)
	}
}

// TestCompetingDeinitCountersRefuseSelection is the case the fixture grew into
// and the selection did not defend.
//
// a97b2e9 added counterDeinitCount and counterErrorDeinitCount to the fixture,
// declared ahead of the older swiftaccxClassDeinitCount. All three are
// zero-argument Int functions ending in the contract suffix, so all three are
// eligible; the class receiver is chosen separately and independently. Taking
// the first eligible counter therefore paired AccClass with Counter's count,
// and the emitted body asserted "AccClass deinit count" while reading a number
// AccClass never moves.
//
// The pairing is not recoverable from anything the interface records: a
// counter's signature does not name the type it observes. So the module states
// it, in the verify samples, and the table below fixes both halves of the rule
// -- what a stated pairing selects, and that an unstated one is refused rather
// than guessed at by declaration order.
func TestCompetingDeinitCountersRefuseSelection(t *testing.T) {
	class := accClassShaped("AccClass")
	own := deinitCounterBinding("SwiftaccxClassDeinitCount")
	foreign := deinitCounterBinding("CounterDeinitCount")
	other := deinitCounterBinding("CounterErrorDeinitCount")
	pairs := func(observer string) []DeinitObserver {
		return []DeinitObserver{{Class: class.InitIdentity, Observer: observer, Source: "test"}}
	}

	tests := []struct {
		name        string
		bound       []Binding
		observers   []DeinitObserver
		wantCounter string
		wantOK      bool
	}{{
		// Not "unambiguous": a sole counter is selected by convention, not
		// because cardinality proves it observes this class. This row pins
		// that legacy route, not a derivation.
		name:        "sole counter is taken by convention",
		bound:       []Binding{own},
		wantCounter: "SwiftaccxClassDeinitCount",
		wantOK:      true,
	}, {
		// Before the repair this returned CounterDeinitCount purely
		// because it is declared first, which is the defect.
		name:   "foreign counter declared first is refused, not preferred",
		bound:  []Binding{foreign, own},
		wantOK: false,
	}, {
		// Declaration order is not the fix: the other order is equally
		// ambiguous and must be refused just the same.
		name:   "order does not decide it",
		bound:  []Binding{own, foreign},
		wantOK: false,
	}, {
		name:   "the fixture's current three-counter shape",
		bound:  []Binding{foreign, other, own},
		wantOK: false,
	}, {
		// The fixture's shape, with the pairing the fixture states.
		name:        "a stated pairing resolves the three-counter shape",
		bound:       []Binding{foreign, other, own},
		observers:   pairs("SwiftaccxClassDeinitCount"),
		wantCounter: "SwiftaccxClassDeinitCount",
		wantOK:      true,
	}, {
		// The statement is what decides, not declaration order: naming the
		// first-declared counter selects it too. This is the row that would
		// pass by accident under first-wins, so it is kept beside the one
		// above, which would not.
		name:        "the statement decides, not declaration order",
		bound:       []Binding{foreign, other, own},
		observers:   pairs("CounterDeinitCount"),
		wantCounter: "CounterDeinitCount",
		wantOK:      true,
	}, {
		// A pairing naming a counter this module does not bind selects
		// nothing. Validation rejects such a pairing before generation, so
		// this is the belt to that suspenders: selection never falls back
		// to a counter the caller did not name.
		name:      "a pairing naming an absent counter selects nothing",
		bound:     []Binding{foreign, other, own},
		observers: pairs("AbsentDeinitCount"),
		wantOK:    false,
	}, {
		// A pairing for a different class leaves this one ambiguous.
		name:      "a pairing for another class does not decide this one",
		bound:     []Binding{foreign, other, own},
		observers: []DeinitObserver{{Class: "m.Other.init(open: Swift.Int, sealed: Swift.Int)", Observer: "CounterDeinitCount", Source: "test"}},
		wantOK:    false,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, c, ok := classLifetimeReceiver([]ReceiverBinding{class}, tt.bound, tt.observers)
			if ok != tt.wantOK {
				t.Fatalf("selected=%v, want %v (counter %q)", ok, tt.wantOK, c.GoName)
			}
			if !ok {
				return
			}
			if r.TypeName != "AccClass" {
				t.Errorf("receiver = %q, want AccClass", r.TypeName)
			}
			if c.GoName != tt.wantCounter {
				t.Errorf("counter = %q, want %q", c.GoName, tt.wantCounter)
			}
		})
	}
}

// TestAmbiguousCounterIsVisibleInTheSelectionSummary pins that the refusal is
// reported rather than silent: a package that stops emitting the class suite
// says so where a human diagnosing missing coverage will read it.
func TestAmbiguousCounterIsVisibleInTheSelectionSummary(t *testing.T) {
	receivers := []ReceiverBinding{accS1Shaped("AccS1"), accClassShaped("AccClass")}
	bound := []Binding{deinitCounterBinding("CounterDeinitCount"), deinitCounterBinding("SwiftaccxClassDeinitCount")}
	got := describeLifetimeSelection(receivers, bound, nil)
	if !strings.Contains(got, "class=none") {
		t.Errorf("selection summary = %q; want it to report class=none for an ambiguous counter", got)
	}
	if strings.Contains(got, "counter=") {
		t.Errorf("selection summary = %q; want no counter named when none was identified", got)
	}

	// The same inputs plus the pairing: the summary names the counter, which
	// is what makes a retargeted tooth a diff rather than a silent change.
	class := accClassShaped("AccClass")
	observers := []DeinitObserver{{Class: class.InitIdentity, Observer: "SwiftaccxClassDeinitCount", Source: "test"}}
	if got, want := describeLifetimeSelection(receivers, bound, observers), "class=AccClass counter=SwiftaccxClassDeinitCount"; !strings.Contains(got, want) {
		t.Errorf("selection summary = %q, want it to contain %q", got, want)
	}
}
