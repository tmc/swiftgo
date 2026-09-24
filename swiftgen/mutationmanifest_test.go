package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The mutation teeth are slow: each case regenerates the fixture package and
// runs a child go test over it, and run serially they outgrew the ten-minute
// default of an untagged package. They are therefore built only under the
// swiftgenmutation tag and run by their own command with an explicit timeout,
// the way the swiftuioracle tests already are:
//
//	go test -count=1 -timeout=90m ./...
//
// A tagged suite that the ordinary command does not build can rot without
// anyone noticing: a case can be deleted, renamed, or added and no untagged
// run changes. This file is the untagged gate against that. It parses the
// tagged sources — parsing ignores build tags, so it reads them whether or not
// they are built — and requires the set of mutation cases on disk to be
// exactly the set recorded in mutationManifest below, each with its target
// gate, the function that provides its null control, and an anchor found in
// the case itself. Adding a tagged case without recording it here, or deleting
// a recorded one, is a failure.

// A manifestEntry records one mutation case of the tagged suite.
type manifestEntry struct {
	// name is the case's name field, unique across the whole suite.
	name string
	// test is the tagged Test function the case belongs to.
	test string
	// gate is what must go red for the case: a named test in the
	// generated package, or the runner that reads the failure.
	gate string
	// nullControl is the function that proves a passing run was
	// reachable before any mutation is read as evidence.
	nullControl string
	// anchor is a substring of the case that says what on disk it
	// rewrites. It must appear in exactly one case in the suite.
	anchor string
}

// mutationManifest is the recorded topology of the tagged mutation suite.
var mutationManifest = []manifestEntry{

	// TestB1PlanMutationTeeth (typedcall_teeth_darwin_test.go)
	// The anchor names the plan as well as the field. F1 added two more
	// cases that write "Self:   swiftcall.SelfNone," into a plan, and an
	// anchor shared by three cases identifies none of them.
	{name: "drop x20", test: "TestB1PlanMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "AccS1V8weightedyS2iF\",\n\tSelf:   swiftcall.SelfNone,"},
	{name: "change x8", test: "TestB1PlanMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "IndirectResult: true,"},
	{name: "shift one stack slot", test: "TestB1PlanMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 1},"},

	// TestB3aEnumMutationTeeth (enum_teeth_darwin_test.go)
	{name: "spare-bit tag read from the second result register", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return OptionalSimpleEnumFromSpare(result.R1), nil"},
	{name: "spare-bit none encoded as a zero payload", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "w0 := uintptr(0)"},
	{name: "spare-bit optional passed as a payload word and a tag word", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Int(w0))"},
	{name: "tag-word none decoded as a zero payload", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "if tag&0xff == 1 {"},
	{name: "tag word not counted against the register file", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "tag word not counted against the register file\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},"},
	{name: "struct optional tag read from the payload register", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return OptionalAccF1FromTag(result.R1, result.R2), nil"},
	{name: "bare enum tag offset by one", test: "TestB3aEnumMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return SimpleEnum(result.R1), nil"},

	// TestB3bStringMutationTeeth (string_teeth_darwin_test.go)
	{name: "release of the parameter's storage dropped", test: "TestB3bStringMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "defer func() { _ = swiftString0.Release() }()"},
	{name: "release of the +1 result dropped", test: "TestB3bStringMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return \"\", fmt.Errorf(\"swiftfixture: B3bxWrap: release result: %w\", err)"},
	// The two anchors below were TIGHTENED in V1. They were
	// "text, err := ret.GoString()" and "return text, nil", which are two
	// lines every String reader in every generated package contains; they
	// identified exactly one case only for as long as this suite had one
	// family of String cases. V1 added a String read on a RECEIVER property
	// and both anchors matched it too. The cases are unchanged; what
	// changed is the substring recorded here, to text that occurs in one
	// case only.
	{name: "small-form String read as a heap-buffer String", test: "TestB3bStringMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Object: result.R2 &^ (0xa0 << 56)}"},
	{name: "round trip truncated inside a multi-byte scalar", test: "TestB3bStringMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "text = text[:len(text)-2] + text[len(text)-1:]"},
	{name: "the String's second word not counted against the register file", test: "TestB3bStringMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Symbol: \"$s12swiftfixture13b3bxMixStringyS2i_SSSitF\","},
	{name: "the two String words swapped on the way in", test: "TestB3bStringMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planB3bxScalarCount.Execute"},

	// TestB3cArrayMutationTeeth (array_teeth_darwin_test.go)
	{name: "release of the Array parameter's buffer dropped", test: "TestB3cArrayMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planG1mxSumInts.Execute"},
	{name: "release of the +1 Array result dropped", test: "TestB3cArrayMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return nil, fmt.Errorf(\"swiftfixture: G1mxEchoInts: release result: %w\", err)"},
	{name: "element count of a returned Array off by one", test: "TestB3cArrayMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "n, err := v.Count()"},
	{name: "the Array counted as two registers", test: "TestB3cArrayMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Symbol: \"$s12swiftfixture15g1mxThreeArraysySiSaySiG_A2CtF\","},
	{name: "Float elements written at a word stride", test: "TestB3cArrayMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "*(*float32)(ep) = e"},
	{name: "the elements passed instead of the buffer", test: "TestB3cArrayMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planB3cxSumDoubles.Execute"},

	// TestB3dHashedMutationTeeth (hashed_teeth_darwin_test.go)
	{name: "Dictionary takes two words like a String", test: "TestB3dHashedMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Int(h1.Word()))"},
	{name: "Set argument reads the wrong register", test: "TestB3dHashedMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Symbol: \"$s12swiftfixture10b3dxMixSetyS2i_ShySiGSitF\","},
	{name: "Set builder drops elements before Swift sees them", test: "TestB3dHashedMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "e0 = append(e0, se)"},
	{name: "owned Dictionary parameter is never closed", test: "TestB3dHashedMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planB3dxCountPairs.Execute"},
	{name: "owned Set parameter is never closed", test: "TestB3dHashedMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planB3dxCountSet.Execute"},

	// TestB3eVariadicMutationTeeth (variadic_teeth_darwin_test.go)
	{name: "the variadic's elements built in reverse order", test: "TestB3eVariadicMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "\t})\n\tif err != nil {"},
	{name: "the variadic's elements passed instead of its buffer", test: "TestB3eVariadicMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "\targs = append(args, swiftcall.Int(a0arr.Word()+32))\n\tresult, err := planB3exFoldVariadic.Execute"},
	{name: "the variadic counted as two registers", test: "TestB3eVariadicMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Symbol: \"$s12swiftfixture15b3exMixVariadic__4tailS2i_SidSitF\","},
	{name: "release of the variadic's buffer dropped", test: "TestB3eVariadicMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(a0arr.Word()))\n\tresult, err := planB3exFoldVariadic.Execute"},

	// TestC1aClosureMutationTeeth (closure_teeth_darwin_test.go)
	{name: "function and context words swapped", test: "TestC1aClosureMutationTeeth", gate: "TestDifferential", nullControl: "runGateTeeth",
		anchor: "args = append(args, swiftcall.Arg{Lo: c0fn.Context(), Hi: c0fn.Function(), Kind: swiftcall.KindInt})"},
	{name: "context dropped", test: "TestC1aClosureMutationTeeth", gate: "TestDifferential", nullControl: "runGateTeeth",
		anchor: "args = append(args, swiftcall.Arg{Lo: c0fn.Function(), Hi: 0, Kind: swiftcall.KindInt})"},
	// The anchor was "\t\t\treturn 0\n\t\t}\n" until C2c added a case whose
	// rewrite contains those bytes too; it names the same case, more
	// narrowly. See "## Changed expectations" in the C2c record.
	{name: "closure runs after its owning handle is closed", test: "TestC1aClosureMutationTeeth", gate: "TestClosureAfterHandleClosed", nullControl: "runGateTeeth",
		anchor: "\t\t\tc0closed = true\n\t\t\treturn 0\n\t\t}\n"},
	{name: "the arg closure lent through the nullary trampoline", test: "TestC1aClosureMutationTeeth", gate: "TestC2cCallbackSurvivesTheInstallingCall", nullControl: "runGateTeeth",
		anchor: "swiftclosure.LendEscapingIntArgFunc(func(v int) int {"},
	{name: "loan never returned", test: "TestC1aClosureMutationTeeth", gate: "TestClosureLoansAreReturned", nullControl: "runGateTeeth",
		anchor: "defer c0fn.Return()"},

	// TestCommittedOutputDriftTeeth (drift_teeth_darwin_test.go)
	{name: "committed file differs from the generator's output", test: "TestCommittedOutputDriftTeeth", gate: "runDriftGate", nullControl: "TestCommittedOutputDriftTeeth",
		anchor: "go run ./cmd/swiftgo"},
	{name: "manifest absent", test: "TestCommittedOutputDriftTeeth", gate: "runDriftGate", nullControl: "TestCommittedOutputDriftTeeth",
		anchor: "has no swiftgen.json"},
	{name: "committed file not listed in the manifest", test: "TestCommittedOutputDriftTeeth", gate: "runDriftGate", nullControl: "TestCommittedOutputDriftTeeth",
		anchor: "committed file not listed in the manifestswiftfixture.gen.goswiftfixture.gen.godoes not list"},
	{name: "committed file deleted", test: "TestCommittedOutputDriftTeeth", gate: "runDriftGate", nullControl: "TestCommittedOutputDriftTeeth",
		anchor: "committed file deletedswiftfixture.gen.goswiftfixture.gen.go"},
	{name: "manifest names an interface the generator refuses", test: "TestCommittedOutputDriftTeeth", gate: "runDriftGate", nullControl: "TestCommittedOutputDriftTeeth",
		anchor: "cannot be regenerated"},

	// TestG2mManifestMutationTeeth (manifest_teeth_darwin_test.go). The
	// properties are properties of writing a directory, so these mutate a
	// scratch copy of this package rather than generated output.
	{name: "the commit journal is never written", test: "TestG2mManifestMutationTeeth", gate: "TestG2mCommitInterruptionIsRefusedNotInherited", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "_, _ = journalPath, journal"},
	{name: "owned file names are not checked", test: "TestG2mManifestMutationTeeth", gate: "TestG2mOwnedNamesCannotLeaveTheOutputDirectory", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "if err := checkOwnedName(f.Name); err != nil {"},
	{name: "the manifest is written without being validated", test: "TestG2mManifestMutationTeeth", gate: "TestG2mWriteNeverEmitsADocumentItsReaderRefuses", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "refusing to write a %s that cannot be read back: %w"},
	{name: "an unreadable previous manifest is fatal", test: "TestG2mManifestMutationTeeth", gate: "TestG2mWriteNeverEmitsADocumentItsReaderRefuses", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "fmt.Fprintf(warn, \"swiftgen: ignoring unreadable %s: %v"},
	// The three cases below were added by the G2-join slice, which found
	// that G2's consolidation gate claimed these three requirements were
	// covered by tests it only checked the EXISTENCE of. Each requirement
	// now names a mutation, and each mutation names the gate it reddens.
	{name: "stale owned files are never removed", test: "TestG2mManifestMutationTeeth", gate: "TestG2mStaleOwnedRemovedUnownedKept", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "\t\t_ = path\n"},
	{name: "regeneration sweeps the output directory instead of reading ownership", test: "TestG2mManifestMutationTeeth", gate: "TestG2mStaleOwnedRemovedUnownedKept", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "if ents, err := os.ReadDir(dir); err == nil {"},
	{name: "the manifest records the directory's previous contents", test: "TestG2mManifestMutationTeeth", gate: "TestG2mRepeatedGenerationIsByteIdentical", nullControl: "TestG2mManifestMutationTeeth",
		anchor: "man.Files = append(man.Files, previous.Files[0])"},

	// TestC2cCallbackMutationTeeth (callback_teeth_darwin_test.go)
	{name: "escaping callback revoked when the installing call returns", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cCallbackSurvivesTheInstallingCall", nullControl: "runGateTeeth",
		anchor: "\tdefer a.Close()\n\tif err := lib.check(); err != nil {"},
	{name: "closed callback admitted by a binding", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cCallbackAfterCloseIsANamedError", nullControl: "runGateTeeth",
		anchor: "if c.closed || lib.gen == 0 || lib.gen != c.gen {"},
	{name: "Close marks the callback without revoking it", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cReissuedSlotDoesNotDispatchToTheRevoked", nullControl: "runGateTeeth",
		anchor: "\tc.closed = true\n\t_ = c.esc\n\treturn nil\n}"},
	{name: "handle does not record the callbacks it issued", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cHandleCloseRevokesItsCallbacks", nullControl: "runGateTeeth",
		anchor: "lib.callbacks = append(lib.callbacks, c)"},
	{name: "Close does not release the context reference", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cCallbackContextBalance", nullControl: "runGateTeeth",
		anchor: "\tif c.gen == 0 {\n\t\tc.esc.Close()\n\t}"},
	{name: "callback handle identity not checked", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cCrossHandleCallbackRefused", nullControl: "runGateTeeth",
		anchor: "\tif c.lib != lib {\n\t\treturn swiftcall.ErrForeignHandle\n\t}"},
	{name: "lent func does not check the handle generation", test: "TestC2cCallbackMutationTeeth", gate: "TestC2cForeignThreadAfterCloseIsRevoked", nullControl: "runGateTeeth",
		anchor: "\t\tif lib.gen == 0 || lib.gen != gen {\n\t\t\treturn 0\n\t\t}\n\t\treturn fn(v)"},

	// TestC2cGenerationMutationTeeth (callback_teeth_darwin_test.go). One case,
	// written inline rather than as a gateMutation: it mutates a scratch
	// copy of the swiftclosure package, not the generated one, because the
	// generation that tells a live registration from the revoked
	// predecessor of the same slot lives there.
	{name: "registry generation not checked", test: "TestC2cGenerationMutationTeeth", gate: "TestReissuedSlotAfterAnInterveningLendIsNotConfused", nullControl: "TestC2cGenerationMutationTeeth",
		anchor: "\t\tif s.gen == gen {\n\t\t\tfn, owner = s.fn, s.current\n\t\t}"},

	// TestAvailabilityIdentityMutationTeeth (avail_teeth_darwin_test.go). The
	// tooth over the element-wise comparison that replaced a count.
	{name: "a refusal records the declaration's name where the acceptance records its identity", test: "TestAvailabilityIdentityMutationTeeth", gate: "TestDeletingAnAvailabilityClauseGoesRed", nullControl: "runTreeMutationTeeth",
		anchor: "Identity: declName(d), Name: declName(d), Reason: why})"},

	// TestC1PanicEscapeMutationTeeth (panicescape_teeth_darwin_test.go). C1's
	// named mutation, which had no instance until the Cut A audit found the
	// row closed on a count.
	{name: "a panic escapes a lent value closure", test: "TestC1PanicEscapeMutationTeeth", gate: "TestPanicIsContained", nullControl: "runTreeMutationTeeth",
		anchor: "\t\tif v := interface{}(nil); v != nil {\n\t\t\t// A panic whose value is an error keeps that error"},
	{name: "a panic escapes an escaping closure", test: "TestC1PanicEscapeMutationTeeth", gate: "TestEscapingPanicIsContained", nullControl: "runTreeMutationTeeth",
		anchor: "\t\tif v := interface{}(nil); v != nil {\n\t\t\tif err, ok := v.(error); ok {"},

	// TestB3OverReleaseMutationTeeth (overrelease_teeth_darwin_test.go).
	// B3's "double-destroy a copy", landed on the lowering rather than on
	// the gate's own child. Three cases for four shapes: Dictionary and Set
	// share swifthashed's destroy site.
	{name: "a heap String is released twice", test: "TestB3OverReleaseMutationTeeth", gate: "TestB3OverReleaseFaults", nullControl: "runTreeMutationTeeth",
		anchor: "\tlargeRelease(s)\n\treturn largeRelease(s)"},
	{name: "an Array's destroy witness runs twice", test: "TestB3OverReleaseMutationTeeth", gate: "TestB3OverReleaseFaults", nullControl: "runTreeMutationTeeth",
		anchor: "\tv.typ.Destroy(unsafe.Pointer(&word))\n\terr := v.typ.Destroy(unsafe.Pointer(&word))"},
	{name: "a hashed collection's destroy witness runs twice", test: "TestB3OverReleaseMutationTeeth", gate: "TestB3OverReleaseFaults", nullControl: "runTreeMutationTeeth",
		anchor: "\tt.typ.Destroy(unsafe.Pointer(word))\n\treturn t.typ.Destroy(unsafe.Pointer(word))\n}"},

	// TestD2ForeignThreadMutationTeeth (foreignthread_teeth_darwin_test.go).
	// D2's foreign-thread half. Both are ROUTING teeth and both redden the
	// gate's same-thread control: no mutation isolates the thread axis,
	// because no line of swiftgo implements foreign-thread entry.
	{name: "the delegate callback drops its receiver", test: "TestD2ForeignThreadMutationTeeth", gate: "TestDelegateOnAForeignThread", nullControl: "runTreeMutationTeeth",
		anchor: "\t\t\treturn dispatch(0, nil)"},
	{name: "delegate calls are serialized onto a pinned worker", test: "TestD2ForeignThreadMutationTeeth", gate: "TestDelegateOnAForeignThread", nullControl: "runTreeMutationTeeth",
		anchor: "\t\tgo func() { runtime.LockOSThread(); done <- impls[idx](args) }()"},

	// TestB4bResilientInOutTeeth (resilientinout_teeth_darwin_test.go). B4's
	// second pointee, and ONE tooth on purpose. The mutation specific to
	// the lowering -- copy-in/copy-out restored for the new shape -- was
	// run and refused by the runner as a build error rather than a caught
	// mutation, because the wrong lowering cannot compile at all. The tooth
	// carried here is behavioural and SHARED with every by-value resilient
	// struct: the two emit the identical argument word, so no mutation of
	// this tree fires on the inout alone.
	{name: "the resilient struct's address is offset by one word", test: "TestB4bResilientInOutTeeth", gate: "TestGenerateFixture", nullControl: "runTreeMutationTeeth",
		anchor: "value.Pointer())+8))"},
	{name: "the resilient result address is offset by one word", test: "TestResilientResultMutationTeeth", gate: "TestGenerateFixture", nullControl: "runTreeMutationTeeth",
		anchor: "uintptr(value.Pointer())+8, args)"},
	{name: "the receiver Int64 lowering is removed", test: "TestPlan013LWCRMutationTeeth", gate: "TestPlan013LWCRRoundTrip", nullControl: "runTreeMutationTeeth",
		anchor: "return \"int64\", true"},
	{name: "the hash(into:) finalize call is skipped", test: "TestHasherIntoMutationTeeth", gate: "TestHasherIntoDifferential", nullControl: "runTreeMutationTeeth",
		anchor: "swiftcall.Result{R1: (*hasher)[0]}, error(nil)"},
	{name: "the hash(into:) Hasher.init call is skipped", test: "TestHasherIntoMutationTeeth", gate: "TestHasherIntoDifferential", nullControl: "runTreeMutationTeeth",
		anchor: "Execute(v.lib.%s, 0, hasherAddr, nil)"},
	{name: "the Hasher storage is smaller than MemoryLayout<Hasher>.size", test: "TestHasherIntoMutationTeeth", gate: "TestHasherStorageMeasured", nullControl: "runTreeMutationTeeth",
		anchor: "hasherStorageWords = 1"},

	// TestB4cNonTrivialInOutTeeth (resilientinout_teeth_darwin_test.go).
	{name: "the resilient parameter classified from its private stored fields", test: "TestB4cNonTrivialInOutTeeth", gate: "TestB4cNonTrivialInOutAdmission", nullControl: "runTreeMutationTeeth",
		anchor: "if !frozen && false {"},

	// TestG1SDKDeterminismMutationTeeth (sdkdeterminism_teeth_darwin_test.go). The
	// SDK half of :193, which replaced a gate that parsed one file once.
	{name: "the parser returns its declarations in map iteration order", test: "TestG1SDKDeterminismMutationTeeth", gate: "TestG1SelectedSDKInputsParseDeterministically", nullControl: "runTreeMutationTeeth",
		anchor: "\treordered := make([]Decl, 0, len(byIndex))"},

	// TestG2VersionMutationTeeth (version_teeth_darwin_test.go). The version half
	// of :135, which had no mechanism at all before this slice.
	{name: "the host is read and never compared with the recorded target", test: "TestG2VersionMutationTeeth", gate: "TestRequireMacOSComparesBothDirections", nullControl: "runTreeMutationTeeth",
		anchor: "\tif false && compareMacOSVersion(got, want) < 0 {"},
	{name: "every host is refused, whatever the recorded target", test: "TestG2VersionMutationTeeth", gate: "TestRequireMacOSComparesBothDirections", nullControl: "runTreeMutationTeeth",
		anchor: "\tif compareMacOSVersion(got, want) <= 0 || true {"},
	{name: "the generated Open checks the host after it has loaded the image", test: "TestG2VersionMutationTeeth", gate: "TestGeneratedOpenChecksTheHostBeforeLoading", nullControl: "runTreeMutationTeeth",
		anchor: "\timage, err := swiftcall.Open(path)\n\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n"},

	// TestG2SymbolScopeMutationTeeth (symbolscope_teeth_darwin_test.go). The symbols
	// half of :194, which needed two images exporting one name before it
	// could have teeth at all.
	{name: "a handle's symbol resolved through the global namespace", test: "TestG2SymbolScopeMutationTeeth", gate: "TestG2TwoImagesResolveIndependently", nullControl: "runTreeMutationTeeth",
		anchor: "\taddr, err := dl.Dlsym(im.handle, name)"},
	{name: "the image opened without publishing its symbols globally", test: "TestG2SymbolScopeMutationTeeth", gate: "TestG2GlobalResolutionIsFirstLoaded", nullControl: "runTreeMutationTeeth",
		anchor: "\th, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)"},

	// TestG2hHandleMutationTeeth (handle_teeth_darwin_test.go)
	{name: "init-time image loading restored", test: "TestG2hHandleMutationTeeth", gate: "TestImportOpensNothing", nullControl: "runGateTeeth",
		anchor: "func init() { _, _ = swiftcall.Open(libraryPath) }"},
	{name: "handle state shared between opens", test: "TestG2hHandleMutationTeeth", gate: "TestHandlesAreIndependent", nullControl: "runGateTeeth",
		anchor: "lib := &Handle{image: image, gen: handleGen.Add(1)}"},
	{name: "Close does not drop the handle generation", test: "TestG2hHandleMutationTeeth", gate: "TestCallAfterClose", nullControl: "runGateTeeth",
		anchor: "\tlib.gen = 0\n\treturn nil"},
	{name: "handle generation not checked", test: "TestG2hHandleMutationTeeth", gate: "TestCallAfterClose", nullControl: "runGateTeeth",
		anchor: "if lib == nil || lib.gen == 0 {"},
	{name: "value generation not checked", test: "TestG2hHandleMutationTeeth", gate: "TestValueOutlivesItsHandle", nullControl: "runGateTeeth",
		anchor: "if v.lib.gen == 0 || v.gen != v.lib.gen {"},
	{name: "value handle identity not checked", test: "TestG2hHandleMutationTeeth", gate: "TestCrossHandleValue", nullControl: "runGateTeeth",
		anchor: "func (v *AccS1) check(lib *Handle) error {"},
	{name: "class Close refused after its handle closed", test: "TestG2hHandleMutationTeeth", gate: "TestG2hCloseOrderHandleThenValue", nullControl: "runGateTeeth",
		anchor: "func (v *AccClass) Close() error {"},
	{name: "resilient value Close refused after its handle closed", test: "TestG2hHandleMutationTeeth", gate: "TestG2hCloseOrderHandleThenValue", nullControl: "runGateTeeth",
		anchor: "func (v *NonTrivialValue) Close() error {"},

	// TestDifferentialCatchesAWrongBinding (mutationteeth_darwin_test.go)
	{name: "inverted Bool result", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planSwiftgenxIsPositive.Execute(lib.symSwiftgenxIsPositive, 0, 0, args)"},
	{name: "swapped Int arguments", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Int(uintptr(a)))"},
	{name: "dropped Bool argument", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Int(1))"},
	{name: "Double argument in integer register", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Float(math.Float64bits(b)))"},
	{name: "Double result read from integer register", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return math.Float64frombits(uint64(result.F[0][0]))"},
	{name: "ninth Double stack slot", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Float(math.Float64bits(a)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))"},
	{name: "tenth Double stack slot", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(a)))"},
	{name: "receiver self address", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "planAccS1Weighted.Execute(v.lib.symAccS1Weighted, uintptr(v.value.Pointer()), 0, args)"},
	{name: "receiver constructor result pointer", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "planAccS1Init.Execute(lib.symAccS1Init, meta.R1, uintptr(value.Pointer()), args)"},
	{name: "receiver close guard", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "\t\treturn 0, err\n\t}"},
	{name: "property getter symbol", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "planAccComputedVGetter.Execute(v.lib.symAccComputedVGetter, uintptr(v.value.Pointer()), 0, nil)"},
	{name: "property setter self value", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "planAccComputedVSetter.Execute(v.lib.symAccComputedVSetter, uintptr(v.value.Pointer()), 0, []swiftcall.Arg{swiftcall.Int(uintptr(x))})"},
	// The anchor is the replacement rather than the release line, which F1's
	// two ownership cases also rewrite.
	{name: "class release", test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "_ = v.object"},

	// TestB2AggregateMutationTeeth (mutationteeth_darwin_test.go)
	{name: "argument register/stack cutover moved one word", test: "TestB2AggregateMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Symbol: \"$s12swiftfixture11abiNinthIntyS2i_S8itF\","},
	{name: "frozen struct argument cutover moved one word", test: "TestB2AggregateMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Arg{Lo: uintptr(a.A), Hi: uintptr(a.B), Kind: swiftcall.KindInt})"},
	{name: "result register/indirect cutover moved one word", test: "TestB2AggregateMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "panic(fmt.Sprintf(\"swiftfixture: B2xMakeQuint: %v\", err))"},
	{name: "misaligned packed stack value", test: "TestB2AggregateMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 3},"},
	{name: "displaced packed stack value", test: "TestB2AggregateMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 4},"},
	{name: "resilient value classified by size", test: "TestB2AggregateMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "args = append(args, swiftcall.Int(uintptr(a.value.Pointer())))"},

	// TestB2vVectorMutationTeeth (mutationteeth_darwin_test.go)
	{name: "vector argument in the wrong vector register", test: "TestB2vVectorMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "Symbol: \"$s12swiftfixture13b2vxMixVectoryS2d_s5SIMD4VySfGSdtF\","},
	{name: "vector halves exchanged", test: "TestB2vVectorMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "result, err := planB2vxScaleWithBias.Execute(lib.symB2vxScaleWithBias"},
	{name: "vector classified by size as two float words", test: "TestB2vVectorMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "var planG1mxPairSumPair"},
	{name: "vector result read from the low half only", test: "TestB2vVectorMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "panic(fmt.Sprintf(\"swiftfixture: G1mxScaleVector: %v\", err))"},

	// TestT1aGenericMutationTeeth (generic_teeth_darwin_test.go). T1a is a parse
	// and a classification, so these mutate a scratch copy of the
	// swiftinterface package rather than generated output.
	{name: "requirement refusal falls back to the generic message", test: "TestT1aGenericMutationTeeth", gate: "TestT1aEveryRequirementKindHasItsOwnRefusal", nullControl: "TestT1aGenericMutationTeeth",
		anchor: "_ = unhonouredRequirement"},
	{name: "two requirement kinds share one message", test: "TestT1aGenericMutationTeeth", gate: "TestT1aEveryRequirementKindHasItsOwnRefusal", nullControl: "TestT1aGenericMutationTeeth",
		anchor: "; no substitution map is formed"},
	{name: "where clause read out of an attribute", test: "TestT1aGenericMutationTeeth", gate: "TestT1aAttributeWhereIsNotARequirement", nullControl: "TestT1aGenericMutationTeeth",
		anchor: "i := strings.Index(line, \" where \")"},
	{name: "superclass constraint left read as a conformance", test: "TestT1aGenericMutationTeeth", gate: "TestT1aEveryRequirementKindHasItsOwnRefusal", nullControl: "TestT1aGenericMutationTeeth",
		anchor: "if r.Kind == RequirementSuperclass && classes[r.Object] {"},
	{name: "metatype spelling recorded as a dependent member", test: "TestT1aGenericMutationTeeth", gate: "TestT1aGenericSignatureParse", nullControl: "TestT1aGenericMutationTeeth",
		anchor: "parts[n-1] == \"Metatype\""},

	// TestT1bMetadataOrderSwapGate (substitution_teeth_darwin_test.go). T1b's gate of
	// record: the two metadata words exchanged, once per substitution. The
	// anchor is the exact disagreement each swap must produce, because the
	// plan variable each rewrites is also named by a case of
	// TestT1bGenerationMutationTeeth and an anchor two cases share
	// identifies neither.
	{name: "metadata order swapped for <Swift.Int, T1bxWide>", test: "TestT1bMetadataOrderSwapGate", gate: "TestDifferential", nullControl: "TestT1bMetadataOrderSwapGate",
		anchor: "Go = 24008003024, Swift = 8024003024"},
	{name: "metadata order swapped for <T1bxWide, Swift.Int>", test: "TestT1bMetadataOrderSwapGate", gate: "TestDifferential", nullControl: "TestT1bMetadataOrderSwapGate",
		anchor: "Go = 8024003010, Swift = 24008003010"},

	// TestT1bGenerationMutationTeeth (substitution_teeth_darwin_test.go).
	{name: "hidden words placed before the formal arguments", test: "TestT1bGenerationMutationTeeth", gate: "TestDifferential", nullControl: "TestT1bGenerationMutationTeeth",
		anchor: "Hidden: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},"},
	{name: "substituted Int passed by value", test: "TestT1bGenerationMutationTeeth", gate: "TestDifferential", nullControl: "TestT1bGenerationMutationTeeth",
		anchor: "args = append(args, swiftcall.Int(g0box[0]))"},
	{name: "one type's metadata passed twice", test: "TestT1bGenerationMutationTeeth", gate: "TestDifferential", nullControl: "TestT1bGenerationMutationTeeth",
		anchor: "hidden := []uintptr{m0.R1, m0.R1}"},

	// TestT1bHiddenValidationTeeth (substitution_teeth_darwin_test.go). These mutate
	// a scratch copy of the swiftcall package, because the refusals they
	// model live there rather than in generated output.
	{name: "hidden and explicit arguments may claim one register", test: "TestT1bHiddenValidationTeeth", gate: "TestPlanValidateRejectsHiddenPlacements", nullControl: "TestT1bHiddenValidationTeeth",
		anchor: "_ = validatePlacements"},
	{name: "a hidden word may be placed anywhere an argument may", test: "TestT1bHiddenValidationTeeth", gate: "TestPlanValidateRejectsHiddenPlacements", nullControl: "TestT1bHiddenValidationTeeth",
		anchor: "_ = validateHidden"},
	{name: "Execute accepts a hidden value count the plan does not place", test: "TestT1bHiddenValidationTeeth", gate: "TestExecuteRefusesAMismatchedHiddenCount", nullControl: "TestT1bHiddenValidationTeeth",
		anchor: "if len(hidden) > len(p.Hidden) {"},

	// TestT1cMetadataAndWitnessTeeth (conformance_teeth_darwin_test.go). T1c's gate
	// of record: the metadata a bound generic's accessor is handed, the
	// order it is handed two of them in, and which type's conformance is
	// queried. Each anchor is the exact disagreement the mutation produces,
	// because the plan and helper names are shared with other cases and an
	// anchor two cases share identifies neither.
	{name: "the conformance queried for the element rather than for the box", test: "TestT1cMetadataAndWitnessTeeth", gate: "TestDifferential", nullControl: "TestT1cMetadataAndWitnessTeeth",
		anchor: "Go = 41, Swift = 41007"},
	{name: "the two generic arguments of a metadata accessor exchanged", test: "TestT1cMetadataAndWitnessTeeth", gate: "TestDifferential", nullControl: "TestT1cMetadataAndWitnessTeeth",
		anchor: "Go = 56, Swift = 40"},
	{name: "a nested instantiation handed its grandchild's metadata", test: "TestT1cMetadataAndWitnessTeeth", gate: "TestDifferential", nullControl: "TestT1cMetadataAndWitnessTeeth",
		anchor: "Go = 16, Swift = 24"},
	{name: "the dependent member's witness taken from the box rather than the element", test: "TestT1cMetadataAndWitnessTeeth", gate: "TestDifferential", nullControl: "TestT1cMetadataAndWitnessTeeth",
		anchor: "Go = 941007, Swift = 900041"},
	{name: "the two witness tables exchanged", test: "TestT1cMetadataAndWitnessTeeth", gate: "TestDifferential", nullControl: "TestT1cMetadataAndWitnessTeeth",
		anchor: "hidden := []uintptr{m1.R1, m1.R1, w1, w0}"},

	// TestT1cAbsenceGateTeeth (conformance_teeth_darwin_test.go). The absence half
	// of the presence-and-absence pair, gated by deleting the refusal it
	// asserts and requiring the absence subtest to go red while the
	// presence subtest stays green.
	{name: "an absent conformance answered with a nil table", test: "TestT1cAbsenceGateTeeth", gate: "TestT1cConditionalConformanceBothSides/the_condition_does_not_hold", nullControl: "TestT1cAbsenceGateTeeth",
		anchor: "\twt, ok := ty.Conformance(p)\n\t_ = ok\n\tif false {\n"},

	// TestT2aExistentialMutationTeeth (existential_teeth_darwin_test.go). Two
	// ownership mistakes the generated package's count gate is the only
	// witness to, and one wrong container address.
	{name: "the container's destroy dropped", test: "TestT2aExistentialMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "func (v *T2axValueExistential) Close() error {"},
	{name: "a copy that is a take", test: "TestT2aExistentialMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "dup, err := v.value.Take()"},
	{name: "the container's argument address displaced by one word", test: "TestT2aExistentialMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "swiftcall.Int(a.pointer()+8)"},

	// TestT2aResidencyMutationTeeth (existential_teeth_darwin_test.go). The
	// residency decision and the two ownership operations live in
	// swiftexistential and swiftruntime rather than in generated output, so
	// these mutate a tar copy of the whole tree and run that copy's own
	// gates.
	{name: "residency decided by size instead of the value witness flag", test: "TestT2aResidencyMutationTeeth", gate: "TestT2aBothResidencies", nullControl: "runTreeMutationTeeth",
		anchor: "Inline:           vwt.Size <= 24,"},
	{name: "the existential destroy skipped", test: "TestT2aResidencyMutationTeeth", gate: "TestT2aOwnershipLedger", nullControl: "runTreeMutationTeeth",
		anchor: "\tv.mv.Discard()\n\tvar err error\n\tv.mv = nil"},
	{name: "a take that leaves the source owning the value", test: "TestT2aResidencyMutationTeeth", gate: "TestT2aOwnershipLedger", nullControl: "runTreeMutationTeeth",
		anchor: "\tv.mv.Discard()\n\tv.mv = nil\n\treturn dst, nil"},

	// TestT2bOpaqueMutationTeeth (opaque_teeth_darwin_test.go). Nine tree
	// mutations of swiftopaque, each run against a tar copy of the whole
	// repository: the descriptor read, the descriptor index and its bound,
	// the QOMQ suffix, four transpositions of the call's argument order,
	// and the destroy.
	{name: "the underlying type answered from the protocol instead of the descriptor", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bUnderlyingComesFromTheDescriptor", nullControl: "runTreeMutationTeeth",
		anchor: "f.rt.TypeByMangledName(\"12swiftfixture19ConcreteCustomValueV\")"},
	{name: "the descriptor index moved past the underlying types", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bUnderlyingComesFromTheDescriptor", nullControl: "runTreeMutationTeeth",
		anchor: "uintptr(index+1))"},
	{name: "the opaque result count off by one", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bDescriptorIndexIsBounded", nullControl: "runTreeMutationTeeth",
		anchor: "index < 0 || index > f.results"},
	{name: "the descriptor suffix dropped from the symbol", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bOpaqueAndErasureTakeDifferentPaths", nullControl: "runTreeMutationTeeth",
		anchor: "func DescriptorSymbol(symbol string) string { return symbol }"},
	{name: "the type metadata arguments in reverse order", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bArgumentOrder", nullControl: "runTreeMutationTeeth",
		anchor: "words = append(words, a.metadata[i])"},
	{name: "the witness table arguments in reverse order", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bArgumentOrder", nullControl: "runTreeMutationTeeth",
		anchor: "words = append(words, a.witnesses[i])"},
	{name: "the witness tables placed before the type metadata", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bArgumentOrder", nullControl: "runTreeMutationTeeth",
		anchor: "append(words, a.witnesses...)\n\twords = append(words, a.metadata...)"},
	{name: "the hidden words placed before the formal arguments", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bArgumentOrder", nullControl: "runTreeMutationTeeth",
		anchor: "swiftcall.Int(w))\n\t}\n\targs = append(args, formals...)"},
	{name: "the opaque value's destroy skipped", test: "TestT2bOpaqueMutationTeeth", gate: "TestT2bOwnershipLedger", nullControl: "runTreeMutationTeeth",
		anchor: "the opaque destroy witness never runs"},

	// TestT2bGeneratedOpaqueMutationTeeth (opaque_teeth_darwin_test.go).
	{name: "the underlying type answered by a constant", test: "TestT2bGeneratedOpaqueMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "return \"swiftfixture.ConcreteCustomValue\", nil"},
	{name: "the opaque result's indirect-result register dropped", test: "TestT2bGeneratedOpaqueMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "planT2bxOpaqueIndirect.Execute(lib.symT2bxOpaqueIndirect, 0, 0, args)"},
	// TestT3KeyPathMutationTeeth (keypath_teeth_darwin_test.go). Seven tree
	// mutations, each planting in swiftkeypath the exact defect one T3 gate
	// claims to catch, with runTreeMutationTeeth's own null control first.
	{name: "the root and value mangled names transposed in the pattern", test: "TestT3KeyPathMutationTeeth", gate: "TestT3PairsExecuteAgainstTheCompiler", nullControl: "runTreeMutationTeeth",
		anchor: "b.instantiate(valueName, rootName, root, value"},
	{name: "the component's mutable flag dropped", test: "TestT3KeyPathMutationTeeth", gate: "TestT3PairsExecuteAgainstTheCompiler", nullControl: "runTreeMutationTeeth",
		anchor: "component |= componentMutable"},
	{name: "the component's byte offset halved", test: "TestT3KeyPathMutationTeeth", gate: "TestT3PairsExecuteAgainstTheCompiler", nullControl: "runTreeMutationTeeth",
		anchor: "uint32(componentStructTag) | uint32(offset/2)"},
	{name: "the field offset computed from the index instead of read from the metadata", test: "TestT3KeyPathMutationTeeth", gate: "TestT3PairsExecuteAgainstTheCompiler", nullControl: "runTreeMutationTeeth",
		anchor: "offset := uintptr(index) * 8"},
	{name: "the key path's release dropped from Close", test: "TestT3KeyPathMutationTeeth", gate: "TestT3OwnershipIsRetainRelease", nullControl: "runTreeMutationTeeth",
		anchor: "the reference this Path owns is never given back"},
	{name: "the value a read produced never marked initialized", test: "TestT3KeyPathMutationTeeth", gate: "TestT3OwnershipIsRetainRelease", nullControl: "runTreeMutationTeeth",
		anchor: "mv.SetInitialized()"},
	{name: "the struct-root check dropped, admitting a class root", test: "TestT3KeyPathMutationTeeth", gate: "TestT3Refusals", nullControl: "runTreeMutationTeeth",
		anchor: "false && kind != swiftruntime.KindStruct"},

	// TestT3SubscriptMutationTeeth (keypath_teeth_darwin_test.go). The two ways
	// a subscript call is reached through the wrong entry point.
	{name: "the getter and setter accessor letters exchanged", test: "TestT3SubscriptMutationTeeth", gate: "TestT3SubscriptGetAndSetMatchSwift", nullControl: "runTreeMutationTeeth",
		anchor: "Get Accessor = \"s\""},
	{name: "the subscript's index labels read with the function rule", test: "TestT3SubscriptMutationTeeth", gate: "TestT3SubscriptSymbolsComeFromTheInterface", nullControl: "runTreeMutationTeeth",
		anchor: "d.Params = parseParams(line[start+1 : end])"},

	// TestT3InterfaceMutationTeeth (keypath_teeth_darwin_test.go). The coroutine
	// refusal, the subscript parse and the three separate key path reasons.
	{name: "the coroutine accessors no longer refused", test: "TestT3InterfaceMutationTeeth", gate: "TestT3SubscriptsAreClassified", nullControl: "runTreeMutationTeeth",
		anchor: "_readNeverPrinted"},
	{name: "the subscript declaration no longer parsed", test: "TestT3InterfaceMutationTeeth", gate: "TestT3SubscriptsAreParsed", nullControl: "runTreeMutationTeeth",
		anchor: "subscriptNeverPrinted"},
	{name: "the three key path refusals collapsed into one", test: "TestT3InterfaceMutationTeeth", gate: "TestT3KeyPathReasonsAreSeparate", nullControl: "runTreeMutationTeeth",
		anchor: "AnyKeyPathNeverSpelled"},

	// TestB4InOutAndThrowsMutationTeeth (inoutthrows_teeth_darwin_test.go). The four
	// ways B4 could be wrong while every symbol resolves and every plan
	// validates: the address, the discriminator, the writeback, and the
	// release count.
	{name: "the inout argument passed as the value instead of its address", test: "TestB4InOutAndThrowsMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "args = append(args, swiftcall.Int(p0io[0]))"},
	{name: "the throwing plan's error register suppressed", test: "TestB4InOutAndThrowsMutationTeeth", gate: "TestB4VoidThrowDiscriminator", nullControl: "runB4MutationTeeth",
		anchor: "$s12swiftfixture15swifterrorxVoidyySiKF"},
	{name: "the inout writeback skipped", test: "TestB4InOutAndThrowsMutationTeeth", gate: "TestB4InOutWritebackHappensOncePerCall", nullControl: "runB4MutationTeeth",
		anchor: "\t_ = p0io"},
	{name: "the non-trivial inout binding called twice", test: "TestB4InOutAndThrowsMutationTeeth", gate: "TestB4NonTrivialInOutDestroysOnce", nullControl: "runB4MutationTeeth",
		anchor: "\tif err == nil {\n\t\t_, err = planSwiftinoutxReplaceTracker.Execute"},
	{name: "the thrown error released twice", test: "TestB4InOutAndThrowsMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "lib.runtime.ErrorRelease(result.Err)\n\t\tlib.runtime.ErrorRelease(result.Err)"},

	// TestA1AsyncMutationTeeth (async_teeth_darwin_test.go). The roadmap's four
	// plus one the measurements added. Three are caught by a fault -- two by
	// a segmentation fault in the callee and one by the Swift task
	// allocator's own "freed pointer was not the last allocation" -- and two
	// by an assertion with a number. Which is which is logged per case by
	// the runner rather than asserted here, because it is a property of the
	// runtime rather than of the mutation.
	{name: "the async context size hardcoded instead of read from the callee's async function pointer", test: "TestA1AsyncMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "\tfn.ContextSize = 16"},
	{name: "the async entry called through the synchronous convention", test: "TestA1AsyncMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "swiftcall.Call(lib.symA1xWrap, 0, &[7]uintptr{uintptr(a)}, 1)"},
	{name: "the completion wake dropped", test: "TestA1AsyncMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "\tif err := call.Enqueue(); err != nil {\n\t\treturn 0, fmt.Errorf(\"swiftfixture: A1xYield: %w\", err)\n\t}\n\t<-call.Done()"},
	{name: "the task enqueued twice, so the completion is delivered twice", test: "TestA1AsyncMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "\t_ = call.Enqueue()"},
	{name: "the cancelled call's registry entry never released", test: "TestA1AsyncMutationTeeth", gate: "TestA1AsyncShutdownLeavesNoEntry", nullControl: "runB4MutationTeeth",
		anchor: "\t\treturn 0, fmt.Errorf(\"swiftfixture: A1xCancelPoll: %w\", err)\n\t}\n\tdefer call.Release()"},

	// TestF2AsyncMutationTeeth (coreaiasync_teeth_darwin_test.go). The four ways the
	// shapes F2 lifted can be wrong while every symbol still resolves and
	// the package still compiles: the ordering of the indirect result
	// against the error register, the source of the callee's frame size,
	// the receiver's keepalive across a suspension, and a defaulted
	// argument left out of the outgoing list.
	//
	// Three are caught by an assertion and one -- the under-allocated frame
	// -- by the Swift task allocator's own "freed pointer was not the last
	// allocation". Which is which is logged per case by the runner.
	{name: "the async indirect result read before the error register", test: "TestF2AsyncMutationTeeth", gate: "TestF2AsyncThrownPathDeliversNoValue", nullControl: "runB4MutationTeeth",
		anchor: "\tgot := &F2xPoint{lib: lib, gen: lib.gen, value: value}"},
	{name: "the async frame sized from another declaration's async function pointer", test: "TestF2AsyncMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "\t\tfn.ContextSize = other.ContextSize"},
	{name: "the receiver's keepalive dropped across the suspension", test: "TestF2AsyncMutationTeeth", gate: "TestF2AsyncReceiverSurvivesCloseDuringCall", nullControl: "runB4MutationTeeth",
		anchor: "\tself := v.object"},
	{name: "the defaulted argument omitted from the outgoing arguments", test: "TestF2AsyncMutationTeeth", gate: "TestDifferential", nullControl: "runB4MutationTeeth",
		anchor: "\targs = append(args, uintptr(a))\n\tcall, err := planF2xDefaults.StartWith(lib.async, fn, 0, 0, args)"},

	// TestEnumPropMutationTeeth (enumprop_teeth_darwin_test.go). The
	// enum-typed receiver property lowering of
	// docs/specs/enum-prop-2026-09-03.md, on the same runner.
	{name: "the enum cases are numbered in a permuted order", test: "TestEnumPropMutationTeeth", gate: "TestEnumPropProperties", nullControl: "runTypeLowerTeeth",
		anchor: "SimpleEnumGamma SimpleEnum = iota\n\tSimpleEnumBeta\n\tSimpleEnumAlpha"},
	{name: "the enum word is taken from the second result register", test: "TestEnumPropMutationTeeth", gate: "TestEnumPropProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return SimpleEnum(result.R2 & 0xff), nil"},
	{name: "the enum? none is read from a tag word", test: "TestEnumPropMutationTeeth", gate: "TestEnumPropProperties", nullControl: "runTypeLowerTeeth",
		anchor: "OptionalSimpleEnum{Value: SimpleEnum(result.R1 & 0xff), Some: result.R2&0xff != 1}, nil"},

	// TestTypeLowerMutationTeeth (typelower_teeth_darwin_test.go). The
	// receiver property lowerings of the type-lowering slice, each a way a
	// getter could read the wrong result registers.
	{name: "the Int? tag word is not read", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalIntFromTag(result.R1, 0), nil"},
	{name: "the Int? payload is taken from the tag register", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalIntFromTag(result.R2, result.R2), nil"},
	{name: "the Bool? none is read from a tag word", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalBool{Value: result.R1&1 != 0, Some: result.R2&0xff != 1}, nil"},
	{name: "the Bool? none is answered as some(false)", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "if w&0xff == 0 {"},
	{name: "the Double? payload is read from d0", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalFloat64FromTag(result.F[0][0], result.R1), nil"},
	{name: "the Double? tag word is not read", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalFloat64FromTag(result.R1, 0), nil"},
	{name: "the Double? payload word is converted, not bit-cast", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "Value: float64(lo)"},
	{name: "the Float? tag is read from x1", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalFloat32{Value: math.Float32frombits(uint32(result.R1)), Some: result.R2&0xff != 1}, nil"},
	{name: "the Float? tag is read from the low byte", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "if w&0xff == 1 {"},
	{name: "the String? nil test reads the count word", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "if result.R1 == 0 {"},
	{name: "the String? none is answered as some", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return OptionalString{Some: true}, nil\n\t}"},
	{name: "the Float setter passes the bits in x0", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "swiftcall.Int(uintptr(math.Float32bits(x)))"},
	{name: "the Float setter widens to a Double", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "swiftcall.Float(math.Float64bits(float64(x)))"},
	{name: "the Float getter reads d0 as a Double", test: "TestTypeLowerMutationTeeth", gate: "TestTypeLowerProperties", nullControl: "runTypeLowerTeeth",
		anchor: "return float32(math.Float64frombits(uint64(result.F[0][0]))), nil"},

	// TestV1URLMutationTeeth (foundationurl_teeth_darwin_test.go). The four ways V1's
	// Foundation.URL binding can be wrong while every symbol still resolves
	// and the package still compiles: the aggregate destroyed twice, its
	// metadata taken from the wrong module, the destroy skipped entirely,
	// and the String argument's two words exchanged.
	//
	// These mutate the URL package rather than the fixture package, so
	// their runner and their null control are their own: the receiver they
	// are about is Foundation's, not swiftfixture's.
	//
	// Exactly ONE is caught by an assertion — the leak, which moves a live
	// block count by a number — and three by faults. That split is the
	// measurement rather than a shortcoming: an over-release cannot be seen
	// as a count, because the object is already gone before any counter
	// could be read.
	{name: "the aggregate argument destroyed twice", test: "TestV1URLMutationTeeth", gate: "TestDifferential", nullControl: "runFoundationURLMutationTeeth",
		anchor: "\t_ = v.value.Type().Destroy(v.value.Pointer())"},
	{name: "a foreign type's metadata taken from the wrong module", test: "TestV1URLMutationTeeth", gate: "TestDifferential", nullControl: "runFoundationURLMutationTeeth",
		anchor: "{\"$sSSMa\", &lib.symURLMetadata},"},
	{name: "the resilient aggregate never destroyed", test: "TestV1URLMutationTeeth", gate: "TestV1URLOwnershipBalances", nullControl: "runFoundationURLMutationTeeth",
		anchor: "\tv.value = nil\n\treturn nil"},
	{name: "the String result's one release skipped in a receiver getter", test: "TestV1URLMutationTeeth", gate: "TestV1URLOwnershipBalances", nullControl: "runFoundationURLMutationTeeth",
		anchor: "\ttext, err := ret.GoString()\n\tif err != nil {\n\t\treturn \"\", err\n\t}\n\treturn text, nil"},

	// Optional URL arguments: two value mismatches, two diagnostic faults,
	// and one unresolved-symbol control.
	{name: "tag_inversion", test: "TestV1FoundationURLRelativeTo", gate: "runRelativeToDifferential", nullControl: "TestV1FoundationURLRelativeTo",
		anchor: "// the base is dropped, non-failable"},
	{name: "payload_for_address", test: "TestV1FoundationURLRelativeTo", gate: "runRelativeToDifferential", nullControl: "TestV1FoundationURLRelativeTo",
		anchor: "args = append(args, swiftcall.Int(*(*uintptr)(optArg1.Pointer())))"},
	{name: "argument_displacement", test: "TestV1FoundationURLRelativeTo", gate: "runRelativeToDifferential", nullControl: "TestV1FoundationURLRelativeTo",
		anchor: "// the base moved to x1"},
	{name: "stale_failable_symbol_spelling", test: "TestV1FoundationURLFailableRelativeTo", gate: "runRelativeToDifferential", nullControl: "TestV1FoundationURLFailableRelativeTo",
		anchor: "$s10Foundation3URLV6string10relativeToACSgSSh_ACSghtcfC"},
	{name: "failable_tag_inversion", test: "TestV1FoundationURLFailableRelativeTo", gate: "runRelativeToDifferential", nullControl: "TestV1FoundationURLFailableRelativeTo",
		anchor: "// the base is dropped, failable"},

	// TestV1FoundationTimeZoneFailableTeeth
	// (foundationtimezone_failable_teeth_darwin_test.go). The calibration arm
	// for the two admissions this project added over Foundation.TimeZone: a
	// String parameter list and, for the first time on a failable
	// initializer, a bare integer-word one. Each case names its own gate
	// because the two kinds of fault are caught by different gates -- an
	// argument that never reaches Swift by the generated differential, a
	// misread Optional discriminator by the hand-written row table, whose
	// .none and .some halves separate the two tag faults from each other.
	{name: "timezone_identifier_argument_ignored", test: "TestV1FoundationTimeZoneFailableTeeth", gate: "TestDifferential", nullControl: "TestV1FoundationTimeZoneFailableTeeth",
		anchor: "so a green differential would mean the identifier the caller passed never reached Swift"},
	{name: "timezone_identifier_tag_always_none", test: "TestV1FoundationTimeZoneFailableTeeth", gate: "TestTimeZoneFailableIdentifier", nullControl: "TestV1FoundationTimeZoneFailableTeeth",
		anchor: "so a green gate would mean no row in the table asks Swift for a time zone that exists"},
	{name: "timezone_identifier_tag_never_none", test: "TestV1FoundationTimeZoneFailableTeeth", gate: "TestTimeZoneFailableIdentifier", nullControl: "TestV1FoundationTimeZoneFailableTeeth",
		anchor: "so a green gate would mean no row in the table asks Swift for an identifier it rejects"},
	{name: "timezone_seconds_argument_negated", test: "TestV1FoundationTimeZoneFailableTeeth", gate: "TestDifferential", nullControl: "TestV1FoundationTimeZoneFailableTeeth",
		anchor: "so a green differential would mean the sign of the offset is not observed"},
	{name: "timezone_seconds_tag_always_none", test: "TestV1FoundationTimeZoneFailableTeeth", gate: "TestTimeZoneFailableSecondsFromGMT", nullControl: "TestV1FoundationTimeZoneFailableTeeth",
		anchor: "so a green gate would mean no row in the offset table names an offset Foundation accepts"},

	// TestD1DispatchMutationTeeth (dispatch_teeth_darwin_test.go). The four ways a
	// dispatch can be wrong while every symbol resolves and every call
	// returns: the slot, the two trailing witness_method words, and the self
	// register of a static call. Only the first is caught by an assertion on
	// a number; the other three are caught by a fault during the gate,
	// because a wrong word in any of those three places is dereferenced.
	{name: "the adjacent witness word selected", test: "TestD1DispatchMutationTeeth", gate: "TestD1NullaryWitnessAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "the adjacent slot"},
	{name: "the Self witness table omitted from the witness call", test: "TestD1DispatchMutationTeeth", gate: "TestD1WitnessCallsAgreeWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "the Self witness table is never appended"},
	{name: "the Self metadata and the Self witness table exchanged", test: "TestD1DispatchMutationTeeth", gate: "TestD1WitnessCallsAgreeWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "swiftcall.Int(c.table), swiftcall.Int(c.metadata)) // exchanged"},
	{name: "a static member called with a zero self register", test: "TestD1DispatchMutationTeeth", gate: "TestD1StaticMetatypeCallSelectsTheOverride", nullControl: "runTreeMutationTeeth",
		anchor: "if false { // the zero self register refusal is removed"},

	// TestF0CoreAIMutationTeeth (coreaifirstcall_teeth_darwin_test.go). The only cases
	// in this suite whose gate does not run on this host: they build a
	// mutated copy into a test binary here and run it on a macOS 27 host
	// over ssh, because CoreAI exists nowhere else.
	//
	// The last three are measurements rather than teeth. Each rewrites a
	// word the callee provably does not read on this shape -- the self
	// register of a static member of a non-generic struct -- or a release
	// that is a no-op because the value came back as a small-form String,
	// and each must therefore still PASS. The runner requires that, so a
	// measurement that started failing would be as loud as a tooth that
	// stopped catching.
	{name: "the extension-context component dropped from the mangled name", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: `{"$s13CoreAIRuntime7AIModelV22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`},
	{name: "the static Z dropped from the mangled name", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: `{"$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvg", &lib.symAIModelDeviceArchitectureName},`},
	{name: "the module written whole instead of word-substituted", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: `{"$s13CoreAIRuntime7AIModelV15CoreAIDelegatesE22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`},
	// These three anchors name their target plan or field as well as the
	// value. F1 added a second static call to the same package, so every
	// one of them would otherwise match two cases.
	{name: "the call declared to write no self register", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "deviceArchitectureNameSSvgZ\",\n\tSelf:   swiftcall.SelfNone,"},
	{name: "a zero metatype in the self register", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "lib.symAIModelDeviceArchitectureName, m0.R1*0"},
	{name: "another type's metatype in the self register", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "SpecializationOptionsVMa\", &lib.symMetadataCoreAIRuntimeAIModel"},
	{name: "the String release dropped", test: "TestF0CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "coreaidelegates: AIModelDeviceArchitectureName: release result: %w"},

	// TestF1CoreAIMutationTeeth (coreaiownership_teeth_darwin_test.go). The same
	// arrangement as F0's and against the same host, over the second CoreAI
	// call: the getter of a static let of a final class.
	//
	// The last two are measurements rather than teeth, on the same footing
	// as F0's: the self register of this getter is measured dead -- the
	// call answered identically with the class's own metatype, with zero,
	// with another type's metatype and with the instance itself -- so each
	// must still PASS, and the runner requires it.
	{name: "the class nominal letter written as a struct's", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "AIModelCacheV7defaultACvgZ"},
	{name: "the static Z dropped from the class-static name", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "AIModelCacheC7defaultACvg\", &lib.symAIModelCacheDefault},"},
	{name: "the keyword name mangled with its backquotes", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "AIModelCacheC9`default`ACvgZ"},
	{name: "the metadata accessor's nominal letter written as a struct's", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "AIModelCacheVMa"},
	{name: "the class-static call declared to write no self register", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "AIModelCacheC7defaultACvgZ\",\n\tSelf:   swiftcall.SelfNone,"},
	{name: "the instance's type named from the wrong metadata", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "TypeFromPointer(v.lib.symMetadataCoreAIRuntimeAIModel)"},
	{name: "a zero metatype in the class's self register", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "lib.symAIModelCacheDefault, m0.R1*0"},
	{name: "another type's metatype in the class's self register", test: "TestF1CoreAIMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "SpecializationOptionsVMa\", &lib.symMetadataCoreAIDelegatesAIModelCache"},

	// TestF1CoreAIOwnershipMutationTeeth (coreaiownership_teeth_darwin_test.go). Three
	// teeth over one gate, and the first ownership teeth in this suite that
	// bite on a real CoreAI call: the result is a class reference at +1 and
	// swift_retainCount reports it, where F0's was a small-form String
	// whose release was a no-op.
	{name: "the release of the +1 class reference dropped", test: "TestF1CoreAIOwnershipMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "// the release the wrapper owes, dropped"},
	{name: "the +1 result retained again as though it were +0", test: "TestF1CoreAIOwnershipMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "_, _ = lib.runtime.Retain(result.R1)"},
	{name: "Close left repeatable, so a second one releases again", test: "TestF1CoreAIOwnershipMutationTeeth", gate: "runRemoteTreeMutationTeeth", nullControl: "runRemoteTreeMutationTeeth",
		anchor: "// and no zeroing, so Close is repeatable"},

	// TestK1CryptoKitMutationTeeth (cryptokit_teeth_darwin_test.go). The first
	// framework teeth in this suite that run on THIS host: CryptoKit ships
	// with macOS, so unlike F0's and F1's these need no second machine and
	// no ssh. Five ways the answer could be wrong while the package still
	// compiles -- a constant instead of a call, the neighbouring
	// declaration's symbol, a null address called anyway, and the enum's
	// nominal letter written as a struct's in each of the two places it is
	// written.
	//
	// The first two are caught by an assertion with a number, because both
	// still produce a plausible integer. The last three cannot be: a call
	// that never resolves has no number to disagree about, and each is
	// caught by the handle refusing to open or by the plan refusing a null
	// target. Which is which is logged per case by the runner.
	{name: "a hardcoded byteCount that ignores the callee", test: "TestK1CryptoKitMutationTeeth", gate: "TestK1CryptoKitFamilyAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "the callee's answer discarded for a constant"},
	{name: "the wrong digest's symbol resolved under the right name", test: "TestK1CryptoKitMutationTeeth", gate: "TestK1CryptoKitFamilyAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "{\"$s9CryptoKit12SHA384DigestV9byteCountSivgZ\", &lib.symSHA256DigestByteCount},"},
	{name: "the sampled SymmetricKeySize getter returns the next bit count", test: "TestK1CryptoKitMutationTeeth", gate: "TestDifferential", nullControl: "runTreeMutationTeeth",
		anchor: "the sampled SymmetricKeySize getter returns the next bit count"},
	{name: "the resolution failure dropped, so a null symbol is called anyway", test: "TestK1CryptoKitMutationTeeth", gate: "TestK1CryptoKitFamilyAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "and the null left in place"},
	{name: "the enum nominal letter written as a struct's", test: "TestK1CryptoKitMutationTeeth", gate: "TestK1CryptoKitFamilyAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "$s9CryptoKit13SecureEnclaveV11isAvailableSbvgZ"},
	{name: "the enum metadata accessor's nominal letter written as a struct's", test: "TestK1CryptoKitMutationTeeth", gate: "TestK1CryptoKitFamilyAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "$s9CryptoKit13SecureEnclaveVMa"},

	// TestK1AntiSkipMutationTeeth (cryptokit_teeth_darwin_test.go). K1's anti-skip
	// assertion is itself load-bearing -- it is what makes this the one
	// framework gate that may not report success for having done nothing --
	// so it gets teeth of its own. The first plants the defect; the second
	// plants the precondition of the other skip, which cannot be reached on
	// a host that has a Swift compiler any other way.
	{name: "the handle left unopened on a host whose image opens", test: "TestK1AntiSkipMutationTeeth", gate: "TestK1NothingMaySkipOnAHostThatHasCryptoKit", nullControl: "runTreeMutationTeeth",
		anchor: "Open(libraryPath + \".absent\")"},
	{name: "the oracle's toolchain reported absent", test: "TestK1AntiSkipMutationTeeth", gate: "TestK1NothingMaySkipOnAHostThatHasCryptoKit", nullControl: "runTreeMutationTeeth",
		anchor: "swiftc-that-is-not-installed"},

	// TestK2CryptoKitChainMutationTeeth (valuechain_teeth_darwin_test.go). K1's
	// cases are about resolving the right symbol; these are about the
	// answer being wrong while every symbol resolves and the digest that
	// comes back is still thirty-two well-formed bytes.
	//
	// Three of the four are caught by an assertion carrying a published
	// NIST vector, which is the strongest form of evidence in this
	// repository: the expectation was not written by anything that also
	// wrote the binding. The third is expected to be caught by a fault,
	// because passing a length where an end pointer belongs makes the
	// callee read a length of end-minus-start off the end of the mapping;
	// that is disclosed rather than dressed up, and the runner logs which
	// of the two caught each case.
	{name: "the receiver copied by value between calls, so the second update is lost", test: "TestK2CryptoKitChainMutationTeeth", gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "the receiver copied by value: a retain, which is what a COW copy is"},
	{name: "the digest read one byte short of the value's own size", test: "TestK2CryptoKitChainMutationTeeth", gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "out := make([]byte, layout.Size-1)"},
	{name: "the buffer's second word passed as the length rather than the end pointer", test: "TestK2CryptoKitChainMutationTeeth", gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "swiftcall.Int(uintptr(len(a0)))"},
	{name: "the buffer's end pointer one byte short of the slice", test: "TestK2CryptoKitChainMutationTeeth", gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "swiftcall.Int(start+uintptr(len(a0))-1)"},
	{name: "the update never made, so finalize answers the state before any update", test: "TestK2CryptoKitChainMutationTeeth", gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "the update dropped, and success reported anyway"},

	// K3's four. They are the defects a FAMILY of value chains has and a
	// single chain does not: a size taken from the first type bound rather
	// than the type in hand, a chain driven by a sibling's symbols, and a
	// sibling's symbol name. The fourth is K2's simplest defect on SHA512,
	// so that the family gate is proved to discriminate for the type K2
	// never bound and not only for the one it did.
	{name: "SHA384's answer sized from SHA256Digest's metadata rather than its own", test: "TestK3CryptoKitFamilyMutationTeeth", gate: "TestK3EachDigestStorageIsTheSizeItsOwnFrameworkTypeReports", nullControl: "runTreeMutationTeeth",
		anchor: "planOwnedMetadataSHA256Digest.Execute(v.lib.symOwnedMetadataSHA256Digest"},
	{name: "SHA384's whole chain driven by SHA512's symbols, so the answer is a truncated SHA-512", test: "TestK3CryptoKitFamilyMutationTeeth", gate: "TestK3SHA384IsNotATruncatedSHA512", nullControl: "runTreeMutationTeeth",
		anchor: "{\"$s9CryptoKit6SHA512VACycfC\", &lib.symSHA384Init}"},
	{name: "SHA512's metadata symbol is SHA384's", test: "TestK3CryptoKitFamilyMutationTeeth", gate: "TestK3EachChainCallsItsOwnSymbols", nullControl: "runTreeMutationTeeth",
		anchor: "var planSHA512Metadata = swiftcall.Plan{\n\tSymbol: \"$s9CryptoKit6SHA384VMa\","},
	{name: "SHA512's update never makes its call, so every digest is the empty message's", test: "TestK3CryptoKitFamilyMutationTeeth", gate: "TestK3TheFamilyAgreesWithNISTAndWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "planSHA512Update.Execute(v.lib.symSHA512Update"},

	// K4 applies the established value-chain mechanism to SHA-3. The tooth
	// proves its update path is observed by independent Go and Swift oracles.
	{name: "SHA3_256 update is not called", test: "TestK4SHA3MutationTeeth", gate: "TestK4SHA3AgreesWithGoAndSwift", nullControl: "runTreeMutationTeeth",
		anchor: "planSHA3_256Update.Execute(v.lib.symSHA3_256Update"},

	// K5 applies the same chain to nested CryptoKit.Insecure types. The
	// tooth distinguishes a real update call from a wrapper that returns the
	// empty-message digest for every input.
	{name: "Insecure SHA1 update is not called", test: "TestK5InsecureMutationTeeth", gate: "TestK5InsecureHashesAgreeWithGoAndSwift", nullControl: "runTreeMutationTeeth",
		anchor: "planInsecureSHA1Update.Execute(v.lib.symInsecureSHA1Update"},

	// K6 proves an order-independent nested receiver still calls the exact
	// getter its generated name identifies, rather than a callable sibling.
	{name: "P256 Ciphersuite getter calls P384", test: "TestK6HPKECiphersuiteMutationTeeth", gate: "TestK6HPKECiphersuitesAgreeWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "planHPKECiphersuiteP256_SHA256_AES_GCM_256.Execute(lib.symHPKECiphersuiteP256_SHA256_AES_GCM_256"},

	// K7 reads one more nominal component and binds a randomized private-key
	// initializer plus its PEM getter. The gate compares the SAME returned
	// value through Go's x509 implementation and a fresh Swift program, so
	// neither half can disappear behind independently random outputs.
	{name: "P256 Signing initializer is not called", test: "TestK7NestedPrivateKeyMutationTeeth", gate: "TestK7NestedPrivateKeysAgreeWithGoAndSwift", nullControl: "runTreeMutationTeeth",
		anchor: "planNewP256SigningPrivateKeyWithCompactRepresentable.Execute(lib.symNewP256SigningPrivateKeyWithCompactRepresentable"},
	{name: "P256 Signing PEM getter is not called", test: "TestK7NestedPrivateKeyMutationTeeth", gate: "TestK7NestedPrivateKeysAgreeWithGoAndSwift", nullControl: "runTreeMutationTeeth",
		anchor: "planP256SigningPrivateKeyPemRepresentationGetter.Execute(v.lib.symP256SigningPrivateKeyPemRepresentationGetter"},

	// K8 binds the scalar and String getters of an owned value. Three arms
	// on the fixture's OvxReport move the self pointer one word into the
	// storage, one per result register class; two arms rewrite the
	// generator itself so that it binds no getter, or keeps a setter; two
	// arms on the committed CryptoKit package resolve SHA256Digest's
	// description to a sibling's and drop the call.
	{name: "K8: an owned value's Int getter handed the word after its storage as self", test: "TestK8OwnedValueGetterMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "symOvxReportTotalGetter, uintptr(v.value.Pointer())+8"},
	{name: "K8: an owned value's String getter handed the word after its storage as self", test: "TestK8OwnedValueGetterMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "symOvxReportLabelGetter, uintptr(v.value.Pointer())+8"},
	{name: "K8: an owned value's Double getter handed the word after its storage as self", test: "TestK8OwnedValueGetterMutationTeeth", gate: "runMutationTeeth", nullControl: "runMutationTeeth",
		anchor: "symOvxReportScaledGetter, uintptr(v.value.Pointer())+8"},
	{name: "K8: ownedValues hard-wired to bind no properties", test: "TestK8OwnedValueMechanismMutationTeeth", gate: "TestK8OwnedValueBindsItsGetters", nullControl: "runTreeMutationTeeth",
		anchor: "out[i].Properties = nil"},
	{name: "K8: an owned value property keeps a setter it has no route to call", test: "TestK8OwnedValueMechanismMutationTeeth", gate: "TestK8OwnedValueBindsItsGetters", nullControl: "runTreeMutationTeeth",
		anchor: "pb.HasSetter = true"},
	{name: "K8: SHA256Digest's description getter resolved to MD5Digest's", test: "TestK8CryptoKitDescriptionMutationTeeth", gate: "TestK8OwnedDescriptionAgreesWithSwiftAndCarriesTheVector", nullControl: "runTreeMutationTeeth",
		anchor: "{\"$s9CryptoKit8InsecureO9MD5DigestV11descriptionSSvg\", &lib.symSHA256DigestDescriptionGetter}"},
	{name: "K8: SHA256Digest's description getter never called, so the answer is the empty String", test: "TestK8CryptoKitDescriptionMutationTeeth", gate: "TestK8OwnedDescriptionAgreesWithSwiftAndCarriesTheVector", nullControl: "runTreeMutationTeeth",
		anchor: "_ = planSHA256DigestDescriptionGetter"},

	// D2a's four are all placement, and none of them is visible in a
	// returned value alone: the Swift dispatch thunk and the Objective-C
	// method of the same declaration are two addresses that answer 42 for
	// the same receiver. Three move a register and the fourth moves the
	// name that finds the class.
	{name: "the receiver sent in x20 as if the message were a Swift call", test: "TestD2aObjCSelectorMutationTeeth", gate: "TestD2aSelectorCallAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "swiftcall.Call(msgSendFn, recv, &regs, 0)"},
	{name: "the receiver and the selector exchanged", test: "TestD2aObjCSelectorMutationTeeth", gate: "TestD2aSelectorCallAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "\tregs[0] = sel\n\tregs[1] = recv\n"},
	{name: "the explicit arguments placed from x1, over the selector", test: "TestD2aObjCSelectorMutationTeeth", gate: "TestD2aSelectorCallAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "copy(regs[1:], args)"},
	{name: "the Swift class's Objective-C name given the wrong prefix", test: "TestD2aObjCSelectorMutationTeeth", gate: "TestD2aTheObjCClassIsTheSwiftMetadata", nullControl: "runTreeMutationTeeth",
		anchor: "b.WriteString(\"_TtCC\")"},

	// D2b-1. D2a's teeth are about placement; these are about the names a
	// message send is made of, which a result comparison cannot see.
	{name: "the first argument label not folded into the selector", test: "TestD2bObjCSelectorDerivationTeeth", gate: "TestD2bDerivedSelectorSelectsTheCompilerThunk", nullControl: "runTreeMutationTeeth",
		anchor: "\tif false {\n\t\tb.WriteString(upperFirst(labels[0]))\n\t}"},
	{name: "the folded argument label not capitalized", test: "TestD2bObjCSelectorDerivationTeeth", gate: "TestD2bDerivedPlanAgreesWithSwift", nullControl: "runTreeMutationTeeth",
		anchor: "b.WriteString(labels[0])"},
	{name: "the generated plan given the source class name", test: "TestD2bObjCSelectorDerivationTeeth", gate: "TestD2bSelectorIsDerivedNotEchoed", nullControl: "runTreeMutationTeeth",
		anchor: "Class:    class,"},
	{name: "the objc selector route not taken before the receiver route", test: "TestD2bObjCSelectorDerivationTeeth", gate: "TestGenerateFixture", nullControl: "runTreeMutationTeeth",
		anchor: "\t\tif false && objcSelectorOwned(d) {"},

	// TestD2b2BlockLifetimeTeeth (objcblock_teeth_darwin_test.go)
	// Each of these leaves callObjCBlock returning the right number: the
	// invoke slot is entered directly, so the isa, the flags, the
	// descriptor and the ownership are invisible to the value. What
	// catches them is the runtime's own reference count and helper call
	// counts, read by swiftobjc's gates.
	{name: "the global block class used as the isa", test: "TestD2b2BlockLifetimeTeeth", gate: "TestLentBlockIsTheHeapShape", nullControl: "runTreeMutationTeeth",
		anchor: "{\"_NSConcreteGlobalBlock\", &nsConcreteMallocBlock},"},
	{name: "the literal declared global instead of heap-resident", test: "TestD2b2BlockLifetimeTeeth", gate: "TestBlockCopyIsARetainInPlace", nullControl: "runTreeMutationTeeth",
		anchor: "l.flags = blockIsGlobal | blockHasCopyDispose | blockHasSignature"},
	{name: "BLOCK_NEEDS_FREE omitted from the literal", test: "TestD2b2BlockLifetimeTeeth", gate: "TestBlockCopyIsARetainInPlace", nullControl: "runTreeMutationTeeth",
		anchor: "l.flags = blockHasCopyDispose | blockHasSignature | blockRefCountStep"},
	{name: "the copy and dispose helpers not declared", test: "TestD2b2BlockLifetimeTeeth", gate: "TestLendAndCloseBalance", nullControl: "runTreeMutationTeeth",
		anchor: "l.flags = blockNeedsFree | blockHasSignature | blockRefCountStep"},
	{name: "the block's own release omitted from Close", test: "TestD2b2BlockLifetimeTeeth", gate: "TestLendAndCloseBalance", nullControl: "runTreeMutationTeeth",
		anchor: "_ = ptr"},
	{name: "the capture word not written into the literal", test: "TestD2b2BlockLifetimeTeeth", gate: "TestLentBlockInvokeCarriesItsCapture", nullControl: "runTreeMutationTeeth",
		anchor: "l.capture = 0"},

	// TestD2b2BlockLoweringTeeth (objcblock_teeth_darwin_test.go)
	{name: "the block planned as a two-word closure value", test: "TestD2b2BlockLoweringTeeth", gate: "TestGenerateFixture", nullControl: "runTreeMutationTeeth",
		anchor: "kind: shapeBlock, width: 8, align: 8, words: 2,"},
	{name: "the objc block route not taken for a callback-block declaration", test: "TestD2b2BlockLoweringTeeth", gate: "TestGenerateFixture", nullControl: "runTreeMutationTeeth",
		anchor: "if _, ok := blockShape(p.Type); ok && false {"},

	// TestT36StaticEmissionTeeth (staticemission_teeth_darwin_test.go)
	{name: "the static record emitted into writable data", test: "TestT36StaticEmissionTeeth", gate: "TestT36StaticRelocations", nullControl: "runTreeMutationTeeth",
		anchor: "GLOBL STATIC_IMAGE(SB), NOPTR, $280"},
	{name: "the conformance record points four bytes past its descriptor", test: "TestT36StaticEmissionTeeth", gate: "TestT36StaticRelocations", nullControl: "runTreeMutationTeeth",
		anchor: "DATA STATIC_IMAGE+0(SB)/4, $12"},
	{name: "the static image symbol given process-wide scope", test: "TestT36StaticEmissionTeeth", gate: "TestT36StaticSymbolsAreObjectLocal", nullControl: "runTreeMutationTeeth",
		anchor: "#define STATIC_IMAGE staticImage"},
	{name: "the static witness computes the adjacent answer", test: "TestT36StaticEmissionTeeth", gate: "TestT36StaticConformanceDispatch", nullControl: "runTreeMutationTeeth",
		anchor: "ADD $37, R0"},

	// TestS1GeneratedCallPlanTeeth (generatedcallplan_teeth_darwin_test.go)
	{name: "the bold and italic modifier symbols are swapped", test: "TestS1GeneratedCallPlanTeeth", gate: "TestS1ModifierSymbolsGate", nullControl: "runTreeMutationTeeth",
		anchor: "const s1SymbolModifierBold = \"$s7SwiftUI4ViewPAAE6italicyQrSbF\""},
	{name: "foreground generic metadata precedes the receiver witness", test: "TestS1GeneratedCallPlanTeeth", gate: "TestS1GenericOrderGate", nullControl: "runTreeMutationTeeth",
		anchor: `Hidden:       []string{"receiver-metadata", "receiver-witness", "style-metadata", "style-witness"}`},
	{name: "the shadow color temporary is not destroyed", test: "TestS1GeneratedCallPlanTeeth", gate: "TestS1DestroyGate", nullControl: "runTreeMutationTeeth",
		anchor: "\treturn v.modify(\"shadow\""},
	// TestV1FoundationURLPathComponents (foundationurl_stringarray_teeth_darwin_test.go)
	{name: "element stride 8 instead of the value witness table's 16", test: "TestV1FoundationURLPathComponents", gate: "runStringArrayChild", nullControl: "TestV1FoundationURLPathComponents",
		anchor: "p, err := v.Element(0)"},
	{name: "one element short of the buffer's own count", test: "TestV1FoundationURLPathComponents", gate: "runStringArrayChild", nullControl: "TestV1FoundationURLPathComponents",
		anchor: "out := make([]string, n-1)"},
	{name: "result read from x1 instead of x0", test: "TestV1FoundationURLPathComponents", gate: "runStringArrayChild", nullControl: "TestV1FoundationURLPathComponents",
		anchor: "v.lib.arrayBuilderString.Wrap(result.R2)"},
	{name: "getter symbol mangled for [Int] instead of [String]", test: "TestV1FoundationURLPathComponents", gate: "runStringArrayChild", nullControl: "TestV1FoundationURLPathComponents",
		anchor: "pathComponentsSaySiGvg\", &lib.sym"},
	// TestV1FoundationStaticStringArray
	// (foundationstatic_stringarray_teeth_darwin_test.go)
	{name: "isoLanguageCodes wired to isoCurrencyCodes's getter", test: "TestV1FoundationStaticStringArray", gate: "runStaticStringArrayChild", nullControl: "TestV1FoundationStaticStringArray",
		anchor: "isoCurrencyCodesSaySSGvgZ\", &lib.symLocaleIsoLanguageCodes"},
	{name: "static Array result read from x1 instead of x0", test: "TestV1FoundationStaticStringArray", gate: "runStaticStringArrayChild", nullControl: "TestV1FoundationStaticStringArray",
		anchor: "ret := lib.arrayBuilderString.Wrap(result.R2)"},
	{name: "static getter element stride 32 instead of the value witness table's 16", test: "TestV1FoundationStaticStringArray", gate: "runStaticStringArrayChild", nullControl: "TestV1FoundationStaticStringArray",
		anchor: "swiftarray.ElementPointer(p, i, 16)"},
	// TestV1FoundationURLResourceValuesOptionalInt64
	// (foundationurl_optionalint64_teeth_darwin_test.go). The last two run
	// against BOTH halves of that test and are required to fail one and
	// pass the other, which is how it states what a nil-only differential
	// cannot see; the gate named here is the half each must fail.
	{name: "optional payload and tag registers swapped", test: "TestV1FoundationURLResourceValuesOptionalInt64", gate: "runOptionalInt64Child", nullControl: "TestV1FoundationURLResourceValuesOptionalInt64",
		anchor: "return OptionalUint64FromTag(result.R2, result.R1), nil"},
	{name: "payload word off by one", test: "TestV1FoundationURLResourceValuesOptionalInt64", gate: "runOptionalInt64Child", nullControl: "TestV1FoundationURLResourceValuesOptionalInt64",
		anchor: "return OptionalInt64{Value: int64(lo) + 1, Some: true}"},
	{name: "unsigned payload truncated to 32 bits", test: "TestV1FoundationURLResourceValuesOptionalInt64", gate: "runOptionalInt64Child", nullControl: "TestV1FoundationURLResourceValuesOptionalInt64",
		anchor: "return OptionalUint64{Value: uint64(uint32(lo)), Some: true}"},
	{name: "getter symbol mangled for Int32? instead of Int64?", test: "TestV1FoundationURLResourceValuesOptionalInt64", gate: "runOptionalInt64Child", nullControl: "TestV1FoundationURLResourceValuesOptionalInt64",
		anchor: "fileContentIdentifiers5Int32VSgvg\", &lib.sym"},
	// TestFoundationURLInOutSelfWriteBack (inoutself_writeback_teeth_darwin_test.go)
	{name: "the mutating call never made", test: "TestFoundationURLInOutSelfWriteBack", gate: "TestInOutSelfWriteBack", nullControl: "TestFoundationURLInOutSelfWriteBack",
		anchor: "swiftcall.Result{}, func([]swiftcall.Arg) error { return nil }(args)"},
	{name: "inout self pointed at another live value's storage", test: "TestFoundationURLInOutSelfWriteBack", gate: "TestInOutSelfWriteBack", nullControl: "TestFoundationURLInOutSelfWriteBack",
		anchor: "inOutSelfForeignStorage, 0, args)"},
	// TestFoundationURLRemoveCachedResourceValue (foundationurlresourcekey_single_teeth_darwin_test.go)
	{name: "the flushing call never made", test: "TestFoundationURLRemoveCachedResourceValue", gate: "TestRemoveCachedResourceValue", nullControl: "TestFoundationURLRemoveCachedResourceValue",
		anchor: "func(uintptr) error { return nil }(k.Word())"},
	{name: "self pointed at another live value's storage", test: "TestFoundationURLRemoveCachedResourceValue", gate: "TestRemoveCachedResourceValue", nullControl: "TestFoundationURLRemoveCachedResourceValue",
		anchor: "removeCachedForeignStorage, 0, []swiftcall.Arg{"},
	{name: "the caller's key ignored for a fixed one", test: "TestFoundationURLRemoveCachedResourceValue", gate: "TestRemoveCachedResourceValue", nullControl: "TestFoundationURLRemoveCachedResourceValue",
		anchor: "swifthashed.NewURLResourceKey(\"NSURLFileSizeKey\")"},
}

// untaggedTeethAllowlist names the untagged tests that reach the child
// `go test` runner deliberately, with the reason each is allowed to. Anything
// else that reaches it must be built under the swiftgenmutation tag: the
// ordinary command's budget is the ten-minute default, and a regenerate-and-
// child-test case costs seconds to tens of seconds each.
var untaggedTeethAllowlist = map[string]string{
	"TestScalarInOutThrowWriteback":                "one compiled scalar fixture checks successful and throwing writeback; part of the bounded Bool inout gate",
	"TestBoolInOutCopyback":                        "one compiled Bool fixture checks byte storage, native writeback and three semantic mutations; measured 59.464s with scalar and classifier controls",
	"TestFoundationURLQueryMethods":                "one native consumer checks two borrowed query-array methods, independent lifetime and all-zone balance; mutations tagged",
	"TestURLFormatted":                             "bounded native formatted consumer with two semantic and release controls and matched native retention baseline",
	"TestFoundationURLResourceDates":               "one native optional-Date fixture checks timestamps, independent lifetimes, guards, all-zone balance and filesystem modification; mutations tagged",
	"TestFoundationURLQueryArray":                  "one native consumer verifies two array properties, element lifetime, six invalid-wrapper guards and calibrated ownership; mutations tagged",
	"TestFoundationURLQueryItem":                   "one native Foundation consumer with constructor, setter, array-copy and ownership controls; semantic mutations are tagged",
	"TestFoundationURLQueryItemParameterType":      "one native constructor plus name-only property fixture verifies parameter OptionalString declarations",
	"TestFoundationURLQueryItemHashes":             "two native hash seed regimes verify deterministic agreement and independent-seed disagreement",
	"TestFoundationURLResourceNominalGetters":      "one native filesystem fixture for two imported raw-string getters, including ownership and three semantic mutations",
	"TestFoundationURLResourceKeyLookup":           "one small Foundation consumer: 21 native cases, allocator controls and three semantic/ownership mutations; measured 9.192s including the admission bookkeeping gate",
	"TestFoundationURLTextSetters":                 "one unmutated Foundation consumer with 110 setter comparisons, 18 closed guards and calibrated ownership loops; measured 34.485s under parallel load",
	"TestFoundationURLComponentsEquality":          "one native equality consumer with encoding, nil/empty, lifetime and invalid-wrapper controls plus three semantic mutations",
	"TestFoundationURLEquality":                    "one small URL consumer: native two-operand semantic oracle, handle guards, differential and one semantic mutation; measured 51s under parallel host load",
	"TestURLPercentEncodedMethods":                 "one small Foundation consumer: native differential plus two semantic controls; 6.58s before parallel host load, 60.33s under load",
	"TestFoundationURLHomeDirectoryOptionalResult": "one small Foundation consumer: some/none differential, allocator balance and one safe semantic control; 34.37s under parallel host load",
	"TestFoundationURLComponentsDescriptions":      "native unmutated differential for both concrete description getters",
	"TestFoundationURLBoolSetters":                 "runs one unmutated Foundation Bool? setter consumer against a compiled Swift oracle; no source mutation; 36 comparisons and six closed-value guards",
	"TestGenerateFixture":                          "runs the unmutated differential exactly once, as the green path the mutation teeth are read against; it applies no mutation and iterates no case table",
	"TestSwiftgenMutationSuite":                    "runs the complete tagged mutation suite once so the ordinary package test cannot report green while a tagged tooth is red; the tagged build excludes the launcher and an inherited marker prevents recursion through child tests",
	"TestV1FoundationURLFromGo":                    "generates one receiver over Foundation.URL and runs its child go test exactly once, as the green path; it applies no mutation and iterates no case table. Measured cost on DEV: 0.9s, of which the child run is 0.4s — the package it generates has one receiver and six properties, not the whole fixture",
	"TestV1FoundationTimeZoneFailableAdmissions":   "generates the two new Foundation.TimeZone failable receivers in process and runs each one's differential and hand-written row gate exactly once, as the green path the tagged TimeZone teeth are read against; it applies no mutation. Each package carries one receiver, one initializer and one property, and each runs two child go tests. Measured cost on DEV: 9.79s (string arm 6.83s, int arm 2.96s)",
	"TestV1FoundationURLFailableExecutes":          "generates the Foundation.URL failable receiver in process and runs its child go test exactly once, as the green path the tagged failable teeth are read against; it applies no mutation and iterates no case table. Measured cost on DEV: 1.89-1.99s over five warmed idle runs at 1f7b1d6. It was 4.1-8.8s when this entry was written at f63bffd, and the earlier number was not wrong: 1f7b1d6 stopped the parser reading declarations out of quoted prose, which deleted 20 phantom Foundation.URL initializers, and this test generates the URL receiver. A control on one idle host, five warmed runs each side, reads 6.1-14.4s at 327428c against 1.89-1.99s here. The variance collapses with the cost, which is the part worth keeping: the malformed rows were the noise, not the host. A cost recorded here is therefore a property of three things -- the test, the host, and the corpus it generates over -- and a future reader who finds this number stale should re-measure both sides before concluding the test changed",
	"TestGeneratedD1ThunkCall":                     "runs one unmutated generated subclass dispatch call as the default acceptance gate; it applies no mutation. Measured cost on DEV: 1.0s",
	"TestGeneratedNonFinalSubscriptCall":           "runs one unmutated generated subscript getter/setter call as the default acceptance gate; it applies no mutation. Measured cost on DEV: 0.5s",
	"TestPlan013CompoundBindingsExecute":           "runs the six unmutated plan 013 initializer/getter pairs once as their execution gate; it applies no mutation. Measured cost on DEV: 1.4s",
	"TestPlan013LWCRRoundTrip":                     "generates the four plan 013 LightweightCodeRequirements bindings and runs their unmutated differential once. Measured cost on DEV: under 3s",
	"TestSelectedFoundationPackageCompiles":        "generates Foundation under a one-receiver selection and compiles the child package once with go test -c, running nothing; it applies no mutation. The two gates that generate under a selection are tagged, and a selection that bound operators and bookmark calls against undeclared receivers left their children uncompilable for twelve days while the ordinary build stayed green. Measured cost on DEV: 13.6s idle, 25.1s under parallel load",
	"TestHasherIntoDifferential":                   "runs the unmutated generated TestHashIntoDifferential twice, once with SWIFT_DETERMINISTIC_HASHING set (Go and Swift must agree) and once without it (they must disagree, the negative control); it applies no mutation and iterates no case table. Measured cost on DEV: 2.7s, of which the two child runs are 1.3s and 0.6s (scratch/logs/hasher-second.log)",

	// Both entries below are null controls, and a null control belongs in the
	// default build: tagging it would mean the ordinary command can no longer
	// tell a working instrument from a broken one. Neither was reachable by
	// this gate until the detector was widened to see through a variable-
	// composed exec.Command("go", args...), so neither had ever been reviewed.
	"TestNamedGoTestRefusesTypo":             "the null control for namedGoTestCommand: builds a decoy module in a temp dir and requires a misspelled -run filter to be refused rather than exit 0 with `no tests to run`. Measured cost on DEV: 1.0s",
	"TestNullControlRefusesWhatItMustRefuse": "the null control for the tree-mutation runner: proves the gate it drives goes red on a planted violation, so a green tooth is evidence and not an empty population. Measured cost on DEV: 5.7s",

	// G3, G4, and iterator acceptance gates and control suites.
	"TestG3GeneratedGenericResults":     "runs the unmutated generated G3 generic result consumer once as its acceptance gate; it applies no mutation. Measured cost on DEV: 2.5s",
	"TestG3GenericResultControls":       "runs the unmutated G3 generic result controls (positive, semantic alternate, omitted destroy) as its acceptance gate. Measured cost on DEV: 2.5s",
	"TestG4GeneratedConstrainedResults": "runs the unmutated generated G4 constrained generic result consumer once as its acceptance gate; it applies no mutation. Measured cost on DEV: 2.6s",
	"TestG4ManifestCLIReplay":           "replays the G4 manifest through the CLI and runs the resulting consumer once as its acceptance gate. Measured cost on DEV: 2.8s",
	"TestG4ConstrainedResultControls":   "runs the unmutated G4 constrained result controls (positive, full-work no-op, semantic alternate, omitted destroy) as its acceptance gate. Measured cost on DEV: 3.8s",
	"TestGeneratedIteratorAdmission":    "runs the unmutated generated iterator consumer and controls as its admission acceptance gate. Measured cost on DEV: 3.5s",
}

// TestTeethDetectorSeesComposedArgs is the regression arm for the detector
// going blind.
//
// teethShapedTests originally required the literal shape
// exec.Command("go", "test", ...). 0abe2bd introduced namedGoTestCommand, which
// builds the argument list in a variable and calls exec.Command("go", args...),
// and four child-testing tests disappeared from the gate at once. Nothing went
// red for the right reason: the only symptom was four allowlist entries that
// had stopped matching, which the message reports as an exception outliving
// what it excused -- i.e. as cleanup.
//
// This arm asserts the detector still resolves the composed helper. If someone
// narrows it back to a literal match, this fails and names the cause, instead
// of the gate quietly covering less than it says.
func TestTeethDetectorSeesComposedArgs(t *testing.T) {
	found := teethShapedTests(t, ".")
	// Callers of namedGoTestCommand, which never spells "test" as Args[1].
	for _, name := range []string{
		"TestGeneratedD1ThunkCall",
		"TestGeneratedNonFinalSubscriptCall",
		"TestPlan013CompoundBindingsExecute",
		"TestNamedGoTestRefusesTypo",
	} {
		if _, ok := found[name]; !ok {
			t.Errorf("%s reaches a child `go test` through namedGoTestCommand, which composes its "+
				"arguments in a variable, but the detector did not find it: the gate is blind to every "+
				"test built that way, and reports the blindness as a stale allowlist entry", name)
		}
	}
	// And the literal shape must still be detected, so widening did not
	// replace one blind spot with another.
	if _, ok := found["TestSwiftgenMutationSuite"]; !ok {
		t.Error("the literal exec.Command(\"go\", \"test\", ...) shape is no longer detected")
	}
}

// teethShapedTests returns every Test function in dir that reaches the child
// `go test` runner, whether or not it is tagged, mapped to the file it is in.
// Reachability is computed over the whole package's test sources, so a test
// that only calls a runner such as runMutationTeeth is still found.
func teethShapedTests(t *testing.T, dir string) map[string]string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	type fnInfo struct {
		file        string
		calls       []string
		execsGoTest bool
	}
	fns := map[string]fnInfo{}
	fset := token.NewFileSet()
	for _, path := range names {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var calls []string
			execs, spawnsGo := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if id, ok := call.Fun.(*ast.Ident); ok {
					calls = append(calls, id.Name)
				}
				// A child `go test`: exec.Command("go", "test", ...).
				// Matched on the call itself, not on the file text, so
				// this gate's own description of the shape is not the
				// shape.
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Command" || len(call.Args) < 1 {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "exec" {
					return true
				}
				if stringLiterals(call.Args[0]) != "go" {
					return true
				}
				spawnsGo = true
				if len(call.Args) >= 2 && stringLiterals(call.Args[1]) == "test" {
					execs = true
				}
				return true
			})
			// exec.Command("go", args...) composes the subcommand in a
			// variable, so Args[1] is not the literal "test" and the check
			// above cannot see it. namedGoTestCommand was written that way in
			// 0abe2bd, which made four child-testing tests invisible to this
			// gate at once; they surfaced only as allowlist entries that had
			// stopped matching, which reads like the tests were cleaned up. A
			// gate that goes blind and reports the blindness as tidiness is
			// the failure this file exists to catch, so a call that spawns
			// `go` counts whenever the enclosing function names the "test"
			// subcommand anywhere.
			if spawnsGo && !execs {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && stringLiterals(lit) == "test" {
						execs = true
					}
					return !execs
				})
			}
			fns[fn.Name.Name] = fnInfo{file: filepath.Base(path), calls: calls, execsGoTest: execs}
		}
	}
	// A function is a child-test runner if it execs `go test`, and
	// anything that calls one is teeth-shaped in turn.
	runner := map[string]bool{}
	for name, info := range fns {
		if info.execsGoTest {
			runner[name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for name, info := range fns {
			if runner[name] {
				continue
			}
			for _, c := range info.calls {
				if runner[c] {
					runner[name] = true
					changed = true
					break
				}
			}
		}
	}
	out := map[string]string{}
	for name, info := range fns {
		if runner[name] && strings.HasPrefix(name, "Test") {
			out[name] = info.file
		}
	}
	return out
}

// TestChildTestingTeethAreTagged is the gate against the failure the manifest
// gate above could not see: a mutation-teeth test left in the untagged build.
// The manifest gate reads only tagged files, so a teeth test that never got
// the tag is invisible to it. This one scans every test file in the package,
// finds the tests that reach the child `go test` runner, and requires each to
// be built under the swiftgenmutation tag or to be named, with a reason, in
// untaggedTeethAllowlist.
func TestChildTestingTeethAreTagged(t *testing.T) {
	tagged := map[string]bool{}
	for _, path := range taggedMutationFiles(t, ".") {
		tagged[filepath.Base(path)] = true
	}
	found := teethShapedTests(t, ".")
	if len(found) == 0 {
		t.Fatal("no test in this package reaches the child go test runner, so this gate is asserting nothing")
	}
	taggedSeen := 0
	for name, file := range found {
		if tagged[file] {
			taggedSeen++
			continue
		}
		if reason, ok := untaggedTeethAllowlist[name]; ok {
			if reason == "" {
				t.Errorf("%s is allowlisted as untagged with no reason", name)
			}
			continue
		}
		t.Errorf("%s (%s) regenerates the package and runs a child go test but is in the untagged build: give its file the swiftgenmutation tag, or record it in untaggedTeethAllowlist with the reason and its measured cost", name, file)
	}
	if taggedSeen == 0 {
		t.Fatal("every child-testing test is either allowlisted or untagged, so this gate would pass with the tagged suite deleted")
	}
	for name := range untaggedTeethAllowlist {
		if _, ok := found[name]; !ok {
			t.Errorf("untaggedTeethAllowlist names %q, which is not a child-testing test: the exception outlived what it excused", name)
		}
	}
}

// discoveredCase is one mutation case read out of the tagged sources.
type discoveredCase struct {
	name        string
	test        string
	gate        string
	nullControl string
	literals    string // every string literal in the case, concatenated
	file        string
}

// taggedMutationFiles returns the package's test files built only under the
// swiftgenmutation tag.
func taggedMutationFiles(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	var tagged []string
	for _, name := range names {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(src), "\n") {
			if !strings.HasPrefix(line, "//") {
				break
			}
			if strings.HasPrefix(line, "//go:build") && strings.Contains(line, "swiftgenmutation") {
				tagged = append(tagged, name)
			}
		}
	}
	sort.Strings(tagged)
	return tagged
}

// discoverMutationCases parses the tagged sources and returns every case: a
// composite literal with a name field, written inside a Test function.
func discoverMutationCases(t *testing.T, dir string) []discoveredCase {
	t.Helper()
	fset := token.NewFileSet()
	var found []discoveredCase
	for _, path := range taggedMutationFiles(t, dir) {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		bodies := map[string]string{}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			bodies[fn.Name.Name] = string(src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			body := bodies[fn.Name.Name]
			runner := runnerCalled(fn)
			nullControl := fn.Name.Name
			if !strings.Contains(body, "null control") {
				nullControl = runner
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				name, ok := fieldString(lit, "name")
				if !ok {
					return true
				}
				gate, ok := fieldString(lit, "gate")
				if !ok {
					gate = runner
				}
				found = append(found, discoveredCase{
					name:        name,
					test:        fn.Name.Name,
					gate:        gate,
					nullControl: nullControl,
					literals:    stringLiterals(lit),
					file:        filepath.Base(path),
				})
				return false // a nested literal belongs to this case
			})
		}
	}
	return found
}

// runnerCalled names the run* function a test hands its cases to.
func runnerCalled(fn *ast.FuncDecl) string {
	name := ""
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || !strings.HasPrefix(id.Name, "run") || name != "" {
			return true
		}
		name = id.Name
		return true
	})
	return name
}

// fieldString reports the value of a string-valued field of a composite
// literal, following string concatenation.
func fieldString(lit *ast.CompositeLit, field string) (string, bool) {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || key.Name != field {
			continue
		}
		s := stringLiterals(kv.Value)
		if s == "" {
			return "", false
		}
		return s, true
	}
	return "", false
}

// stringLiterals concatenates every string literal in a node, in order.
func stringLiterals(n ast.Node) string {
	var b strings.Builder
	ast.Inspect(n, func(n ast.Node) bool {
		if bl, ok := n.(*ast.BasicLit); ok && bl.Kind == token.STRING {
			s, err := strconv.Unquote(bl.Value)
			if err != nil {
				return false
			}
			b.WriteString(s)
		}
		return true
	})
	return b.String()
}

// TestMutationManifestIsTheTaggedSuite is the untagged topology gate. The
// tagged mutation suite is not built by the ordinary command, so this is the
// only thing that notices when a case is added, removed, or renamed there.
func TestMutationManifestIsTheTaggedSuite(t *testing.T) {
	found := discoverMutationCases(t, ".")
	if len(found) == 0 {
		t.Fatal("no tagged mutation cases were found, so this gate is asserting nothing: the tagged files are missing or no longer carry the swiftgenmutation tag")
	}

	byName := map[string][]discoveredCase{}
	for _, c := range found {
		byName[c.name] = append(byName[c.name], c)
	}
	recorded := map[string]manifestEntry{}
	for _, e := range mutationManifest {
		if _, dup := recorded[e.name]; dup {
			t.Errorf("the manifest records %q twice, so one of the two records nothing", e.name)
		}
		recorded[e.name] = e
	}

	for _, e := range mutationManifest {
		cases := byName[e.name]
		if len(cases) == 0 {
			t.Errorf("the manifest records mutation %q in %s, but no such case is in the tagged source: it was deleted or renamed", e.name, e.test)
			continue
		}
		if len(cases) > 1 {
			t.Errorf("mutation %q appears %d times in the tagged source, want exactly once: a name that is not unique cannot be gated", e.name, len(cases))
			continue
		}
		c := cases[0]
		if c.test != e.test {
			t.Errorf("mutation %q is in %s, manifest says %s", e.name, c.test, e.test)
		}
		if c.gate != e.gate {
			t.Errorf("mutation %q names gate %q, manifest says %q", e.name, c.gate, e.gate)
		}
		if c.nullControl != e.nullControl {
			t.Errorf("mutation %q takes its null control from %q, manifest says %q", e.name, c.nullControl, e.nullControl)
		}
		if !strings.Contains(c.literals, e.anchor) {
			t.Errorf("mutation %q does not contain its recorded anchor %q, so the manifest is describing something the case no longer rewrites", e.name, e.anchor)
		}
		n := 0
		for _, other := range found {
			if strings.Contains(other.literals, e.anchor) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("the anchor recorded for %q appears in %d cases, want exactly 1: an anchor shared by two cases identifies neither", e.name, n)
		}
	}

	for _, c := range found {
		if _, ok := recorded[c.name]; !ok {
			t.Errorf("mutation %q in %s (%s) is not in the manifest: a tagged case the untagged suite does not know about is a case that can rot unnoticed", c.name, c.test, c.file)
		}
	}
}

// TestMutationNullControlsExist requires every function the manifest names as
// a null control to actually contain one. A manifest that pointed at a runner
// with no null control would record a check nobody performs.
func TestMutationNullControlsExist(t *testing.T) {
	sources := map[string]string{}
	for _, path := range taggedMutationFiles(t, ".") {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			sources[fn.Name.Name] = string(src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
		}
	}
	seen := map[string]bool{}
	for _, e := range mutationManifest {
		if seen[e.nullControl] {
			continue
		}
		seen[e.nullControl] = true
		body, ok := sources[e.nullControl]
		if !ok {
			t.Errorf("the manifest names %q as a null control, but no such function is in the tagged source", e.nullControl)
			continue
		}
		if !strings.Contains(body, "null control") {
			t.Errorf("%q is recorded as a null control but does not perform one", e.nullControl)
		}
	}
	if len(seen) == 0 {
		t.Fatal("the manifest names no null control at all")
	}
}

// blindTest records a tagged Test function that contributes no case to the
// manifest, with the number of case-table arms it carries and why they are
// invisible.
type blindTest struct {
	arms int
	why  string
}

// blindTests is the complement of mutationManifest: the tagged Test functions
// the manifest cannot see.
//
// discoverMutationCases reads a KEYED name field. A positional element --
// {"A: the struct constructor does not read x21", mutateGenFunc(...)} -- has
// no keys at all, so the only place the field name exists is the struct type,
// and the case is invisible to every check above. [blindArmsTotal] arms are
// not recorded, and nothing said so, because a manifest that gates what it
// can see satisfies its own completeness check. Both of the mutation tests
// that went red on 2026-09-11 are on this list.
//
// The counts here were wrong for a while in the direction that flatters: this
// comment said 95 when the table summed to 192. TestManifestSeesEveryTaggedTest
// now re-derives both the per-test arm counts and the total, so a number in
// this paragraph cannot drift from the table below it.
//
// Teaching discovery to read a positional element is three lines, and it is
// the wrong move by itself: those arms would then surface as unrecorded cases
// and the repair would be one manifest entry each, naming a gate, a null
// control and an anchor that a machine can only guess at. Those entries are worth
// having and are not worth generating. So this list sizes the debt instead --
// adding a blind arm is red, removing one is red, and a new blind test is red
// -- and each entry is a worklist item that says what shape has to be read.
var blindTests = map[string]blindTest{
	"TestURLComponentsURLGateMutants":                  {18, "positional table: eighteen URLComponents optional-result ABI and admission mutations; discovery cannot read the positional case names"},
	"TestFoundationURLResourceTagNamesAdmission":       {5, "positional table: five tagNames admission mutations; discovery cannot read the positional case names"},
	"TestFoundationURLResourceDatesMutationTeeth":      {5, "positional table: four semantic property, payload and ownership mutations plus one null control"},
	"TestFoundationURLQueryMethodsMutationTeeth":       {4, "positional table: three semantic argument, order and release mutations plus one null control"},
	"TestFoundationBookmarkRead":                       {17, "positional tables: thirteen admission negatives and four semantic/lifetime mutations; native passing control runs first"},
	"TestFoundationBookmarkWrite":                      {18, "positional tables: thirteen admission negatives and five semantic/lifetime mutations; native passing control runs before mutations"},
	"TestFoundationURLQueryArrayMutationTeeth":         {6, "positional table: five semantic optional-array, order and ownership mutations plus one null control"},
	"TestFoundationURLQueryItemMutationTeeth":          {5, "positional table: four semantic constructor, ownership and array-copy mutations and one null control"},
	"TestFoundationURLTextSetterMutationTeeth":         {4, "positional table: three semantic setter mutations and one null control, each completes 110 comparisons and 18 guards"},
	"TestURLComponentsURLMutationTeeth":                {3, "positional table: two semantic url(relativeTo:) mutations and one null control"},
	"TestV1FoundationURLDirectoryRelativeTo":           {2, "positional table: invert isDirectory or omit the base; both must cause a value mismatch after 12 comparisons and three guards"},
	"TestFoundationURLSetResourceValues":               {10, "positional arms mutate the generated resource-values caller: six semantic controls, three unscreened controls, and one null control"},
	"TestAexThrowingInitTeeth":                         {7, "positional []struct{name, mutated}: seven rewrites of the throwing-initializer thunk, struct and class"},
	"TestAexThrowingReceiverTeeth":                     {4, "positional []struct{name, mutated}: four rewrites of the throwing-receiver error path"},
	"TestBindingBridgeGeneratedConsumer":               {9, "positional []struct{name, receipt, work, want}: nine consumer arms, each a receipt the generated binding must produce"},
	"TestDirectReceiverInitializer":                    {3, "positional []struct{name, source, want}: three initializer sources and the binding each must yield"},
	"TestFoundationDataSDKRoundTrip":                   {18, "positional []struct{name, work, want}: eighteen Data round trips, the largest blind table in the suite"},
	"TestFoundationStaticSDKRoundTrip":                 {5, "positional []struct{name, mutated}: five rewrites of the static-member call path"},
	"TestFoundationURLOwnedPropertySDKRoundTrip":       {15, "positional []struct{name, work}: fifteen owned-property reads on URL"},
	"TestFoundationURLValueChainSDKRoundTrip":          {8, "positional []struct{name, want, mutated}: eight value-chain arms; the test went red on 2026-09-11"},
	"TestGeneratedAsyncComposition":                    {4, "positional []struct{name, replacement, failure}: four async composition rewrites and the failure each must cause"},
	"TestRmwReceiverWidenTeeth":                        {3, "positional []struct{name, mutated}: three read-modify-write widening rewrites"},
	"TestS1StringSetterGeneratedConsumer":              {3, "positional []struct{name, receipt, wantOK}: three String setter arms, one of them a negative"},
	"TestS2GeneratedStringStress":                      {4, "positional []struct{name, receipt, fail}: four String stress arms"},
	"TestSelectedNonfrozenStructGeneratedSourceBuilds": {2, "positional []struct{name, old, new}: two source rewrites of a selected nonfrozen struct"},
	"TestSymbolResolutionRoundTrip":                    {3, "positional []struct{name, mutated}: three symbol-resolution rewrites"},
	"TestSymbolsFactoryOracle":                         {7, "positional []struct{name, test, env, mismatches}: seven oracle arms, each an environment and the mismatches it must report"},

	// Not a case table. It is named Teeth and carries none, which the rule
	// below treats as suspicious by default, so it is recorded here rather
	// than excepted by a naming rule that would also excuse a real one.
	"TestSwiftgenMutationSuiteOptInTeeth": {0, "the opt-in gate: it runs TestSwiftgenMutationSuite in a child process and requires it to SKIP without SWIFTGO_MUTATION, so it has no arms to record"},
}

// taggedTest is one tagged Test function, counted two ways.
type taggedTest struct {
	name string
	file string
	// discovered is the number of cases discoverMutationCases finds in it.
	discovered int
	// arms is the number of case-table elements it finds that discovery
	// cannot read: an element of a slice of structs whose type declares a
	// name field, written without keys. The difference between the two is
	// exactly what the manifest is blind to.
	arms int
}

// taggedTests counts both populations for every tagged Test function.
func taggedTests(t *testing.T, dir string) []taggedTest {
	t.Helper()
	discovered := map[string]int{}
	for _, c := range discoverMutationCases(t, dir) {
		discovered[c.test]++
	}
	fset := token.NewFileSet()
	var out []taggedTest
	for _, path := range taggedMutationFiles(t, dir) {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			out = append(out, taggedTest{
				name:       fn.Name.Name,
				file:       filepath.Base(path),
				discovered: discovered[fn.Name.Name],
				arms:       blindArms(fn),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// blindArms counts the case-table elements in fn that discovery cannot read.
//
// A table qualifies only when its element type declares a field called name:
// that is what makes it a case table rather than an input table, and it is
// the difference between TestFoundationDataSDKRoundTrip, whose eighteen arms
// are mutation cases, and TestScalarReceiverPropertyAdmissions, whose
// []struct{swiftType, goType, wantOK} is eighteen admission inputs and not a
// case at all. Counting by shape alone reports the second as debt.
func blindArms(fn *ast.FuncDecl) int {
	n := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		lit, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		at, ok := lit.Type.(*ast.ArrayType)
		if !ok {
			return true
		}
		st, ok := at.Elt.(*ast.StructType)
		if !ok {
			return true
		}
		named := false
		for _, f := range st.Fields.List {
			for _, id := range f.Names {
				if id.Name == "name" {
					named = true
				}
			}
		}
		if !named {
			return true
		}
		for _, elt := range lit.Elts {
			el, ok := elt.(*ast.CompositeLit)
			if !ok {
				continue
			}
			if _, keyed := fieldString(el, "name"); !keyed {
				n++
			}
		}
		return true
	})
	return n
}

// TestManifestSeesEveryTaggedTest is the complement gate. Every check above
// starts from the cases discovery found, so all of them are satisfied by a
// manifest that records exactly what the manifest can see. This one starts
// from the tagged Test functions instead, and accounts for every case-table
// arm in each: an arm is either discovered, and so gated above, or named in
// blindTests.
//
// It reads the blind count for every test, not only for the ones that
// contribute nothing. A test whose table mixes keyed and positional elements
// is half visible, and a gate that stopped at the first discovered case would
// pass it -- which is this file's own failure mode, one level up. There is no
// such table today; the check is what keeps it that way.
func TestManifestSeesEveryTaggedTest(t *testing.T) {
	tests := taggedTests(t, ".")
	if len(tests) == 0 {
		t.Fatal("no tagged Test functions were found, so this gate is asserting nothing: the tagged files are missing or no longer carry the swiftgenmutation tag")
	}
	seen := map[string]bool{}
	for _, tc := range tests {
		seen[tc.name] = true
		b, listed := blindTests[tc.name]

		// Every blind arm is accounted for, whether or not the test
		// also contributes a case the manifest can see. Reading the
		// arm count only when discovered is zero would let a table
		// that mixes keyed and positional elements hide the
		// positional half behind the first keyed one, which is the
		// same shape of hole this gate exists to close.
		if tc.arms > 0 {
			if !listed {
				t.Errorf("%s (%s) carries %d case-table arms the manifest cannot see, and contributes %d it can.\n"+
					"\tRecord each blind arm in mutationManifest, or name the test in blindTests with its arm count and why discovery misses it.",
					tc.name, tc.file, tc.arms, tc.discovered)
				continue
			}
			if b.arms != tc.arms {
				t.Errorf("%s carries %d blind arms, blindTests records %d: an arm was added or removed where the manifest cannot see it.\n\t%s",
					tc.name, tc.arms, b.arms, b.why)
			}
			continue
		}

		// No blind arms. A test named Teeth is expected to carry a
		// case table, so one that contributes nothing at all is still
		// a finding.
		if tc.discovered == 0 && strings.HasSuffix(tc.name, "Teeth") {
			if !listed {
				t.Errorf("%s (%s) is named Teeth, contributes no case to the manifest, and carries no case table at all.\n"+
					"\tGive it one, or name it in blindTests with the reason it has none.", tc.name, tc.file)
			}
			continue
		}

		if listed {
			t.Errorf("%s has nothing the manifest cannot see: it contributes %d case(s) and carries 0 blind arms, so the blindTests entry now records nothing.\n\tDrop it.",
				tc.name, tc.discovered)
		}
	}
	blindArms := 0
	for name, b := range blindTests {
		blindArms += b.arms
		if !seen[name] {
			t.Errorf("blindTests records %s, but no such tagged Test function exists: it was deleted or renamed, and the entry now records nothing.\n\t%s", name, b.why)
		}
	}

	// The blind-arm total is written down as well as summed because the
	// comment on blindTests quotes it, and a number quoted in prose next to a
	// number derived from source goes stale silently -- this file carried
	// "95 more are not" against a real 192 for long enough that nobody
	// noticed. Quoting the constant makes the prose fail with the check.
	if blindArms != blindArmsTotal {
		t.Errorf("blindTests sums to %d blind arms, blindArmsTotal says %d.\n"+
			"\tUpdate the constant and the sentence on blindTests that quotes it.", blindArms, blindArmsTotal)
	}

	discovered := 0
	for _, tc := range tests {
		discovered += tc.discovered
	}
	t.Logf("tagged tests=%d manifest entries=%d discovered cases=%d blind tests=%d blind arms=%d",
		len(tests), len(mutationManifest), discovered, len(blindTests), blindArms)
}

// blindArmsTotal is the number of case-table arms the manifest cannot see,
// summed over [blindTests]. TestManifestSeesEveryTaggedTest re-derives it from
// the table and from source, so it cannot drift from either.
const blindArmsTotal = 192
