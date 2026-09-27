//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

type initializerCensusWant struct {
	module, framework, version, library, positive string
	total, accepted, refused, population          int
	blockers                                      map[string]int
}

// TestInitializerCensus lifts bind's declaration-kind gate for the
// initializers that gate is the sole blocker of, and measures what refuses
// them next. The sole result is zero in all three modules: no initializer is
// waiting only on its kind.
//
// The population is selected structurally -- an initializer whose verdict does
// not itself block -- because selecting it by refusal reason does not survive a
// relabel. It used to match the blanket string "not a function; only functions
// are bound", and the Phase 1 gate repair emptied it: that string no longer
// reaches an initializer. A test that identifies its population by a message
// breaks whenever the message improves, so the message is no longer what
// identifies it.
//
// Populations and blockers below are read off this test's own run at the
// repair, not carried forward. Two things changed at once and both are
// measured, not inferred:
//
//   - The population fell (CryptoKit 22 -> 15, Foundation 440 -> 135, SwiftUI
//     1031 -> 257). The old set was every initializer that fell through to the
//     top-level gate, including ones a blocking verdict would have refused
//     anyway. The new set is only those the kind gate alone refuses, which is
//     what a sole-cause counterfactual asks for.
//   - The blockers are now the refusal reasons the lifted run actually
//     produced, rather than the extension-resolution field. Under the new
//     selector that field is tautological -- every member of the population has
//     a non-blocking verdict by construction, so it could only report the
//     verdict back. The reasons below name the receiver path instead, which is
//     what really refuses them.
//
// SwiftUI's 257 is the same number TestTopLevelCallableKindSoleCounterfactual
// reaches for KindInit through a different generator and a different selector,
// and its "generic receiver parent": 50 and the three extension-wrapper rows
// close against that test's families with no residue.
func TestInitializerCensus(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	tests := []initializerCensusWant{
		{
			module: "CryptoKit", framework: "CryptoKit", version: "A",
			library:  "/System/Library/Frameworks/CryptoKit.framework/CryptoKit",
			positive: "$s9CryptoKit12SymmetricKeyV8bitCountSivg",
			// On its own branch the throwing-initializer slice
			// (docs/specs/abi-edge-throwing-init-2026-09-02.md) moved
			// accepted 71 -> 89 and population 9 -> 22. Measured on the
			// integration branch: 81 -> 107 and 9 -> 18, because the
			// symbol-resolution and value-chain slices already sitting
			// here bind four of the throwing initializers the slice alone
			// left in this population.
			// 107 -> 115: K8 bound the eight Digest description getters
			// (docs/specs/owned-value-props-2026-09-03.md).
			// 115 -> 123: 469989c routes owned-value hashValue getters into
			// TestHashIntoDifferential instead of refusing them; baa48a5
			// landed it on main. The eight are the hashValue getter of each
			// of the same eight init-less Digest structs whose description
			// getter K8 bound, named in c265c39. The population and the
			// blocker map are unchanged: no initializer moved.
			// "receiver method is ambiguous or unsupported" 14 -> 0 and
			// "name is not spellable as a Go identifier" 0 -> 14: the
			// refusal path now reports the cause the receiver pass
			// recorded. The kind lift turns each initializer into a
			// method named init, which Go cannot spell. A relabel; no
			// row changed state.
			total: 617, accepted: 123, refused: 494, population: 18,
			blockers: map[string]int{
				"generic receiver parent": 1,
				"protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol": 3,
				"name is not spellable as a Go identifier": 14,
			},
		},
		{
			module: "Foundation", framework: "Foundation", version: "C",
			library:  "/System/Library/Frameworks/Foundation.framework/Foundation",
			positive: "$s10Foundation3URLV15fileURLWithPathACSSh_tcfC",
			// accepted 405 -> 407 when throwing struct methods were
			// admitted (docs/specs/abi-edge-throwing-receiver-2026-09-02.md):
			// URL.checkResourceIsReachable and
			// URL.checkPromisedItemIsReachable, both () throws -> Bool.
			// 467 -> 469 on the integration branch (owned-value getters
			// and the Int?/String?/Float lowerings land alongside).
			// 530 -> 531 and 104 -> 186 with the throwing-initializer
			// slice (docs/specs/abi-edge-throwing-init-2026-09-02.md): the
			// `init(...) throws` declarations were refused for the throw
			// before their kind was reached and now join this population,
			// where the receiver route refuses all but one of them.
			// 531 -> 583 with the Bool? property lowering
			// (docs/specs/optbool-prop-2026-09-03.md): the 52
			// `{ get }` Bool? vars of URLResourceValues, refused as
			// "unsupported property type", are now bound; the
			// population is unchanged because no initializer moved.
			// 583 -> 587: K8 bound four getters on init-less structs held as
			// owned values: IndexSet.Index.description, PredicateError.debugDescription,
			// TimeZone.identifier and Calendar.RecurrenceRule.End.occurrences
			// (docs/specs/owned-value-props-2026-09-03.md).
			// 587 -> 598: hasher-inout (docs/specs/hasher-inout-2026-09-03.md)
			// bound hash(into:) on eleven bound Foundation receivers:
			// AffineTransform, CharacterSet, Date, DateInterval, IndexPath,
			// IndexSet, Locale, PersonNameComponents, URL, URLComponents
			// and UUID; the population is unchanged.
			// 598 -> 599 with the receiver-member-widen slice
			// (docs/specs/receiver-member-widen-2026-09-03.md):
			// URL.stopAccessingSecurityScopedResource, a Void method
			// of a receiver with witness properties, is bound. The
			// population is unchanged: no Foundation initializer takes
			// a Float or an Int? with otherwise-supported parameters.
			// 6645/599/6046 -> 6690/604/6086. Two causes, neither repinned by
			// its author. b3c9e6e (refuse declarations of non-client-visible
			// parents) drops accepted by 5. afcb37f (parse attributed
			// subscripts) widens the scan by 45 declarations, 10 of which are
			// accepted and 35 refused. Net accepted +5. The population and the
			// blocker map are unchanged: no initializer moved.
			// 604 -> 608: the same hashValue routing (469989c, landed by
			// baa48a5) admits four Foundation getters --
			// AttributedString.AttributeInvalidationCondition.hashValue,
			// PredicateError.hashValue, TermOfAddress.hashValue and
			// TimeZone.hashValue -- each refused at 370eaf5 as an owned value
			// property whose hash is seeded per process. None is lost. The
			// population and the blocker map are unchanged.
			// 6690/608/6082 -> 6799/608/6191: failable initializer visibility
			// makes 109 Foundation init? declarations visible, all of which
			// refuse. Accepted unchanged at 608; population unchanged at 186.
			// 608/6191 -> 614/6185: the value chain admits a String
			// parameter, measured on URL.appendingPathComponent(_:),
			// which binds the six path-composition members of
			// Foundation.URL -- appendPathComponent(_:),
			// appendPathComponent(_:isDirectory:), appendPathExtension(_:)
			// and the three appending* answers. Population unchanged at
			// 186: none of the six is an initializer.
			// 614/6185 -> 615/6184: the property lowering admits
			// [Swift.String] as a RESULT, measured on
			// Foundation.URL.pathComponents, which is the one member it
			// binds. RecoverableError.recoveryOptions is [Swift.String]
			// too and stays refused, its reason moving from "unsupported
			// property type" to the accessor it does not export.
			// Population unchanged at 186: a var is not an initializer.
			//
			// 615/6184 -> 617/6182: the owned-value property getter
			// admits Foundation.Data answered in two integer result
			// registers, which binds URL.dataRepresentation and
			// CharacterSet.bitmapRepresentation -- the two members of
			// this interface whose type is Foundation.Data and whose
			// parent is a value-chain receiver. Population still 186:
			// neither is an initializer.
			//
			// 6799/617/6182 -> 6736/617/6119: the declaration scan no
			// longer reads a declaration out of an attribute's quoted
			// prose. All 63 removals are refusals -- accepted is
			// unchanged at 617, which is the invariant that says no real
			// API was deleted -- and 20 of them are the phantom
			// Foundation.URL.init(filePath: directoryHint:relativeTo:)
			// that the four deprecated fileURLWithPath initializers'
			// @available messages manufactured, five per initializer.
			// Population 186 -> 166 and "receiver method is ambiguous or
			// unsupported" 139 -> 119 are that same 20; every other
			// blocker is unchanged. The two axes are independent: the
			// rows above convert refusals to acceptances, this one
			// deletes rows that were never declarations.
			//
			// 617/6119 -> 621/6115: the property lowering admits
			// Swift.Int64? and Swift.UInt64? as a RESULT, on the
			// measurement that MemoryLayout puts Int64?, Int? and UInt64?
			// at the same size 9, stride 16 and align 8, with the tag
			// byte at +8 reading 1 for .none. Four
			// Foundation.URLResourceValues properties bind:
			// fileContentIdentifier and the two
			// volumeAvailableCapacityFor*Usage answers are Int64?, and
			// fileIdentifier is UInt64?.
			//
			// The fourth took a second measurement to reach, and the
			// first reading of it was wrong. It refused as "property
			// accessor is unresolved or unsupported", which reads as a
			// missing symbol; the framework's own export table lists
			// $s10Foundation17URLResourceValuesV14fileIdentifiers6UInt64VSgvg,
			// so the symbol was there and swiftgo could not spell it:
			// Swift.UInt64 was an unmeasured stdlib type in swiftmangle.
			// Adding it moves exactly one declaration in this module,
			// which is the measurement that says the widened mangling
			// admits nothing else by accident.
			//
			// Optional base arguments remove two initializer-only refusals.
			// Six Bool? properties and URL.setResourceValues add seven rows.
			//
			// Admitting an Array of String as a RESULT adds seven more:
			// Locale.preferredLanguages and the six static extension
			// getters beside it. None is an initializer, so the
			// population below is unchanged and only the totals move.
			// 740/5996 -> 742/5994: Foundation.ext:TimeZone.description and
			// .debugDescription, whose getters this generator already
			// emitted on the owned TimeZone value and whose refusals
			// were an accounting miss in acceptOwnedValueProperties.
			// See docs/specs/receiver-construction-root-causes-2026-09-15.md.
			// 742/5994 -> 767/5969: the owned-value getter path reads a
			// group whose initializers the receiver path refused, not only
			// an init-less one, so 25 Foundation getters that stopped at
			// the accessor now bind. The delta is entirely KindVar; no
			// initializer moved, and population is unchanged at 169.
			// 767/5969 -> 782/5954: hashIntoMethodBinding now supplies
			// TypeKinds, so hash(into:) on a NESTED nominal mangles
			// instead of being dropped by the err != nil arm of its own
			// Probe guard. All 15 are Foundation nested types --
			// Locale.Collation, URL.Template.VariableName and so on.
			// Measured independently by an all-framework symbol dump
			// that gained the same 15 Foundation rows, and no already-
			// accepted symbol changed. No initializer moved; population
			// is unchanged at 169. See
			// docs/specs/receiverpath-typekinds-2026-09-21.md.
			// 782/5954 -> 785/5951, population 169 -> 168: URL.FormatStyle's
			// init(scheme:user:password:host:port:path:query:fragment:)
			// binds, its eight option parameters admitted by
			// receiverOwnedOptionParam, and brings hash(into:)
			// and hashValue with it. The initializer is the one row that
			// leaves the population, from "receiver method is ambiguous or
			// unsupported" (122 -> 121); no other blocker moved.
			// 785/5951 -> 788/5948: URL.FormatStyle.parseStrategy, the
			// URL.ParseStrategy.hashValue getter it brings, and
			// URL.ParseStrategy.parse(_:). None is an initializer, and the
			// population and every blocker are unchanged.
			// 788/5948 -> 796/5940: URL.ParseStrategy's eight component
			// builders, scheme(_:) through fragment(_:). None is an
			// initializer; the memberwise init stays refused, and the
			// population and every blocker are unchanged.
			// "receiver method is ambiguous or unsupported" 121, "method of
			// extension URL ..." 2 and "method of extension
			// AttributeContainer ..." 1 -> "name is not spellable as a Go
			// identifier" 124: the same relabel as CryptoKit above.
			// 796/5940 -> 803/5933: the url-family.json repin's seven.
			// Six are not initializers: URL.FormatStyle.Component.rawValue,
			// displayWhen/omitWhen on ComponentDisplayOption and on
			// HostDisplayOption, and URL.promisedItemResourceValues(forKeys:).
			// The seventh, URL.init(filePath:directoryHint:relativeTo:),
			// was in this population, so it leaves it: 168 -> 167 and
			// "name is not spellable as a Go identifier" 124 -> 123. No
			// other blocker moved.
			// 803/5933 -> 805/5931: overload naming (overloadName) binds
			// URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains
			// (_:includeMultiLevelSubdomains:when:matches:) and
			// Locale.identifier(fromComponents:), both static methods.
			total: 6736, accepted: 805, refused: 5931, population: 167,
			blockers: map[string]int{
				"frozen receiver":         3,
				"generic receiver parent": 15,
				"member of extension AttributedString; no receiver wrapper is built for that type":                             10,
				"protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol": 2,
				"name is not spellable as a Go identifier":                                                                     123,
				"receiver parent has inheritance or conformance":                                                               3,
				"receiver parent is not a resilient struct":                                                                    11,
			},
		},
		{
			module: "SwiftUI", framework: "SwiftUI", version: "A",
			library:  "/System/Library/Frameworks/SwiftUI.framework/SwiftUI",
			positive: "$s7SwiftUI19HorizontalAlignmentV6centerACvgZ",
			// population 255 -> 261 with the throwing-initializer slice
			// (docs/specs/abi-edge-throwing-init-2026-09-02.md); accepted
			// unchanged at 412, none of the six reached accepted.
			// Merging main-pi-session (naming unavailable receiver
			// members) moved 35 rows out of "ambiguous" into the two
			// "unavailable" reasons; population and accepted unchanged.
			// 412 -> 413: K8 bound SwiftUI.InterfaceOrientation.id.getter.
			// 413 -> 416: the Double? property lowering
			// (docs/specs/optfloat-prop-2026-09-03.md) bound the three
			// Double? getters of ProgressiveImmersionStyle; the
			// population is unchanged because no initializer moved.
			// 416 -> 417: hasher-inout bound SwiftUI.__DesignTimeSelectionIdentifier.hash(into:).
			// 6151/417/5734 -> 6162/403/5759. Two causes, neither repinned by
			// its author. b3c9e6e refuses sixteen declarations whose parent is
			// not client-visible, two of which already refused otherwise, so
			// accepted falls by 14; all sixteen are SPI. afcb37f widens the
			// scan by 11 attributed subscripts, all of which refuse. The
			// population and the blocker map are unchanged: no initializer
			// moved, and nothing client-visible was lost.
			// 403 -> 430: the same hashValue routing (469989c, landed by
			// baa48a5) admits twenty-seven SwiftUI hashValue getters, every
			// one of them refused at 370eaf5 on that reason and none lost.
			// Its author measured Foundation and SwiftUICore and named the
			// CryptoKit eight in c265c39; SwiftUI went unmeasured until this
			// repin, which generated SwiftUI at both commits and diffed the
			// accepted identities. The population and the blocker map are
			// unchanged: no initializer moved.
			// 6162/430/5732 -> 6170/430/5740: failable initializer visibility
			// makes 8 SwiftUI init? declarations visible, all of which
			// refuse. Accepted unchanged at 430; population unchanged at 261.
			// 430/5740 -> 431/5739: the same String-parameter admission
			// binds SwiftUI.TabViewCustomization.resetSectionOrder(for:).
			// Population unchanged at 261: it is not an initializer.
			// 6170/431/5739 -> 6052/431/5621: the same prose fix. All
			// 118 removals are refusals and accepted is unchanged at
			// 431. Population 261 -> 225 and "generic receiver parent"
			// 51 -> 15 are the same 36 phantoms; every other blocker is
			// unchanged.
			// 436/5616 -> 437/5615: SwiftUI.ext:DragDropPreviewsFormation.description,
			// an already-emitted owned value getter the refusal ledger
			// still listed. Same accounting fix as Foundation above.
			// "receiver method is ambiguous or unsupported" 158 -> "name is
			// not spellable as a Go identifier" 158: the same relabel.
			// 437/5615 -> 439/5613: AccessibilitySystemRotor.links(visited:)
			// and ButtonBorderShape.roundedRectangle(radius:) are accepted
			// by the overload-naming rule but have no differential case:
			// neither type has a public initializer, the same as the
			// property overloads that hold their names.
			total: 6052, accepted: 439, refused: 5613, population: 232,
			blockers: map[string]int{
				"frozen receiver":         13,
				"generic receiver parent": 18,
				"member of extension AttributedTextSelection; no receiver wrapper is built for that type":                      4,
				"member of extension DropProposal; no receiver wrapper is built for that type":                                 1,
				"protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol": 2,
				"name is not spellable as a Go identifier":                                                                     158,
				"receiver parent is not a resilient struct":                                                                    1,
				"unavailable: introduced in macOS 26.1; the target is macOS 26.0":                                              1,
				"unavailable: unavailable on macOS":                                                                            34,
			},
		},
	}

	// The symbol-resolution slice (docs/specs/symbol-resolution-2026-09-02.md)
	// lifted the members of nested-type extensions out of the extension
	// scope. On its own branch it moved Foundation accepted 405 -> 461 and
	// population 108 -> 105 ("receiver method is ambiguous or unsupported"
	// 86 -> 83), and CryptoKit's population 9 -> 11 (6 -> 8), SwiftUI
	// unchanged. Measured on the integration branch, where the value-chain,
	// type-lowering, static and throwing-init slices already sit: Foundation
	// 474 -> 530 and 107 -> 104 (85 -> 82), the same +56/-3; CryptoKit
	// population 7 -> 9 (4 -> 6), the same +2; SwiftUI accepted 410 -> 412
	// with its population and blockers unchanged, which the slice alone did
	// not show: the two are initializers whose lifted nominal also needed a
	// lowering that only the merged tree has.
	//
	// The three baselines above were re-derived, not observed, after the
	// initDeclAt restore made generic initializers visible to the parser.
	// Parsing each interface with the parser at ebbe131 and at HEAD:
	//
	//	CryptoKit    517 -> 617   init  55 ->  155   (+100)
	//	Foundation  6568 -> 6645   init 832 ->  909    (+77)
	//	SwiftUI     5609 -> 6151   init 1081 -> 1623   (+542)
	//
	// In every module the whole delta is initializers: no other declaration
	// kind moved, and accepted is unchanged at 59, 235 and 343. So the totals
	// account for themselves, which is what separates a re-derived census
	// from a number copied out of a failing run.
	//
	// SwiftUI's +542 reconciles with swiftui_first_blocker: 466 of them refuse
	// as "top-level kind is not a function" and the remaining 76 spread across
	// five other families, summing to 542 with no residue.
	//
	// Foundation gains the key "extension target is generic", which the frozen
	// map did not carry. It is not a new category: it is assigned at
	// swiftinterface.go:1565,1578,1704,1718 by commits 5c96e58, 27836c4 and
	// f10a2a7, all ancestors of the restore. A long-standing reason newly
	// populated by declarations that previously never reached the scan.
	population := 0
	for _, tt := range tests {
		t.Run(tt.module, func(t *testing.T) {
			got := runInitializerCensus(t, sdk, tt)
			population += got.population
			if got.baseline != [3]int{tt.total, tt.accepted, tt.refused} {
				t.Errorf("baseline total/accepted/refused = %v, want %v", got.baseline, [3]int{tt.total, tt.accepted, tt.refused})
			}
			if got.population != tt.population {
				t.Errorf("population = %d, want %d", got.population, tt.population)
			}
			if got.sole != 0 || got.lost != 0 || got.changed != 0 {
				t.Errorf("sole/lost/changed = %d/%d/%d, want 0/0/0", got.sole, got.lost, got.changed)
			}
			if !reflect.DeepEqual(got.blockers, tt.blockers) {
				t.Errorf("next blockers = %#v, want %#v", got.blockers, tt.blockers)
			}
		})
	}
	if population == 0 {
		t.Fatal("initializer census has an empty population")
	}
}

type initializerCensusResult struct {
	baseline                        [3]int
	population, sole, lost, changed int
	blockers                        map[string]int
}

func runInitializerCensus(t *testing.T, sdk string, want initializerCensusWant) initializerCensusResult {
	t.Helper()
	iface := filepath.Join(sdk, "System/Library/Frameworks", want.framework+".framework", "Versions", want.version, "Modules", want.module+".swiftmodule", "arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, want.module)
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = want.module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor(want.module, "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeImage(want.library)
	if err != nil {
		t.Fatal(err)
	}
	if err := probe(want.positive); err != nil {
		t.Fatalf("positive symbol control: %v", err)
	}
	if err := probe("$s999swiftgoFabricatedInitializerNegative"); err == nil {
		t.Fatal("fabricated negative symbol resolved")
	}
	g := Generator{
		Module: want.module, Library: want.library, Interface: iface,
		Header: parsed.Header, Require: &require, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, skipSoleMetrics: true,
	}
	base, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	target := make(map[int]bool)
	for _, refusal := range base.Refused {
		d := &parsed.Decls[refusal.Index]
		if d.Kind == swiftinterface.KindInit && !blockingVerdict(d.Verdict) {
			target[refusal.Index] = true
		}
	}
	t.Logf("MEASURED %s initializer-kind population = %d", want.module, len(target))
	if len(target) == 0 {
		t.Fatal("initializer kind counterfactual has an empty population")
	}

	alt := g
	alt.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
	for index := range target {
		alt.Decls[index].Kind = swiftinterface.KindFunc
	}
	after, err := alt.Generate()
	if err != nil {
		t.Fatal(err)
	}
	baseAccepted := make(map[int]AcceptedDeclaration, len(base.Accepted))
	for _, accepted := range base.Accepted {
		baseAccepted[accepted.Index] = accepted
	}
	afterAccepted := make(map[int]AcceptedDeclaration, len(after.Accepted))
	result := initializerCensusResult{
		baseline:   [3]int{len(parsed.Decls), len(base.Accepted), len(base.Refused)},
		population: len(target), blockers: make(map[string]int),
	}
	for _, accepted := range after.Accepted {
		afterAccepted[accepted.Index] = accepted
		before, ok := baseAccepted[accepted.Index]
		if !ok {
			if target[accepted.Index] {
				result.sole++
			}
			continue
		}
		if strings.Join(before.Symbols, "\x00") != strings.Join(accepted.Symbols, "\x00") {
			result.changed++
		}
	}
	for index := range baseAccepted {
		if _, ok := afterAccepted[index]; !ok {
			result.lost++
		}
	}
	accounted := result.sole
	for _, refusal := range after.Refused {
		if !target[refusal.Index] {
			continue
		}
		result.blockers[refusal.Reason]++
		accounted++
	}
	if accounted != len(target) {
		t.Fatalf("counterfactual accounted for %d of %d target declarations", accounted, len(target))
	}
	return result
}

func TestInitializerKindCounterfactualMoves(t *testing.T) {
	g := Generator{Module: "Metric", MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	positive := swiftinterface.Decl{
		Module: "Metric", ManglingModule: "Metric", Kind: swiftinterface.KindInit,
		Name: "positive", Verdict: swiftinterface.VerdictDirect, IsPublic: true,
		Results: []string{"Swift.Int"},
	}
	const initializerReason = "initializer is ambiguous or unsupported"
	if _, why := g.bind(&positive); why != initializerReason {
		t.Fatalf("null control reason = %q, want %q", why, initializerReason)
	}
	positive.Kind = swiftinterface.KindFunc
	if binding, why := g.bind(&positive); why != "" || binding.Symbol == "" {
		t.Fatalf("lifted positive control: binding=%+v reason=%q", binding, why)
	}

	negative := positive
	negative.Verdict = swiftinterface.VerdictUnsupportedShape
	negative.Reason = "secondary blocker"
	if _, why := g.bind(&negative); why != "unsupported-shape: secondary blocker" {
		t.Fatalf("secondary-blocker control reason = %q", why)
	}
}
