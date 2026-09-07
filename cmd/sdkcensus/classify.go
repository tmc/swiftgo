package main

import (
	"fmt"
	"sort"
	"strings"
)

// A Class is the tractability verdict on a refusal reason. The census counts
// what the generator refuses; this partition says which of those refusals a
// generator change could ever move.
//
// IMPOSSIBLE means no change to this project can bind the declaration,
// because the reason states a fact about the SDK, the ABI or the fleet
// constraints rather than a fact about the generator. OUT-OF-SCOPE means a
// generator change could bind it and a recorded decision says the project
// will not; a class is OUT-OF-SCOPE only with a cited decision in
// docs/specs, and without one the rows are ADDRESSABLE with an unrecorded
// reason. ADDRESSABLE is everything else, and it is the default direction of
// error on purpose: a refusal is addressable until something says otherwise.
type Class string

const (
	Impossible  Class = "IMPOSSIBLE"
	OutOfScope  Class = "OUT-OF-SCOPE"
	Addressable Class = "ADDRESSABLE"
)

// A Mechanism is the fact a class verdict rests on, named once and shared by
// every rule that reaches the same conclusion. Basis states the mechanism in
// full: for IMPOSSIBLE it must exhibit why no generator change can move the
// rows, because a search that found nothing is NOT-FOUND and not a mechanism.
// Decision and Quote are the citation an OUT-OF-SCOPE verdict rests on;
// Decision is a tracked path under docs/specs and Quote is a string that must
// appear in it. Both are empty for every other class.
type Mechanism struct {
	Name     string
	Class    Class
	Basis    string
	Decision string
	Quote    string
}

// A partitionRule maps refusal-reason text to a mechanism. A rule matches
// when every string in All appears in the reason and no string in Not does.
// Rules are keyed on whole explanatory clauses rather than on bare leading
// words: a rule keyed on "parameter " or "unmeasured:" alone matches refusal
// text nobody has read, which is how a partition acquires a silent default
// bucket without declaring one. TestNovelReasonsAreNotAbsorbed holds this.
type partitionRule struct {
	Mechanism string
	All       []string
	Not       []string
}

// mechanisms is the complete set of facts this partition rests on. Every
// rule names one, and a mechanism named by no rule, or a rule naming no
// mechanism, is a test failure.
//
// Provenance for every count quoted below: branch main-pi-session at accd4ef,
// measured in the checkout /Volumes/tmc/go/src/github.com/tmc/swiftgo, host
// m4max.local, macOS 26.6.2, SDK MacOSX 26.5, target macOS 26.0 unless a
// basis names another. 50694 declarations, 2870 accepted, 47824 refused.
var mechanisms = []Mechanism{
	{
		Name:  "emit-into-client",
		Class: Addressable,
		Basis: "UNMEASURED: this refusal merges @_alwaysEmitIntoClient and " +
			"@backDeployed without retaining the attribute in the detail rows. " +
			"Ordinary AEIC function definitions have non-ABI linkage, but " +
			"back deployment also retains an original function entry point; " +
			"only its thunk and fallback use client-emitted linkage. The mixed " +
			"population's attribute split, SDK symbols, target requirements, " +
			"and safe Go callability are unmeasured. ADDRESSABLE follows the " +
			"evidence default, not a proof that every row can be bound. See " +
			"docs/specs/emit-into-client-tractability-correction-2026-09-07.md.",
	},
	{
		Name:  "not-on-this-platform",
		Class: Addressable,
		Basis: "UNMEASURED: SDK symbol presence and safe Go callability are not established. " +
			"The interface carries an unavailable attribute, which no deployment " +
			"target clears. Swift can retain unavailable declarations for ABI " +
			"compatibility; stripping and runtime trap stubs depend on compiler " +
			"mode. The attribute alone therefore does not prove symbol absence " +
			"or that no project change can bind the row. ADDRESSABLE follows " +
			"this partition's evidence default, not a proof of safe binding. See " +
			"docs/specs/unavailable-tractability-correction-2026-09-07.md.",
	},
	{
		Name:  "obsoleted",
		Class: Impossible,
		Basis: "The retained population is six Charts buildPartialBlock functions. " +
			"All six join the target-14.0 run with identical identities. Current " +
			"source at the recorded SDK path explicitly marks all six " +
			"@_alwaysEmitIntoClient; that attribute, not their combined downstream " +
			"refusal label, supplies the non-ABI linkage premise. The historical " +
			"interface hash was not recorded, so this is current same-path " +
			"source matched to retained identities. The conclusion is limited " +
			"to these callable declaration rows under the fleet constraints. See " +
			"docs/specs/final-tractability-mechanisms-2026-09-07.md.",
	},
	{
		Name:  "deinitializer",
		Class: Addressable,
		Basis: "UNMEASURED: correct ownership-aware Go callability is not established. " +
			"Swift has destroying and deallocating destructor entities, and native " +
			"release dispatches destruction through heap metadata. The generator " +
			"refuses deinitializers because it has no ownership-aware call site; " +
			"that implementation limit does not prove that no project change can " +
			"bind them. ADDRESSABLE follows this partition's evidence default, " +
			"not a proof of safe binding for any row. See " +
			"docs/specs/deinitializer-tractability-correction-2026-09-07.md.",
	},
	{
		Name:  "no-symbol",
		Class: Addressable,
		Basis: "UNMEASURED: all 53 rows say no declaration name. " +
			"swiftinterface.Classify emits this before symbol lookup when the " +
			"parser supplies an empty function name. Neither a failed search " +
			"nor a missing ABI entry was observed. This is a parser or naming " +
			"blocker; actual callability remains unmeasured. Keep the census's " +
			"reachabilityFor unchanged and record the partition's correction.",
	},
	{
		Name:  "not-a-callable",
		Class: Impossible,
		Basis: "In the census's callable-declaration unit, the selected rows " +
			"are nominal declarations rather than functions to call: the complete " +
			"retained population is 2892 structs, 510 enums and 375 classes, " +
			"with all 3777 identities and kinds preserved in the target-14.0 " +
			"join. This does not assert impossibility of type support, metadata " +
			"accessors, constructors or member APIs. Future kinds are not " +
			"certified by this finite enumeration. See " +
			"docs/specs/final-tractability-mechanisms-2026-09-07.md.",
	},

	{
		Name:  "async",
		Class: OutOfScope,
		Basis: "Direct entry to an async function needs the task context in x22 " +
			"and an executor to resume on. The project recorded this as deferred " +
			"for v1, not as unreachable: docs/specs/reachability.md says the " +
			"runtime entry points exist and driving continuation resumption " +
			"without a compiled Swift shim is what is deferred. If that decision " +
			"is reversed these 514 rows are ADDRESSABLE.",
		Decision: "docs/specs/reachability.md",
		Quote:    "async                     yes       no, in v1",
	},
	{
		Name:  "actor-isolated",
		Class: OutOfScope,
		Basis: "Calling an actor-isolated declaration requires entering the " +
			"actor's executor. Recorded as deferred for v1 on the same table as " +
			"async, and reversible on the same terms.",
		Decision: "docs/specs/reachability.md",
		Quote:    "actor isolation           yes       no, in v1",
	},
	{
		Name:  "foreign-module-extension",
		Class: OutOfScope,
		Basis: "The declaration extends a type owned by another module, so the " +
			"mangled name carries a module the generator is not emitting for. " +
			"THIS CLASS IS ESCALATED, NOT SETTLED. The cited decision is scoped " +
			"on its face to SwiftUI framework binding, and only 624 of these 1696 " +
			"rows are declared in SwiftUI or SwiftUICore; 1072 are elsewhere, led " +
			"by Foundation 308, CoreData 217 and AppKit 77. Reading the " +
			"prohibition project-wide leaves this partition's ADDRESSABLE at " +
			"36269 after the 53 nameless rows move to ADDRESSABLE; reading " +
			"it as SwiftUI-only moves those 1072 rows and makes ADDRESSABLE 37341. Note that a SwiftUI-only reading does NOT move " +
			"all 1696, as an earlier estimate of 37759 assumed. That is a " +
			"decision to record, not a measurement to " +
			"take, and it is left where the census had it until it is recorded. " +
			"One caveat for whoever records it: this is a first-blocker " +
			"population, and the SwiftUI record measured that resolving foreign " +
			"extension provenance conserved its 468 rows downstream and gained 0.",
		Decision: "docs/specs/swiftui-framework-binding-scope-2026-08-22.md",
		Quote:    "This decision is only about direct binding of **SwiftUI framework declarations",
	},

	{
		Name:  "deployment-target",
		Class: Addressable,
		Basis: "The SDK vends the declaration and the deployment target the " +
			"census classifies against predates it. This is a knob, not a fact " +
			"about the program: Generator.MinimumMacOS, reached by the census's " +
			"-target flag. Measured, not asserted: at -target 26.5 all 153 rows " +
			"leave this refusal, 39 become ACCEPTED, 0 previously-accepted rows " +
			"are lost, 0 rows become newly unavailable, and the other 114 conserve " +
			"into named downstream blockers. The census counted these IMPOSSIBLE " +
			"until 2026-09-06; that was wrong and this is the correction.",
	},
	{
		Name:  "inlinable",
		Class: Addressable,
		Basis: "@inlinable is not @_alwaysEmitIntoClient. The compiler gives it " +
			"Limit::None, hence SILLinkage::Public and an ordinary exported " +
			"symbol; 720 of 951 such stdlib declarations have one and 716 of 716 " +
			"nameable ones resolved through dlsym. What blocks these 624 rows is " +
			"that the generator has no function-symbol mangler for them, which is " +
			"a generator change. NOTE A CONFLICT IN THE TRACKED RECORD: " +
			"docs/specs/reachability.md still lists inlinable under out of reach " +
			"because it has no symbol to call. That claim was refuted by " +
			"docs/specs/inlinable-linkage-2026-08-07.md, which read it out of the " +
			"compiler source, and the later measurement is the one this partition " +
			"follows.",
	},
	{
		Name:  "generic-witness-table",
		Class: Addressable,
		Basis: "An unspecialized generic exports no symbol, so binding one means " +
			"building the metadata and witness tables the callee expects and " +
			"calling the generic entry point. That is generator work on a known " +
			"ABI, and specializations that the image does export are already " +
			"bound today.",
	},
	{
		Name:  "extension-shape",
		Class: Addressable,
		Basis: "The declaration is a member of an extension whose shape the " +
			"generator does not read, or whose parent it cannot resolve. Nothing " +
			"about the ABI is in the way; the interface text is.",
	},
	{
		Name:  "extension-mangling",
		Class: Addressable,
		Basis: "The mangler carries a single module and an extension member needs " +
			"two: the module that declares the type and the module that declares " +
			"the extension. A mangler change, in this project's own code.",
	},
	{
		Name:  "property-accessor",
		Class: Addressable,
		Basis: "A property, subscript or accessor the generator does not emit a " +
			"call for. Do not read this cluster's size as property work: " +
			"docs/specs/property-refusals-are-receiver-refusals-2026-09-06.md " +
			"measured that 7252 of 8294 such rows (87.4%) are refused because no " +
			"owned value of the parent type exists to place in self, and 0 of " +
			"their 2600 parents has an accepted initializer.",
	},
	{
		Name:  "receiver-shape",
		Class: Addressable,
		Basis: "No receiver value of the parent type can be built, so no member " +
			"of it can be called. Every string in this mechanism is a different " +
			"gate on the same fact, and the fact is value provenance rather than " +
			"a property of the member being refused.",
	},
	{
		Name:  "argument-provenance",
		Class: Addressable,
		Basis: "Value provenance again, one level out: the declaration is " +
			"callable but a value of a PARAMETER's type cannot be constructed. " +
			"Held separate from receiver-shape because the fix is the same " +
			"mechanism applied to a different position, and from type-lowering " +
			"because the type's layout is not what is missing.",
	},
	{
		Name:  "go-naming",
		Class: Addressable,
		Basis: "Two Swift declarations reach the same Go identifier, or a Swift " +
			"name has no Go spelling. Renaming is entirely inside the generator.",
	},
	{
		Name:  "closure-callback",
		Class: Addressable,
		Basis: "A parameter or result is a closure the generator has not measured " +
			"a calling convention for. Swift closures are a context pointer and a " +
			"function pointer; the shapes are ABI, and some are already bound.",
	},
	{
		Name:  "objc-entry",
		Class: Addressable,
		Basis: "The declaration is reached through an Objective-C selector rather " +
			"than a Swift mangled symbol. objc_msgSend is a C entry point the " +
			"project may call; what is missing is the generator emitting it.",
	},
	{
		Name:  "inout-storage",
		Class: Addressable,
		Basis: "An inout parameter needs storage the caller owns for the duration " +
			"of the call. Swift passes it as a pointer, and this project already " +
			"executes inout, per the ABI-shapes table in docs/specs/reachability.md.",
	},
	{
		Name:  "symbol-resolution",
		Class: Addressable,
		Basis: "A symbol the generator named did not resolve at generation time, " +
			"or a metadata accessor was not found where it looked. Distinct from " +
			"no-symbol: here the resolution attempt is the thing that failed, and " +
			"the census records it as reachable.",
	},
	{
		Name:  "mangling",
		Class: Addressable,
		Basis: "The generator's mangler declined to produce a name for a " +
			"construct it does not encode yet. The Swift mangling grammar is " +
			"documented and the encoder is this project's code.",
	},
	{
		Name:  "oracle-witness",
		Class: Addressable,
		Basis: "The declaration was refused for want of a differential witness to " +
			"compare the Go call against, not for want of a way to call it. This " +
			"is test-harness work; the binding itself is not what is blocked.",
	},
	{
		Name:  "type-lowering",
		Class: Addressable,
		Basis: "A parameter or result type has no measured Go lowering: its " +
			"layout, its element stride, its tag placement or its register " +
			"placement has not been established. Each is a measurement this " +
			"project takes routinely, and the ones already taken are what the " +
			"2870 accepted declarations rest on.",
	},
}

// rules maps refusal text to a mechanism. Order does not matter: every rule
// that matches a reason must name the SAME mechanism, and a reason matched by
// rules that disagree is unclassified rather than resolved by precedence.
// Disagreement is a bug in this table, not a tie to break.
var rules = []partitionRule{
	{"emit-into-client", []string{"emit-into-client:"}, nil},

	{"not-on-this-platform", []string{"unavailable: unavailable on "}, nil},

	{"obsoleted", []string{"unavailable: obsoleted in macOS "}, nil},

	{"deinitializer", []string{"deinitializer is not callable from Go"}, nil},
	{"deinitializer", []string{"deinitializer; the runtime calls it when the last reference drops"}, nil},

	{"no-symbol", []string{"no-symbol: no declaration name"}, nil},

	{"not-a-callable", []string{"not a function; only functions are bound"}, nil},

	{"async", []string{"async:"}, nil},

	{"actor-isolated", []string{"actor-isolated:"}, nil},

	{"foreign-module-extension", []string{"extension target is foreign module"}, nil},

	{"deployment-target", []string{"unavailable: introduced in macOS "}, nil},

	{"inlinable", []string{"inlinable:"}, nil},

	{"generic-witness-table", []string{"generic-runtime:"}, nil},
	{"generic-witness-table", []string{"generic: generic signature"}, nil},
	{"generic-witness-table", []string{"protocol requirement; witness dispatch"}, nil},

	{"extension-shape", []string{"unsupported-shape: member of extension"}, []string{"extension target is foreign module"}},
	{"extension-shape", []string{"unsupported-shape: parent type"}, nil},
	{"extension-shape", []string{"unsupported-shape: enclosing scope unread"}, nil},

	{"extension-mangling", []string{"the initializer mangler carries one module"}, nil},
	{"extension-mangling", []string{"the accessor mangler carries one module"}, nil},

	{"property-accessor", []string{"unsupported property type"}, nil},
	{"property-accessor", []string{"property accessor is unresolved"}, nil},
	{"property-accessor", []string{"unmeasured: property;"}, nil},
	{"property-accessor", []string{"owned value property:"}, nil},
	{"property-accessor", []string{"unmeasured: static property with accessors"}, nil},
	{"property-accessor", []string{"accessor-coroutine:"}, nil},
	{"property-accessor", []string{"throws-unmeasured:"}, nil},
	{"property-accessor", []string{"subscript:"}, nil},
	{"property-accessor", []string{"property is not callable as a top-level function"}, nil},
	{"property-accessor", []string{"subscript is unsupported"}, nil},

	{"receiver-shape", []string{"generic receiver parent"}, nil},
	{"receiver-shape", []string{"receiver method is ambiguous"}, nil},
	{"receiver-shape", []string{"is not a resilient struct"}, nil},
	{"receiver-shape", []string{"frozen receiver"}, nil},
	{"receiver-shape", []string{"receiver parent has inheritance"}, nil},
	{"receiver-shape", []string{"receiver parent has no usable initializer"}, nil},
	{"receiver-shape", []string{"initializer is ambiguous or unsupported"}, nil},
	{"receiver-shape", []string{"receiver method with an inout parameter"}, nil},
	{"receiver-shape", []string{"mutating-self:"}, nil},
	{"receiver-shape", []string{"metatype-self:"}, nil},
	{"receiver-shape", []string{"no receiver wrapper is built for that type"}, nil},
	{"receiver-shape", []string{"is ambiguous or unsupported"}, []string{"receiver method is ambiguous", "initializer is ambiguous or unsupported"}},
	{"receiver-shape", []string{"metatype dispatch is unmeasured"}, nil},
	{"receiver-shape", []string{"dispatch thunk relays x21"}, nil},
	{"receiver-shape", []string{"class-dispatch:"}, nil},
	{"receiver-shape", []string{"selected receiver symbol unavailable"}, nil},
	{"receiver-shape", []string{"initializer constructor name collision:"}, nil},

	{"argument-provenance", []string{"cannot be constructed; its initializer is not bound"}, nil},
	{"argument-provenance", []string{"has no matching readable integer property"}, nil},
	{"argument-provenance", []string{"and this module declares nothing that returns one"}, nil},

	{"go-naming", []string{"name is not spellable as a Go identifier"}, nil},
	{"go-naming", []string{"does not distinguish the"}, nil},
	{"go-naming", []string{"is already bound"}, nil},
	{"go-naming", []string{"is already declared on receiver"}, nil},

	{"closure-callback", []string{"callback-swift:"}, nil},
	{"closure-callback", []string{"closure-return:"}, nil},
	{"closure-callback", []string{"escaping closure of an unmeasured shape"}, nil},

	{"objc-entry", []string{"objc selector:"}, nil},
	{"objc-entry", []string{"objc-entry:"}, nil},

	{"inout-storage", []string{"unsupported-shape: inout parameter"}, nil},

	{"symbol-resolution", []string{"does not resolve: resolve"}, nil},
	{"symbol-resolution", []string{"metadata accessor is unavailable"}, nil},

	{"mangling", []string{"cannot be mangled:"}, nil},

	{"oracle-witness", []string{"for a differential"}, nil},
	{"oracle-witness", []string{"nothing to compare against"}, []string{"objc selector:"}},
	{"oracle-witness", []string{"there is no result to compare against"}, nil},

	{"type-lowering", []string{"unsupported-type:"}, nil},
	{"type-lowering", []string{"has no measured Go lowering"}, nil},
	{"type-lowering", []string{"is an erasing box"}, nil},
	{"type-lowering", []string{"has no measured element layout"}, nil},
	{"type-lowering", []string{"has no measured tag placement"}, nil},
	{"type-lowering", []string{"its element stride is not part of its ABI"}, nil},
	{"type-lowering", []string{"is not one swifthashed can build"}, nil},
	{"type-lowering", []string{"is a hashed collection"}, nil},
	{"type-lowering", []string{"is not frozen; its cases are not part of its ABI"}, nil},
	{"type-lowering", []string{"a refined protocol's own constraints are"}, nil},
	{"type-lowering", []string{"nothing here reads a refined protocol"}, nil},
	{"type-lowering", []string{"has associated type"}, nil},
	{"type-lowering", []string{"whose protocol declarations this interface does not print"}, nil},
	{"type-lowering", []string{"does not name a module-qualified protocol"}, nil},
	{"type-lowering", []string{"which Swift passes as an Array"}, nil},
	{"type-lowering", []string{"unmeasured: String parameter"}, nil},
	{"type-lowering", []string{"unmeasured: Array parameter"}, nil},
	{"type-lowering", []string{"unmeasured: Array of String parameter"}, nil},
	{"type-lowering", []string{"each element carries its own storage and ownership"}, nil},
	{"type-lowering", []string{"is all floating-point"}, nil},
	{"type-lowering", []string{"an all-floating-point struct is measured only at two words"}, nil},
	{"type-lowering", []string{"packs field rawValue into part of a word"}, nil},
	{"type-lowering", []string{"unsupported-shape: unreadable parameter type"}, nil},
	{"type-lowering", []string{"key-path:"}, nil},
}

// mechanismsByName indexes mechanisms; a rule naming a key absent from it is
// caught by TestEveryRuleNamesAMechanism, not by a nil check here.
var mechanismsByName = func() map[string]Mechanism {
	m := make(map[string]Mechanism, len(mechanisms))
	for _, x := range mechanisms {
		m[x.Name] = x
	}
	return m
}()

func (r partitionRule) matches(reason string) bool {
	for _, s := range r.All {
		if !strings.Contains(reason, s) {
			return false
		}
	}
	for _, s := range r.Not {
		if strings.Contains(reason, s) {
			return false
		}
	}
	return true
}

// Classify returns the mechanism a refusal reason falls under. It reports
// false when no rule matches and when the rules that match disagree; there is
// no default bucket, and a caller must treat false as "this partition does
// not cover that reason" rather than substituting a class of its own. That is
// the whole point: a partition with a default bucket silently absorbs every
// refusal string written after it, and reports full coverage while doing so.
func Classify(reason string) (Mechanism, bool) {
	name := ""
	for _, rule := range rules {
		if !rule.matches(reason) {
			continue
		}
		if name == "" {
			name = rule.Mechanism
			continue
		}
		if rule.Mechanism != name {
			return Mechanism{}, false
		}
	}
	if name == "" {
		return Mechanism{}, false
	}
	m, ok := mechanismsByName[name]
	return m, ok
}

// A Partition is the census refusal surface split three ways. Unclassified
// holds the reasons no rule covers, and it is the field that decides whether
// the rest of the numbers mean anything: a partition reporting counts over an
// incomplete set of reasons is reporting a sample and calling it a census.
type Partition struct {
	ByClass         map[Class]int
	ByMechanism     map[string]int
	Total           int
	Unclassified    map[string]int
	UnclassifiedRow int
}

// PartitionRefusals classifies a reason-to-count map, which is what
// Summary.Refusals is.
func PartitionRefusals(refusals map[string]int) Partition {
	p := Partition{
		ByClass:      make(map[Class]int),
		ByMechanism:  make(map[string]int),
		Unclassified: make(map[string]int),
	}
	for reason, count := range refusals {
		m, ok := Classify(reason)
		if !ok {
			p.Unclassified[reason] = count
			p.UnclassifiedRow += count
			continue
		}
		p.ByClass[m.Class] += count
		p.ByMechanism[m.Name] += count
		p.Total += count
	}
	return p
}

// Report renders the partition for the census's stdout. It prints the
// unclassified reasons rather than a count of them, because a reason nobody
// has read is the only thing on this report that needs acting on.
func (p Partition) Report() string {
	var b strings.Builder
	for _, c := range []Class{Impossible, OutOfScope, Addressable} {
		fmt.Fprintf(&b, "  %-14s %6d\n", c, p.ByClass[c])
	}
	fmt.Fprintf(&b, "  %-14s %6d\n", "classified", p.Total)

	type pair struct {
		name  string
		count int
	}
	var ms []pair
	for name, n := range p.ByMechanism {
		ms = append(ms, pair{name, n})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].count > ms[j].count })
	b.WriteString("\n  by mechanism:\n")
	for _, m := range ms {
		fmt.Fprintf(&b, "    %6d  %-24s %s\n", m.count, m.name, mechanismsByName[m.name].Class)
	}

	if n := p.ByMechanism["emit-into-client"]; n > 0 {
		fmt.Fprintf(&b, "\n  UNMEASURED: attribute split, SDK symbols, targets and safe Go binding for %d combined emit-into-client rows; ADDRESSABLE is an evidence default\n", n)
	}
	if n := p.ByMechanism["not-on-this-platform"]; n > 0 {
		fmt.Fprintf(&b, "\n  UNMEASURED: SDK symbols and safe Go binding for %d unavailable rows; ADDRESSABLE is an evidence default\n", n)
	}
	if n := p.ByMechanism["deinitializer"]; n > 0 {
		fmt.Fprintf(&b, "\n  UNMEASURED: ownership-aware Go binding for %d deinitializer rows; ADDRESSABLE is an evidence default\n", n)
	}

	if n := p.ByMechanism["foreign-module-extension"]; n > 0 {
		fmt.Fprintf(&b, "\n  ESCALATED: scope decision pending for %d foreign-module-extension rows; OUT-OF-SCOPE is provisional\n", n)
	}

	if len(p.Unclassified) > 0 {
		fmt.Fprintf(&b, "\n  UNCLASSIFIED: %d reasons, %d declarations\n", len(p.Unclassified), p.UnclassifiedRow)
		var rs []pair
		for r, n := range p.Unclassified {
			rs = append(rs, pair{r, n})
		}
		sort.Slice(rs, func(i, j int) bool { return rs[i].count > rs[j].count })
		for _, r := range rs {
			fmt.Fprintf(&b, "    %6d  %s\n", r.count, r.name)
		}
	}
	return b.String()
}
