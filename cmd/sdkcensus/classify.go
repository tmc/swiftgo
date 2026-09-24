package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// acceptedDeclarations is the number of declarations the census accepts. It
// is quoted into a mechanism basis rather than written into the prose there,
// because a total written into prose is checked by nothing and goes stale in
// the flattering direction. TestPartitionCoversTheCensus asserts it against
// the live census, so the sentence reddens with the number.
const acceptedDeclarations = 3240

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
	Mechanism    string
	All          []string
	Not          []string
	Pattern      string // If set, the whole explanatory grammar must match.
	pattern      *regexp.Regexp
	ShapeContext bool
}

// mechanisms is the complete set of facts this partition rests on. Every
// rule names one, and a mechanism named by no rule, or a rule naming no
// mechanism, is a test failure.
//
// Provenance for every count quoted below: branch main-pi-session at accd4ef,
// measured in the checkout /Volumes/tmc/go/src/github.com/tmc/swiftgo, host
// m4max.local, macOS 26.6.2, SDK MacOSX 26.5, target macOS 26.0 unless a
// basis names another. The declaration and refusal totals move with the SDK
// and are deliberately not quoted here; the accepted total is
// [acceptedDeclarations], which TestPartitionCoversTheCensus asserts against
// the live census so that the prose cannot drift away from the measurement.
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
		Name:  "noreturn-result",
		Class: Impossible,
		Basis: "The retained population is 18 rows, and every one is a get-only " +
			"var whose declared result type is Swift.Never: seventeen named " +
			"body and one named tableColumnBody, across SwiftUI, SwiftUICore, " +
			"Charts, ExtensionKit and _StoreKit_SwiftUI. Never is an " +
			"uninhabited enum, so the getter has no value to hand back and " +
			"traps instead of returning; the refusal names the declared result " +
			"type, not a lowering this project has not measured. Measured in " +
			"/Volumes/tmc/go/src/github.com/tmc/swiftgo, host m4max.local, " +
			"macOS 26.6.2, SDK MacOSX 26.5, target macOS 26.0, on the census " +
			"run that landed the census-hygiene relabel. The conclusion is " +
			"limited to these callable declaration rows: a Never-typed " +
			"declaration of some other kind is not certified by this " +
			"enumeration.",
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
			strconv.Itoa(acceptedDeclarations) + " accepted declarations rest on.",
	},
	{
		Name:  "failable-initializer",
		Class: Addressable,
		Basis: "MEASURED, and this is not the evidence default. A failable " +
			"initializer returns Optional<Self>, and swiftinterface.Classify " +
			"refuses every one of them up front because that return " +
			"representation had not been observed. It has been now: the " +
			"Optional return of Foundation.URL.init?(string:) is measured and " +
			"bound, and so is the two-parameter " +
			"init?(string:encodingInvalidCharacters:). Both are witnessed " +
			"against Swift by a differential with an inverting calibration arm. " +
			"So the class rests on a binding that exists rather than on the " +
			"absence of a proof that none can. The 62 rows stay refused only " +
			"because admission is opt-in per identity: swiftgen binds a failable " +
			"initializer whose identity is named in its manifest, and Classify " +
			"refuses on the declaration either way, so a bound identity is still " +
			"counted here. Five of the 62 are bound and shipped today -- " +
			"example/localefacts/internal/foundation/swiftgen.json names three " +
			"Foundation.URL and two Foundation.URLComponents string initializers " +
			"-- which makes 62 the size of the class rather than the size of what " +
			"is blocked. Each remaining row differs from a measured one in its " +
			"parameter shape, which is the measurement this project takes " +
			"routinely. See " +
			"docs/specs/failable-initializer-parameter-list-2026-09-12.md.",
	},
}

// rules maps refusal text to a mechanism. Order does not matter: every rule
// that matches a reason must name the SAME mechanism, and a reason matched by
// rules that disagree is unclassified rather than resolved by precedence.
// Disagreement is a bug in this table, not a tie to break.
var rules = []partitionRule{
	{Mechanism: "emit-into-client", All: []string{"emit-into-client:"}, Pattern: `^emit-into-client: body is emitted into the client; no ABI symbol exists to call$`},

	{Mechanism: "not-on-this-platform", All: []string{"unavailable: unavailable on "}, Not: nil, Pattern: `^unavailable: unavailable on (macOS|every platform)$`},

	{Mechanism: "obsoleted", All: []string{"unavailable: obsoleted in macOS "}, Not: nil, Pattern: `^unavailable: obsoleted in macOS 15\.0; the target is macOS 26\.0$`},

	{Mechanism: "deinitializer", All: []string{"deinitializer is not callable from Go"}, Pattern: `^deinitializer is not callable from Go$`},
	{Mechanism: "deinitializer", All: []string{"deinitializer; the runtime calls it when the last reference drops"}, Pattern: `^deinitializer: deinitializer; the runtime calls it when the last reference drops$`},

	{Mechanism: "no-symbol", All: []string{"no-symbol: no declaration name"}, Not: nil, Pattern: `^no-symbol: no declaration name$`},

	{Mechanism: "not-a-callable", All: []string{"not a function; only functions are bound"}, Not: nil, Pattern: `^not a function; only functions are bound$`},

	{Mechanism: "async", All: []string{"async:"}, Not: nil, Pattern: `^async: async signature$`},

	{Mechanism: "actor-isolated", All: []string{"actor-isolated:"}, Not: nil, Pattern: `^actor-isolated: (actor-isolated declaration|member of actor [A-Za-z_][A-Za-z_0-9.]*)$`},

	{Mechanism: "foreign-module-extension", All: []string{"extension target is foreign module"}, Not: nil},

	{Mechanism: "deployment-target", All: []string{"unavailable: introduced in macOS "}, Not: nil, Pattern: `^unavailable: introduced in macOS [0-9]+(\.[0-9]+)*; the target is macOS [0-9]+(\.[0-9]+)*$`},

	{Mechanism: "inlinable", All: []string{"inlinable:"}, Not: nil, Pattern: `^inlinable: inlinable declaration; no function mangler names its symbol to resolve$`},

	{Mechanism: "generic-witness-table", All: []string{"generic-runtime:"}, Not: nil, Pattern: `^generic-runtime: (same-type requirement [^;\n]+; no substitution map is formed|layout requirement [^;\n]+; no layout constraint is read|superclass requirement [^;\n]+; no class metadata is resolved|conformance requirement [^;\n]+; no witness table is acquired)$`},
	{Mechanism: "generic-witness-table", All: []string{"generic: generic signature"}, Not: nil, Pattern: `^generic: generic signature$`},
	{Mechanism: "generic-witness-table", All: []string{"protocol requirement; witness dispatch"}, Not: nil, Pattern: `^protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol$`},

	{Mechanism: "extension-shape", All: []string{"unsupported-shape: member of extension"}, Not: []string{"extension target is foreign module"}, Pattern: `^unsupported-shape: member of extension [^;\n]+; (extension provenance unresolved|extension target unresolved|nested extension|extension target is not module-qualified|extension has conformance|extension has where clause|extension target is generic|extension target is missing or ambiguous|extension target is not public|extension target is a protocol; witness and conforming-self dispatch are unmeasured|extension target is not a final class|extension target [A-Za-z_][A-Za-z_0-9.]* is a foreign type whose own module's interface was not read|extension target is a [a-z]+; only a struct's and a final class's extension context is measured)$`},
	{Mechanism: "extension-shape", All: []string{"unsupported-shape: parent type"}, Not: nil, Pattern: `^unsupported-shape: parent type [^;\n]+ is not client-visible$`},
	{Mechanism: "extension-shape", All: []string{"unsupported-shape: enclosing scope unread"}, Not: nil, Pattern: `^unsupported-shape: enclosing scope unread$`},

	{Mechanism: "property-accessor", All: []string{"unsupported property type"}, Not: nil, Pattern: `^unsupported property type$`},
	{Mechanism: "property-accessor", All: []string{"property accessor is unresolved"}, Not: nil, Pattern: `^property accessor is unresolved or unsupported$`},
	{Mechanism: "property-accessor", All: []string{"unmeasured: property;"}, Not: nil, Pattern: `^unmeasured: property; classifier default, no blocker was derived for this declaration$`},
	{Mechanism: "property-accessor", All: []string{"owned value property:"}, Not: nil, Pattern: `^owned value property: (hashValue is seeded per process, so no oracle can witness its value|Go name [A-Za-z_][A-Za-z_0-9]* is a method every owned value type declares|a setter on a String or Optional property is unmeasured, and propertyBinding refuses the pair before it could drop the setter|the getter did not bind)$`},
	{Mechanism: "property-accessor", All: []string{"unmeasured: static property with accessors"}, Not: nil, Pattern: `^unmeasured: static property with accessors (no accessor block|(get|set|_read|_modify|unsafeAddress|unsafeMutableAddress)( (get|set|_read|_modify|unsafeAddress|unsafeMutableAddress))*); only the getter of a get-only static property is called$`},
	{Mechanism: "property-accessor", All: []string{"accessor-coroutine:"}, Not: nil, Pattern: `^accessor-coroutine: coroutine accessor (_read|_modify); the yield-once convention is unmeasured$`},
	{Mechanism: "property-accessor", All: []string{"throws-unmeasured:"}, Not: nil, Pattern: `^throws-unmeasured: throwing [a-z-]+; only a throwing function's error register is measured$`},
	{Mechanism: "property-accessor", All: []string{"subscript:"}, Not: nil, Pattern: `^subscript: (subscript of a generic type; the nominal's metadata is a hidden argument that is not supplied|non-final class subscript; only the dispatch thunk is exported|variadic subscript index; the callee takes one Array, not a word per index|subscript; its accessors are mangled and called, but no receiver is obtained)$`},
	{Mechanism: "property-accessor", All: []string{"property is not callable as a top-level function"}, Not: nil, Pattern: `^property is not callable as a top-level function$`},
	{Mechanism: "property-accessor", All: []string{"subscript is unsupported"}, Not: nil, Pattern: `^subscript is unsupported$`},

	{Mechanism: "receiver-shape", All: []string{"generic receiver parent"}, Not: nil, Pattern: `^generic receiver parent$`},
	{Mechanism: "receiver-shape", All: []string{"receiver method is ambiguous"}, Not: nil, Pattern: `^receiver method is ambiguous or unsupported$`},
	{Mechanism: "receiver-shape", All: []string{"is not a resilient struct"}, Not: nil, Pattern: `^((receiver parent|nested receiver [^;\n]+) is not a resilient struct|async result type "[^"\n]+" is not a resilient struct; only the indirect result of one is measured)$`},
	{Mechanism: "receiver-shape", All: []string{"frozen receiver"}, Not: nil, Pattern: `^frozen receiver$`},
	{Mechanism: "receiver-shape", All: []string{"receiver parent has inheritance"}, Not: nil, Pattern: `^receiver parent has inheritance or conformance$`},
	{Mechanism: "receiver-shape", All: []string{"receiver parent has no usable initializer"}, Not: nil, Pattern: `^receiver parent has no usable initializer$`},
	{Mechanism: "receiver-shape", All: []string{"initializer is ambiguous or unsupported"}, Not: nil, Pattern: `^initializer is ambiguous or unsupported$`},
	{Mechanism: "receiver-shape", All: []string{"receiver method with an inout parameter"}, Not: nil, Pattern: `^receiver method with an inout parameter; the receiver wrapper takes values, not caller storage$`},
	{Mechanism: "receiver-shape", All: []string{"mutating-self:"}, Not: nil, Pattern: `^mutating\-self: mutating method; self is inout and its storage is unmeasured$`},
	{Mechanism: "receiver-shape", All: []string{"metatype-self:"}, Not: nil, Pattern: `^metatype-self: (static method; self is type metadata, which is not obtained|class var of final class [^;\n]+; it cannot be overridden, so it exports a concrete getter and no thunk, but whether its self register is read was not measured and only static is|static property of generic type [^;\n]+; a generic type's metadata is a hidden argument rather than the self register, and it is not supplied|static property of non-final class [^;\n]+; the self register is measured for a non-generic struct and for a non-generic final class, and an overridable type's static member is not measured|static property of actor [^;\n]+; the self register is measured for a non-generic struct, a non-generic enum and a non-generic final class, and a actor is none of them|static property of protocol [^;\n]+; the self register is measured for a non-generic struct, a non-generic enum and a non-generic final class, and a protocol is none of them|static property of type of unread kind [^;\n]+; the self register is measured for a non-generic struct, a non-generic enum and a non-generic final class, and a type of unread kind is none of them)$`},
	{Mechanism: "receiver-shape", All: []string{"no receiver wrapper is built for that type"}, Not: nil, Pattern: `^member of extension [^;\n]+; no receiver wrapper is built for that type$`},
	{Mechanism: "receiver-shape", All: []string{"is ambiguous or unsupported"}, Not: []string{"receiver method is ambiguous", "initializer is ambiguous or unsupported"}, Pattern: `^method of extension [^;\n]+ is ambiguous or unsupported$`},
	{Mechanism: "receiver-shape", All: []string{"metatype dispatch is unmeasured"}, Not: nil, Pattern: `^non\-final class function; metatype dispatch is unmeasured$`},
	{Mechanism: "receiver-shape", All: []string{"dispatch thunk relays x21"}, Not: nil, Pattern: `^throwing method of a non\-final class; whether the dispatch thunk relays x21 is unmeasured$`},
	{Mechanism: "receiver-shape", All: []string{"class-dispatch:"}, Not: nil, Pattern: `^class-dispatch: class var [^;\n]+; an overridable type member exports a dispatch thunk that selects its override out of the self register, and no concrete getter$`},
	{Mechanism: "receiver-shape", All: []string{"selected receiver symbol unavailable"}, Not: nil, Pattern: `^selected receiver symbol unavailable$`},
	{Mechanism: "receiver-shape", All: []string{"initializer constructor name collision:"}, Not: nil, Pattern: `^initializer constructor name collision: New[\pL_][\pL\pN_]*With[\pL\pN_]+$`},

	{Mechanism: "argument-provenance", All: []string{"cannot be constructed; its initializer is not bound"}, Not: nil, Pattern: `^(parameter [0-9]+ type [^;\n]+ )?cannot be constructed; its initializer is not bound$`},
	{Mechanism: "argument-provenance", All: []string{"has no matching readable integer property"}, Not: nil, Pattern: `^(parameter [0-9]+ type [^;\n]+: )?initializer parameter "[^"\n]*" has no matching readable integer property$`},
	{Mechanism: "argument-provenance", All: []string{"and this module declares nothing that returns one"}, Not: nil, Pattern: `^parameter [0-9]+ has type "[^"\n]+" and this module declares nothing that returns one; a container is a value only Swift can build$`},

	{Mechanism: "go-naming", All: []string{"name is not spellable as a Go identifier"}, Not: nil, Pattern: `^name is not spellable as a Go identifier$`},
	{Mechanism: "go-naming", All: []string{"does not distinguish the"}, Not: nil, Pattern: `^Go name [\pL_][\pL\pN_]* does not distinguish the [0-9]+ declarations of [^;\n]+ on receiver [^;\n]+; they differ in parameter types, which the label-suffix scheme does not spell$`},
	{Mechanism: "go-naming", All: []string{"is already bound"}, Not: nil, Pattern: `^Go name [\pL_][\pL\pN_]* is already bound; an overload set needs a naming scheme this does not have$`},
	{Mechanism: "go-naming", All: []string{"is already declared on receiver"}, Not: nil, Pattern: `^Go name [\pL_][\pL\pN_]* is already declared on receiver [^;\n]+; the method cannot be named without shadowing it$`},

	{Mechanism: "closure-callback", All: []string{"callback-swift:"}, Not: nil, Pattern: `^callback-swift: (function-type parameter; a Swift closure is a function pointer and a context, and no reverse trampoline exists|escaping function-type parameter; the callee retains the context, which must be a reference-counted heap box)$`},
	{Mechanism: "closure-callback", All: []string{"closure-return:"}, Not: nil, Pattern: `^closure\-return: returns a function; Go cannot invoke it and its lifetime is unstated$`},
	{Mechanism: "closure-callback", All: []string{"escaping closure of an unmeasured shape"}, Not: nil, Pattern: `^(parameter [0-9]+ has type "[^"\n]+": )?escaping closure of an unmeasured shape; C2c measures \(\) -> Int and \(Int\) -> Int$`},

	{Mechanism: "objc-entry", All: []string{"objc selector:"}, Not: nil, Pattern: `^(objc selector: generic class receiver is unmeasured|objc selector: a throwing or async message is unmeasured — an NSError out\-parameter and a completion block are both unbuilt|objc selector: inout parameter is unmeasured|objc selector: only Swift\.Int arguments are measured; a float, a struct and an object argument are each a different register class|objc selector: only a Swift\.Int result is measured; an indirect return uses objc_msgSend_stret|objc selector: tuple result is unmeasured|objc selector: a void message has nothing to compare against Swift|objc selector: the enclosing class name was not read|objc selector: the declaration's mangling module was not read|objc selector: [0-9]+ arguments; the receiver and the selector take two registers and a stack argument is unmeasured|objc selector: objc selector: empty base name|objc selector: objc selector [^;\n]+: an unlabeled parameter after the first is unmeasured)$`},
	{Mechanism: "objc-entry", All: []string{"objc-entry:"}, Not: nil, Pattern: `^objc\-entry: @objc declaration; the ObjC entry is a local symbol reached by selector, with self in x0$`},

	{Mechanism: "inout-storage", All: []string{"unsupported-shape: inout parameter"}, Not: nil, Pattern: `^unsupported-shape: inout parameter of type [^;\n]+; only a whole-word integer pointee's storage is measured$`},

	{Mechanism: "symbol-resolution", All: []string{"does not resolve: resolve"}, Not: nil, Pattern: `^(symbol|metadata accessor|protocol descriptor|async function pointer) \$[^ \n]+ does not resolve: resolve \$[^ :\n]+: dlsym \$[^ :\n]+: dlsym\(0x[0-9a-fA-F]+, \$[^ )\n]+\): symbol not found$`},
	{Mechanism: "symbol-resolution", All: []string{"metadata accessor is unavailable"}, Not: nil, Pattern: `^result type [^;\n]+ is resilient but its metadata accessor is unavailable$`},

	{Mechanism: "mangling", All: []string{"cannot be mangled:"}, Not: nil, Pattern: `^cannot be mangled: (mangle accessor [^:\n]+: type|mangle func [^:\n]+: (receiver|result)): type "[^"\n]+" needs a nominal kind$`},

	{Mechanism: "oracle-witness", All: []string{"for a differential"}, Not: nil, Pattern: `^(parameter [0-9]+ type [^;\n]+: )?bound initializer has no values for a differential$`},
	{Mechanism: "oracle-witness", All: []string{"there is no result to compare against"}, Not: nil, Pattern: `^(async call )?returns Void; there is no result to compare against Swift$`},

	{Mechanism: "type-lowering", All: []string{"unsupported-type:"}, Not: nil, Pattern: `^unsupported-type: (vector (argument|result) [^;\n]+ has no measured register lowering; only SIMD4<Float> is measured|float or vector (argument|result) beyond scalar Double and Float is unmeasured)$`},
	{Mechanism: "type-lowering", All: []string{"has no measured Go lowering"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?(type "[^"\n]+"|tuple of [0-9]+ elements) has no measured Go lowering$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"is an erasing box"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?[^;\n]+ is an erasing box: a frozen struct whose one stored property is the class reference [^;\n]+, so the value is returned directly in one register at \+1 and nothing here runs the release it owes$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"has no measured element layout"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?array of [^;\n]+ has no measured element layout; Int, Int64, Double and Float are what is measured$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"has no measured tag placement"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?optional of [^;\n]+ has no measured tag placement; a spare-bit payload \(Bool or a no-payload enum\) and a one-word payload \(Int, Int64, UInt64 or a one-word frozen struct\) are what is measured$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"its element stride is not part of its ABI"}, Not: nil, Pattern: `^unmeasured: (variadic of [^;\n]+, which Swift passes as an Array: )?array of the nominal [\pL_][\pL\pN_]*\.[\pL_][\pL\pN_]*: its element stride is not part of its ABI( result)?$`},
	{Mechanism: "type-lowering", All: []string{"is not one swifthashed can build"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?type "[^"\n]+" is not one swifthashed can build$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"is a hashed collection"}, Not: nil, Pattern: `^result type [^;\n]+ is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed$`},
	{Mechanism: "type-lowering", All: []string{"is not frozen; its cases are not part of its ABI"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?enum [^;\n]+ is not frozen; its cases are not part of its ABI$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"a refined protocol's own constraints are"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?protocol [^;\n]+ refines [^;\n]+; a refined protocol's own constraints are not read here, so neither the container's shape nor how many witness tables it carries is known$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"nothing here reads a refined protocol"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?protocol [^;\n]+ refines [^;\n]+; nothing here reads a refined protocol's own requirements, so the conformance the underlying type carries is not known$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"has associated type"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?protocol [^;\n]+ has associated type [^;\n]+; (the container is the same size and nothing here derives the associated type, which needs the associated-type walk|the underlying type is in the descriptor and its associated type is not, which needs the associated-type walk)$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"whose protocol declarations this interface does not print"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?protocol [^;\n]+ is declared in module [^;\n]+, whose protocol declarations this interface does not print$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"does not name a module-qualified protocol"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?existential [^;\n]+ does not name a module-qualified protocol$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"which Swift passes as an Array"}, Not: nil, Pattern: `^unmeasured: variadic of [^;\n]+, which Swift passes as an Array: (Array of String parameter|Array of Array parameter|Array parameter|Array of (Swift\.)?(UInt|Int8|UInt8|Int16|UInt16|Int32|UInt32|UInt64|Bool) parameter; the measured elements are Int, Int64, Double and Float|array of the nominal [\pL_][\pL\pN_]*\.[\pL_][\pL\pN_]*: its element stride is not part of its ABI)( result)?$`},
	{Mechanism: "type-lowering", All: []string{"unmeasured: String parameter"}, Not: nil, Pattern: `^unmeasured: String parameter( result)?$`},
	{Mechanism: "type-lowering", All: []string{"unmeasured: Array parameter"}, Not: nil, Pattern: `^unmeasured: Array parameter( result)?$`},
	{Mechanism: "type-lowering", All: []string{"unmeasured: Array of String parameter"}, Not: nil, Pattern: `^unmeasured: Array of String parameter( result)?$`},
	{Mechanism: "type-lowering", All: []string{"each element carries its own storage and ownership"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?array of String: each element carries its own storage and ownership, which is unmeasured inside a buffer$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"is all floating-point"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?frozen struct [^;\n]+ is all floating-point; as a parameter it would travel in the d registers, which is unmeasured \(only its return in d0 and d1 is measured\)$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"an all-floating-point struct is measured only at two words"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?frozen struct [^;\n]+ is [0-9]+ floating-point words; an all-floating-point struct is measured only at two words, returned in d0 and d1$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"packs field rawValue into part of a word"}, Not: nil, Pattern: `^((parameter [0-9]+ has type|result type) "[^"\n]+": )?frozen struct [^;\n]+ packs field rawValue into part of a word, which is unmeasured$`, ShapeContext: true},
	{Mechanism: "type-lowering", All: []string{"unsupported-shape: unreadable parameter type"}, Not: nil, Pattern: `^unsupported-shape: unreadable parameter type$`},
	{Mechanism: "type-lowering", All: []string{"key-path:"}, Not: nil, Pattern: `^key-path: (erased key path (parameter|result); the root and value types are not in the type|reference-writable key path (parameter|result); the class-root setter is unmeasured|key path (parameter|result); the value is a runtime-built class instance no binding constructs)$`},

	// The clauses introduced after the v1 lineage was frozen. They are
	// appended rather than filed beside their kin because every rule above
	// is addressed by index from classifier-controls-v1.json, so an
	// insertion would renumber the rules below it and point a control at a
	// predicate it was not written for. Their own controls are in
	// classifier-census-hygiene-v1.json,
	// classifier-failable-initializer-v1.json and
	// classifier-extension-initializer-v1.json.
	{Mechanism: "noreturn-result", All: []string{"noreturn result:"}, Not: nil, Pattern: `^noreturn result: a Never-typed getter does not return; no call plan can read a result$`},
	{Mechanism: "failable-initializer", All: []string{"failable-initializer:"}, Not: nil, Pattern: `^failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering$`},
	{Mechanism: "receiver-shape", All: []string{"a receiver constructor's arguments are"}, Not: nil, Pattern: `^initializer of extension [^;\n]+; a receiver constructor's arguments are the scalars, Bool, String and Optionals of those, and this parameter list is not$`},

	// The three clauses the property path had been producing all along and
	// the census never saw. [swiftgen.Generator.Generate] reported
	// [swiftinterface.Classify]'s default for every non-static var no
	// receiver accepted, so the answer the property path derived was
	// discarded before it reached a ledger. Each clause gets its own
	// anchored rule rather than a widened alternation on the bare
	// "unsupported property type" grammar above, which is anchored on the
	// bare spelling on purpose. Controls: classifier-refusal-labels-v1.json.
	{Mechanism: "property-accessor", All: []string{"the accessor mangler carries one module"}, Not: nil, Pattern: `^` + ownedOrBare + `property of an extension; the accessor mangler carries one module$`},
	{Mechanism: "property-accessor", All: []string{"a get-only description or debugDescription String getter is measured on one"}, Not: nil, Pattern: `^` + ownedOrBare + `property of a local extension; only a get-only description or debugDescription String getter is measured on one$`},
	{Mechanism: "property-accessor", All: []string{"unsupported property type "}, Not: nil, Pattern: `^` + ownedOrBare + `unsupported property type [^;\n]+(; no owned value is emitted for it| on a class receiver)?$`},

	// The rest of [swiftgen.Generator.propertyBindingRefusal]'s answers.
	// The three rules above were written for the three clauses this SDK
	// happens to produce, which is not the same set as the ones the
	// function can return: every sentence below is reachable from live
	// code and none of them was classified. Two routes carry them.
	// [swiftgen.Generator.derivedPropertyRefusal] passes the answer
	// through bare, and [swiftgen.Generator.ownedValueRefusal] prefixes
	// it, so each rule accepts the clause either way rather than being
	// duplicated per route.
	//
	// Pinning the clauses one SDK prints would leave the census
	// UNCLASSIFIED on another host, which is a sample reporting itself as
	// a census. TestPropertyRefusalClausesAreClassified reads the return
	// sites out of the source and fails when one grows a sentence no rule
	// here answers for. Controls: classifier-property-refusal-v1.json.
	{Mechanism: "property-accessor", All: []string{"not an instance property with one result"}, Not: nil, Pattern: `^` + ownedOrBare + `not an instance property with one result$`},
	{Mechanism: "property-accessor", All: []string{"the extended type's module is unread"}, Not: nil, Pattern: `^` + ownedOrBare + `property of an unresolved extension; the extended type's module is unread$`},
	{Mechanism: "property-accessor", All: []string{"no mangling module for the parent type"}, Not: nil, Pattern: `^` + ownedOrBare + `no mangling module for the parent type$`},
	{Mechanism: "property-accessor", All: []string{"coroutine or addressor accessor "}, Not: nil, Pattern: `^` + ownedOrBare + `coroutine or addressor accessor (_read|_modify|unsafeAddress|unsafeMutableAddress)$`},
	{Mechanism: "property-accessor", All: []string{" property is unmeasured"}, Not: []string{"propertyBinding refuses the pair"}, Pattern: `^` + ownedOrBare + `a setter on a [A-Za-z_][A-Za-z_0-9]* property is unmeasured$`},
	{Mechanism: "property-accessor", All: []string{"no getter accessor"}, Not: nil, Pattern: `^` + ownedOrBare + `no getter accessor$`},
	{Mechanism: "property-accessor", All: []string{" mangler: "}, Not: nil, Pattern: `^` + ownedOrBare + `(getter|setter) mangler: .+$`},
	{Mechanism: "property-accessor", All: []string{" did not probe: "}, Not: nil, Pattern: `^` + ownedOrBare + `(getter|setter) symbol [^ \n]+ did not probe: .+$`},
	{Mechanism: "property-accessor", All: []string{"only a getter is measured"}, Not: nil, Pattern: `^` + ownedOrBare + `resilient struct property with accessor [A-Za-z_][A-Za-z_0-9]*; only a getter is measured$`},
	{Mechanism: "property-accessor", All: []string{"resilient struct stored var; its setter is unmeasured"}, Not: nil, Pattern: `^` + ownedOrBare + `resilient struct stored var; its setter is unmeasured$`},

	// The two [swiftgen.Generator.ownedValueRefusal] composes itself. They
	// exist only on the owned-value route, so they carry no bare form.
	{Mechanism: "property-accessor", All: []string{"an owned value carries no value-chain property"}, Not: nil, Pattern: `^owned value property: result [^;\n]+ is a resilient struct; an owned value carries no value-chain property$`},
	{Mechanism: "property-accessor", All: []string{"is already bound by another property"}, Not: nil, Pattern: `^owned value property: Go name [A-Za-z_][A-Za-z_0-9]* is already bound by another property$`},

	// format(_:) of URL.FormatStyle is verified on URLs the differential
	// builds with URL(string:), so the binding is refused when that
	// constructor or its sample rows are missing: a format with nothing to
	// format has no oracle. Control: TestRefusalSupplementalControls.
	{Mechanism: "oracle-witness", All: []string{"format(_:) of URL.FormatStyle is verified on"}, Not: nil, Pattern: `^format\(_:\) of URL\.FormatStyle is verified on (URLs built by [^;\n]+, which is not admitted|the verify-sample string rows of [^;\n]+, and there are none)$`},

	// A component builder of URL.FormatStyle answers a style no row can
	// read except through format(_:), so the builder is refused by name
	// whenever format(_:) is. Control: TestRefusalSupplementalControls.
	{Mechanism: "oracle-witness", All: []string{"of URL.FormatStyle is verified through format(_:)"}, Not: nil, Pattern: `^(scheme|user|password|host|port|path|query|fragment)\(_:\) of URL\.FormatStyle is verified through format\(_:\), which is not bound$`},

	// The clauses the receiver pass records when it turns a member down.
	// Until 2026-09-24 the refusal path discarded them and printed a default
	// -- "initializer is ambiguous or unsupported", "receiver method is
	// ambiguous or unsupported", "method of extension X is ambiguous or
	// unsupported" or the mutating-self verdict -- so the census never saw
	// them; the rules for those defaults stay, because a member with no
	// recorded cause still gets one. Every clause below was measured in the
	// live census the day it was added; accepted identities were
	// byte-identical before and after. Controls:
	// TestRefusalSupplementalControls.
	{Mechanism: "type-lowering", All: []string{"\": parameter type "}, Not: nil, Pattern: `^parameter [0-9]+ has type "[^"\n]+": parameter type ((Array|function|tuple|existential|generic nominal|floating point)( \(Optional\))?|Optional nominal|Optional of [^;\n]+|nominal [^;\n]+)$`},
	{Mechanism: "type-lowering", All: []string{"\": narrow scalar parameter "}, Not: nil, Pattern: `^parameter [0-9]+ has type "[^"\n]+": narrow scalar parameter (u?int(8|16|32)?|uint64)$`},
	{Mechanism: "type-lowering", All: []string{"has no receiver-method Go lowering"}, Not: nil, Pattern: `^result type "[^"\n]+" has no receiver-method Go lowering$`},
	{Mechanism: "type-lowering", All: []string{"method answers more than one result"}, Not: nil, Pattern: `^method answers more than one result$`},
	{Mechanism: "type-lowering", All: []string{"no value-chain lowering"}, Not: nil, Pattern: `^value chain: parameter [0-9]+ has type "[^"\n]+": no value-chain lowering$`},
	{Mechanism: "receiver-shape", All: []string{"receiver "}, Not: nil, Pattern: `^receiver [\pL_][\pL\pN_.]* (has no initializer the wrapper can construct its storage with|has no initializer whose parameters and symbol the wrapper can call|has no initializer with a unique Go name|binds no member, so no wrapper is built)$`},
	{Mechanism: "receiver-shape", All: []string{"is measured"}, Not: nil, Pattern: `^(mutating method that answers a value; only a Void mutation is measured|value chain: extension member; only a member of the type's own body, or the query-item append, is measured)$`},
	{Mechanism: "symbol-resolution", All: []string{"does not resolve"}, Not: nil, Pattern: `^(receiver [\pL_][\pL\pN_.]*; its metadata accessor is not mangled or does not resolve|initializer symbol does not resolve in the image)$`},
	{Mechanism: "oracle-witness", All: []string{"the readback is measured for the plain convention only"}, Not: nil, Pattern: `^Void method that throws, suspends or mutates; the readback is measured for the plain convention only$`},
}

// ownedOrBare is the optional prefix [swiftgen.Generator.ownedValueRefusal]
// puts on an answer it got from [swiftgen.Generator.propertyBindingRefusal].
// The same clause reaches this table with it and without it depending on
// which path refused the declaration, and the clause is the fact; the prefix
// only says who asked.
const ownedOrBare = `(owned value property: )?`

// Rule patterns compile once. An invalid grammar disables classification and
// is reported by the rule validation test; it never becomes a wildcard.
var rulePatternError = compileRulePatterns()

func compileRulePatterns() error {
	for i := range rules {
		if rules[i].Pattern == "" {
			continue
		}
		pattern, err := regexp.Compile(rules[i].Pattern)
		if err != nil {
			return fmt.Errorf("rule %d pattern: %w", i+1, err)
		}
		rules[i].pattern = pattern
	}
	return nil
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
	if r.ShapeContext {
		var ok bool
		reason, ok = unwrapShapeContext(reason)
		if !ok {
			return false
		}
	}
	if r.Pattern != "" && (r.pattern == nil || !r.pattern.MatchString(reason)) {
		return false
	}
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
	if rulePatternError != nil {
		return Mechanism{}, false
	}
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
