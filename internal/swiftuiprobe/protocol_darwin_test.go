//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// T35 hands the Swift runtime a protocol descriptor no compiler produced, and
// asks for something only that descriptor can answer.
//
// The rung matters because the two structures before it stopped short of it.
// T33 built a witness table for a compiler's protocol; T34 built the conforming
// type. The protocol descriptor was the last borrowed thing, and it is the one
// whose contents are hardest to prove were read: conformance lookup compares
// protocol descriptors by ADDRESS
// (swift/stdlib/public/runtime/ProtocolConformance.cpp:1030, :1070), so a probe
// that registers a conformance and gets a table back has shown only that a
// pointer matched a pointer. A descriptor that is nothing but a cache key would
// pass that test, and pass it green.
//
// So nothing here is credited to a lookup succeeding. Every claim rides on a
// field of the protocol descriptor changing the runtime's ANSWER:
//
//   - NumRequirements decides whether swift_getWitnessTable instantiates at all
//     or hands the pattern straight back (Metadata.cpp:6436-6467, :6822), and
//     separately decides the bound the out-of-bounds check rejects against
//     (:6602-6606). Two independent readings of one uint32.
//   - Each row's DefaultImplementation is what fills a slot the conformance left
//     null (:6620-6629).
//
// WHAT IS NOT SHOWN HERE, and it is larger than at the two rungs before. Swift
// SOURCE cannot name a Go-built protocol: `func f<T: P>` and `x as? P` bind P at
// compile time, and closing that would need generated Swift source or a
// project-owned dylib, both of which are invariants. The consumer at this rung
// is therefore libswiftCore — compiler-produced C++ that has never seen these
// bytes, and independent of Go, but a weaker witness than the Swift extension
// body that dispatched in T33 and T34.
//
// Nothing here emits into an object file either. Every byte is written at run
// time into anonymous memory and handed to the runtime through calls.
//
// These tests register conformances, so under the standing rule — anything that
// mutates process-global runtime state stays uncommitted for review — this file
// is not committable.

// protoRegister registers the scene's conformance and returns the witness table
// the runtime hands back for the scene's type.
//
// The pre-registration question is what makes the answer mean anything: the
// same lookup runs first and has to come back nil, so a table afterwards is
// this record and not a coincidence. The compiler's protocol is asked about too,
// before and after, and has to stay nil — a scratch type must not acquire a
// conformance to SwiftwitnessyShapes because this file registered something.
func protoRegister(t *testing.T, f confFixture, sc scratchScene) uintptr {
	t.Helper()
	ask := func(protocol uintptr) uintptr {
		r, err := swiftcall.Invoke(f.conformsFn, 0, 0,
			[]swiftcall.Arg{swiftcall.Int(sc.ty.metadata), swiftcall.Int(protocol)})
		if err != nil {
			t.Fatalf("swift_conformsToProtocol: %v", err)
		}
		return r.R1
	}
	if got := ask(sc.prot.desc); got != 0 {
		t.Fatalf("pre-registration conformance to the scratch protocol = %#x, want nil", got)
	}
	if got := ask(f.protocol); got != 0 {
		t.Fatalf("pre-registration conformance to the compiler's SwiftwitnessyShapes = %#x, want nil", got)
	}

	if _, err := swiftcall.Invoke(f.registerFn, 0, 0,
		[]swiftcall.Arg{swiftcall.Int(sc.conf.record), swiftcall.Int(sc.conf.record + 4)}); err != nil {
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}

	table := ask(sc.prot.desc)
	if table == 0 {
		t.Fatal("post-registration conformance to the scratch protocol is nil")
	}
	if got := ask(f.protocol); got != 0 {
		t.Fatalf("the scratch type now conforms to the compiler's SwiftwitnessyShapes (%#x); the wrong protocol is answering", got)
	}
	return table
}

// TestT35DefaultsInstalledFromGoProtocol is the measurement.
//
// The conformance offers a one-word pattern — the descriptor and nothing else —
// so every requirement slot of the instantiated table starts null. What fills
// them is the defaults loop at Metadata.cpp:6620-6629, reading
// getDefaultImplementation() out of a requirement row written here.
//
// Three things have to hold together before the numbers mean anything, and the
// first is the gate:
//
//  1. The table the runtime returns must NOT be the pattern. If it were, the
//     verbatim path at :6822 ran, nothing was instantiated, and nothing read
//     the protocol at all — the failure that would otherwise look identical to
//     success.
//  2. The installed words must match the three implementations ELEMENT-WISE.
//     They are three distinct functions, not one function with an index, so a
//     runtime that filled every slot with one address fails.
//  3. Those addresses must appear nowhere in the conformance's bytes. They are
//     in the protocol's requirement rows, as relative offsets, and nowhere
//     else.
func TestT35DefaultsInstalledFromGoProtocol(t *testing.T) {
	f := confLoad(t)
	const n = 3
	defaults := make([]uintptr, n)
	for i := range defaults {
		defaults[i] = protoDefaultImpl(i)
	}

	sc := buildScratchScene(t, "GoDefaultsConformer",
		protoSpec{Name: protoScratchName(), Defaults: defaults},
		func(p scratchProtocol, ty metaType) scratchConfSpec {
			return scratchConfSpec{
				Protocol:              p.desc,
				TypeDesc:              ty.desc,
				RequiresInstantiation: true,
			}
		})
	if sc.conf.words != 1 {
		t.Fatalf("pattern is %d words, want 1; every requirement slot must start null", sc.conf.words)
	}
	for i, d := range defaults {
		if protoBlockHolds(sc.conf.record, sc.conf.end, d) {
			t.Fatalf("implementation %d (%#x) appears in the conformance's bytes; an installed word equal to it would not name the protocol", i, d)
		}
	}
	t.Logf("scratch protocol %q at %#x: %d requirements, rows at %#x", protoScratchName(), sc.prot.desc, sc.prot.count, sc.prot.reqs)

	table := protoRegister(t, f, sc)

	if table == sc.conf.pattern {
		t.Fatalf("the runtime returned the pattern at %#x; nothing was instantiated and nothing read the protocol", table)
	}
	if got := confWitnessWord(table, 0); got != sc.conf.desc {
		t.Fatalf("instantiated table word 0 = %#x, want the conformance descriptor at %#x", got, sc.conf.desc)
	}
	got := make([]uintptr, n)
	for i := range got {
		got[i] = confWitnessWord(table, i+1)
	}
	for i := range got {
		if got[i] != defaults[i] {
			t.Fatalf("instantiated table slots %#x, want %#x (element-wise)", got, defaults)
		}
	}
	t.Logf("libswiftCore instantiated a %d-word table at %#x from a Go-built protocol; slots 1..%d hold %#x",
		n+1, table, n, got)

	// The installed words are live functions, not copied integers. This is Go
	// calling Go and is NOT evidence of a Swift consumer — the consumer at this
	// rung is the instantiator above. It is here because "the slot holds the
	// right address" and "the slot holds something callable" are two claims.
	protoResetCallRecord()
	for i := range got {
		r, err := swiftcall.Invoke(got[i], 0, 0, nil)
		if err != nil {
			t.Fatalf("call the witness installed in slot %d: %v", i+1, err)
		}
		if want := protoDefaultValue(i); int64(r.R1) != want {
			t.Fatalf("the witness installed in slot %d returned %d, want %d", i+1, int64(r.R1), want)
		}
		if protoDefaultCalls[i] != 1 {
			t.Fatalf("implementation %d ran %d times, want exactly 1", i, protoDefaultCalls[i])
		}
	}
}

// TestT35RequirementCountChangesPath is the measurement that cannot be passed by
// a descriptor the runtime only address-compares.
//
// doesNotRequireInstantiation (Metadata.cpp:6436) returns true only when the
// pattern's WitnessTableSizeInWords equals protocol->NumRequirements +
// WitnessTableFirstRequirementOffset (:6452-6456), and swift_getWitnessTable
// :6822 then hands the pattern back untouched. Every other condition in that
// function is held constant here: the requiresInstantiation bit is clear, there
// are no resilient witnesses, no instantiator and no private storage. So the
// branch is decided by one uint32 in a Go-built protocol descriptor.
//
// Both configurations lay out FOUR requirement rows and a four-word pattern.
// The only thing that differs is what NumRequirements says. With three, the
// runtime hands back the pattern by address. With four, it allocates, copies
// the three pattern witnesses, and fills the fourth slot from the fourth row's
// DefaultImplementation — a slot the pattern never mentioned.
//
// A single configuration would prove nothing here. The claim lives on the
// difference.
func TestT35RequirementCountChangesPath(t *testing.T) {
	f := confLoad(t)
	const rows = 4
	defaults := make([]uintptr, rows)
	for i := range defaults {
		defaults[i] = protoDefaultImpl(i)
	}
	// Pattern witnesses are distinct from every default, so a slot's contents
	// name where they came from.
	pattern := []uintptr{protoDefaultImpl(10), protoDefaultImpl(11), protoDefaultImpl(12)}

	build := func(t *testing.T, declared int) scratchScene {
		t.Helper()
		return buildScratchScene(t, fmt.Sprintf("GoCountConformer%d", declared),
			protoSpec{Name: protoScratchName(), Defaults: defaults, DeclaredCount: declared},
			func(p scratchProtocol, ty metaType) scratchConfSpec {
				return scratchConfSpec{
					Protocol:              p.desc,
					TypeDesc:              ty.desc,
					Pattern:               pattern,
					RequiresInstantiation: false,
				}
			})
	}

	var shapes [2]protoShape
	var tables [2]uintptr
	var scenes [2]scratchScene

	t.Run("NumRequirements matches the pattern", func(t *testing.T) {
		sc := build(t, 3)
		scenes[0], shapes[0] = sc, protoShapeOf(sc)
		table := protoRegister(t, f, sc)
		tables[0] = table
		if table != sc.conf.pattern {
			t.Fatalf("runtime returned %#x, want the pattern at %#x: with WitnessTableSizeInWords == NumRequirements+1 and nothing else set, doesNotRequireInstantiation must hold", table, sc.conf.pattern)
		}
		t.Logf("NumRequirements = 3, pattern = 4 words: the runtime returned the pattern itself at %#x", table)
	})

	t.Run("NumRequirements one past the pattern", func(t *testing.T) {
		sc := build(t, 4)
		scenes[1], shapes[1] = sc, protoShapeOf(sc)
		table := protoRegister(t, f, sc)
		tables[1] = table
		if table == sc.conf.pattern {
			t.Fatalf("runtime returned the pattern at %#x; incrementing NumRequirements did not change the path", table)
		}
		for i, want := range pattern {
			if got := confWitnessWord(table, i+1); got != want {
				t.Fatalf("instantiated slot %d = %#x, want the pattern's witness %#x", i+1, got, want)
			}
		}
		if got, want := confWitnessWord(table, 4), defaults[3]; got != want {
			t.Fatalf("instantiated slot 4 = %#x, want the fourth row's DefaultImplementation %#x; the pattern never mentioned this slot", got, want)
		}
		t.Logf("NumRequirements = 4, pattern = 4 words: the runtime instantiated a table at %#x and filled slot 4 from the protocol", table)
	})

	// The two configurations must differ in exactly one field. Comparing the
	// resolved shapes is what turns "only the count differs" from a claim about
	// the test's own source into something the test checks.
	if fmt.Sprint(shapes[0]) != fmt.Sprint(shapes[1]) {
		t.Fatalf("the two configurations differ in more than NumRequirements:\n A = %+v\n B = %+v", shapes[0], shapes[1])
	}
	a := *(*uint32)(unsafe.Pointer(scenes[0].prot.desc + protoNumReqs))
	b := *(*uint32)(unsafe.Pointer(scenes[1].prot.desc + protoNumReqs))
	if a != 3 || b != 4 {
		t.Fatalf("NumRequirements = %d and %d, want 3 and 4", a, b)
	}
	if tables[0] == 0 || tables[1] == 0 {
		t.Fatal("a subtest did not record its table")
	}
	t.Logf("one uint32 — NumRequirements %d vs %d — decided pattern-verbatim (%#x) vs instantiated (%#x)",
		a, b, tables[0], tables[1])
}

// TestT35NullRequirementIsSkipped is the first of the two controls the witness
// loop provides, and it is a control that returns rather than dies.
//
// Metadata.cpp:6598 skips a resilient witness whose requirement descriptor is
// null — "a requirement introduced in a later version of the protocol". Being
// skipped does not leave the slot null: the defaults loop at :6620 then fills it
// from the protocol. So the same conformance, with four bytes different, either
// installs the witness it offers or has it ignored in favour of the protocol's
// default.
//
// Both directions are required. Rejecting the poison is not enough on its own,
// because a runtime that ignored resilient witnesses entirely would also reject
// it; the in-bounds case is what shows the witness would have been installed.
func TestT35NullRequirementIsSkipped(t *testing.T) {
	f := confLoad(t)
	const n = 3
	defaults := make([]uintptr, n)
	for i := range defaults {
		defaults[i] = protoDefaultImpl(i)
	}
	poison := protoPoisonImpl()

	// Slot 2 of the table is requirement row 1; that is the slot the in-bounds
	// case aims at and the one the null case must see filled by the default.
	const aimed = 1

	run := func(t *testing.T, name string, pick func(scratchProtocol) uintptr) []uintptr {
		t.Helper()
		sc := buildScratchScene(t, name,
			protoSpec{Name: protoScratchName(), Defaults: defaults},
			func(p scratchProtocol, ty metaType) scratchConfSpec {
				return scratchConfSpec{
					Protocol:              p.desc,
					TypeDesc:              ty.desc,
					RequiresInstantiation: true,
					Resilient: []protoResilientWitness{{
						Requirement: pick(p),
						Impl:        poison,
					}},
				}
			})
		table := protoRegister(t, f, sc)
		if table == sc.conf.pattern {
			t.Fatalf("runtime returned the pattern at %#x; a resilient witness must force instantiation (Metadata.cpp:6444-6446)", table)
		}
		got := make([]uintptr, n)
		for i := range got {
			got[i] = confWitnessWord(table, i+1)
		}
		return got
	}

	var skipped, installed []uintptr
	t.Run("null requirement descriptor", func(t *testing.T) {
		skipped = run(t, "GoNullReqConformer", func(scratchProtocol) uintptr { return 0 })
		for i := range skipped {
			if skipped[i] != defaults[i] {
				t.Fatalf("with a null requirement descriptor the table holds %#x, want the protocol's defaults %#x", skipped, defaults)
			}
		}
		t.Logf("a null requirement descriptor was skipped; all %d slots came from the protocol", n)
	})

	t.Run("requirement descriptor in bounds", func(t *testing.T) {
		installed = run(t, "GoInBoundsReqConformer", func(p scratchProtocol) uintptr { return p.req(aimed) })
		for i := range installed {
			want := defaults[i]
			if i == aimed {
				want = poison
			}
			if installed[i] != want {
				t.Fatalf("with the requirement descriptor at row %d the table holds %#x, want slot %d to be the offered witness %#x and the rest the defaults", aimed, installed, aimed+1, poison)
			}
		}
		t.Logf("a requirement descriptor pointing at row %d installed the offered witness in slot %d", aimed, aimed+1)
	})

	if skipped == nil || installed == nil {
		t.Fatal("a subtest did not record its table")
	}
	if skipped[aimed] == installed[aimed] {
		t.Fatalf("slot %d holds %#x in both directions; the requirement pointer changed nothing", aimed+1, skipped[aimed])
	}
	t.Logf("four bytes — a null requirement pointer versus row %d — changed slot %d from %#x to %#x",
		aimed, aimed+1, skipped[aimed], installed[aimed])
}

// protoOOBReached is the child's progress line. It carries the two pointers the
// runtime is about to print back, so the parent asserts identity rather than
// "something aborted".
const protoOOBReached = "T35 out-of-bounds: genericTable="

// protoOOBSurvived is what the child prints if the lookup returns. A run that
// reaches this line has refuted the control rather than passing it.
const protoOOBSurvived = "T35 out-of-bounds: lookup returned "

// TestT35OutOfBoundsRequirementAborts is the second control, and it is a
// different branch from the first with a different behaviour. Two branches, two
// controls; neither stands for the other.
//
// Metadata.cpp:6602-6606 does not skip a requirement descriptor outside the
// bounds of the requirement array. It calls fatalError with a formatted message
// naming the generic witness table and the offending descriptor, which
// reportNow writes to stderr (RuntimeErrorReporting.cpp:359-360), reached
// through swift_reportError :404 (its reportNow call is :415) and fatalErrorv
// :420, which aborts at :429.
//
// That makes this control stronger than a fault would be. The runtime prints
// back two pointers this process chose, so the assertion is on identity, not on
// a signal. And the bound it rejects against is requirements.end(), computed
// from NumRequirements — so this is a second, independent reading of the same
// count the path test measures.
//
// The child lays out FOUR requirement rows and declares THREE. The address it
// offers is real memory inside its own layout either way: the control is about
// the declared bound, not about a wild pointer.
//
// Both directions run, because a control that only ever fires one way is not a
// control. Row three is one past requirements.end() and must abort; row two is
// the last valid row, differs by eight bytes, and must install and return. If
// only the aborting half ran, a runtime that rejected every resilient witness
// would pass it.
func TestT35OutOfBoundsRequirementAborts(t *testing.T) {
	child := func(t *testing.T, row int) []byte {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestT35OutOfBoundsRequirementAbortsChild$", "-test.timeout=300s")
		cmd.Env = append(os.Environ(), "SWIFTGO_T35_OOB=1", fmt.Sprintf("SWIFTGO_T35_OOB_ROW=%d", row))
		out, _ := cmd.CombinedOutput()
		if !bytes.Contains(out, []byte(protoOOBReached)) {
			t.Fatalf("child never reached a registered conformance naming requirement row %d:\n%s", row, out)
		}
		return out
	}
	pointers := func(t *testing.T, out []byte) (gwt, row string) {
		t.Helper()
		i := bytes.Index(out, []byte(protoOOBReached))
		line := string(bytes.SplitN(out[i+len(protoOOBReached):], []byte("\n"), 2)[0])
		if _, err := fmt.Sscanf(line, "%s row=%s", &gwt, &row); err != nil {
			t.Fatalf("child progress line %q: %v", line, err)
		}
		return gwt, row
	}

	t.Run("one past the declared count", func(t *testing.T) {
		out := child(t, 3)
		gwt, row := pointers(t, out)
		if bytes.Contains(out, []byte(protoOOBSurvived)) {
			t.Fatalf("the lookup returned instead of aborting; the runtime accepted a requirement descriptor past NumRequirements\n%s", out)
		}
		// The runtime's own diagnostic, with both pointers the child chose.
		want := fmt.Sprintf("generic witness table at %s contains out-of-bounds requirement descriptor %s", gwt, row)
		if !bytes.Contains(out, []byte(want)) {
			t.Fatalf("child did not abort with the runtime's out-of-bounds diagnostic naming its own pointers.\nwant substring: %s\ngot:\n%s", want, out)
		}
		t.Logf("libswiftCore rejected the descriptor at %s as outside the bounds of a %s-rooted requirement array, naming both pointers", row, gwt)
	})

	t.Run("the last row inside the declared count", func(t *testing.T) {
		out := child(t, 2)
		_, row := pointers(t, out)
		if bytes.Contains(out, []byte("out-of-bounds requirement descriptor")) {
			t.Fatalf("the runtime rejected a requirement descriptor inside the declared count\n%s", out)
		}
		if !bytes.Contains(out, []byte(protoOOBSurvived)) {
			t.Fatalf("child neither aborted nor completed the lookup\n%s", out)
		}
		t.Logf("the same layout with the descriptor eight bytes back, at %s, completed the lookup", row)
	})
}

func TestT35OutOfBoundsRequirementAbortsChild(t *testing.T) {
	if os.Getenv("SWIFTGO_T35_OOB") == "" {
		t.Skip("driven by TestT35OutOfBoundsRequirementAborts")
	}
	row := 3
	if v := os.Getenv("SWIFTGO_T35_OOB_ROW"); v != "" {
		if _, err := fmt.Sscanf(v, "%d", &row); err != nil {
			t.Fatalf("SWIFTGO_T35_OOB_ROW=%q: %v", v, err)
		}
	}
	f := confLoad(t)
	const rows = 4
	defaults := make([]uintptr, rows)
	for i := range defaults {
		defaults[i] = protoDefaultImpl(i)
	}
	sc := buildScratchScene(t, "GoOutOfBoundsConformer",
		protoSpec{Name: protoScratchName(), Defaults: defaults, DeclaredCount: 3},
		func(p scratchProtocol, ty metaType) scratchConfSpec {
			return scratchConfSpec{
				Protocol:              p.desc,
				TypeDesc:              ty.desc,
				RequiresInstantiation: true,
				Resilient: []protoResilientWitness{{
					Requirement: p.req(row),
					Impl:        protoPoisonImpl(),
				}},
			}
		})
	if sc.prot.count != 3 || sc.prot.rows != 4 {
		t.Fatalf("child laid out %d rows and declared %d, want 4 and 3", sc.prot.rows, sc.prot.count)
	}

	// Print before the call, so a child that died for any other reason fails the
	// parent instead of passing as the control.
	fmt.Fprintf(os.Stderr, "%s%#x row=%#x\n", protoOOBReached, sc.conf.gwt, sc.prot.req(row))
	os.Stderr.Sync()

	table := protoRegister(t, f, sc)
	fmt.Fprintf(os.Stderr, "%s%#x\n", protoOOBSurvived, table)
}
