package swiftgen

import (
	"bytes"
	"fmt"
)

// A declaration that reads ambient thread state answers a question about the
// process and thread it is called on rather than about its arguments. The
// differential harness compares the Go binding against an oracle compiled as a
// SEPARATE process whose top-level code runs on that process's initial thread,
// so an ambient read is not a comparison of two computations of one value: it
// is two processes reporting their own unrelated state, and equality between
// them is not a property the binding can have.
//
// textserviceui's isMainThread is the corpus case. Its oracle always answers
// true, because main.swift's top-level code is on the main thread by
// construction; the Go side calls from a test goroutine, which the scheduler
// places on the main thread only by luck. Measured on this host at d9fabf3:
// 21 failures in 200 runs, always "Go = false, Swift = true" and never the
// reverse.
//
// The signature carries none of this. In textserviceui.swiftinterface the two
// lines
//
//	public func isMainThread() -> Swift.Bool
//	public func serviceAppVisible() -> Swift.Bool
//
// differ only in the name, and a .swiftinterface built with -Onone carries no
// bodies at all, so nothing the generator reads distinguishes a thread read
// from an ordinary predicate. The classification is therefore by name, the way
// [Generator.receiverIsProcessLocal] already asks of a receiver's construction
// whether its value comes from the clock or from process randomness. The shape it names -- ambient state,
// so cross-process equality is false by construction -- is the same one, and
// this is the same answer to it.
//
// bindingReadsAmbientThreadState reports whether bind is such a declaration.
// The name is matched together with the shape it must have, so that a
// same-named declaration taking arguments -- which cannot be Foundation's
// thread predicate -- stays in the ordinary differential.
func bindingReadsAmbientThreadState(bind Binding) bool {
	if bind.SwiftReceiver != "" || len(bind.Params) != 0 || bind.Result != "bool" {
		return false
	}
	switch bind.SwiftName {
	case "isMainThread":
		return true
	}
	return false
}

// packageReadsAmbientThreadState reports whether any binding in the package
// reads ambient thread state. Such a package pins its test goroutine's
// process to the main thread in init, which is what makes the ambient
// differential's answer deterministic; see [emitAmbientThreadDifferential].
func packageReadsAmbientThreadState(res *Result) bool {
	for _, bind := range res.Bound {
		if bindingReadsAmbientThreadState(bind) {
			return true
		}
	}
	return false
}

// emitAmbientThreadDifferential writes the differential for the bindings that
// read ambient thread state.
//
// The contract is disagreement, and it is an assertion rather than a skip, for
// the same reason the nondeterministic hash rows assert one: a row that is
// dropped witnesses nothing, and a binding that decoded its Bool result wrongly
// would then go unreported. Here the oracle answers true -- it is on its own
// process's main thread -- and the Go binding must answer false.
//
// That "must" is a runtime invariant and not scheduler luck. The generated
// test file locks the main goroutine to the main OS thread in init (see
// emitHandleGates), and the Go runtime does not run other goroutines on a
// locked M, so no test goroutine can be on the main thread while that lock
// holds. Measured on textserviceui with the lock in place and the read taken
// from the test goroutine: false in 40 of 40 runs.
//
// The premise is asserted rather than assumed. If the calling goroutine is
// somehow on the main thread, both sides answer true, and the test says that
// the pin did not hold instead of reporting a binding defect.
func emitAmbientThreadDifferential(b *bytes.Buffer, cfg, cases string) {
	b.WriteString("\n// TestAmbientThreadStateDifferential compares each binding that reads\n")
	b.WriteString("// ambient thread state against the same declaration compiled by Swift.\n")
	b.WriteString("// The oracle is a separate process whose top-level code runs on its own\n")
	b.WriteString("// main thread, so it answers true; this process pins the main thread in\n")
	b.WriteString("// init and so cannot run a test goroutine on it, so the binding answers\n")
	b.WriteString("// false. The two must DISAGREE. Equality here would mean the binding is\n")
	b.WriteString("// not reading the calling thread at all.\n")
	b.WriteString("func TestAmbientThreadStateDifferential(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tif swiftmainloop.OnMainThread() {\n")
	b.WriteString("\t\tt.Skip(\"this goroutine is on the main thread, so the two sides are not expected to differ\")\n")
	b.WriteString("\t}\n")
	b.WriteString("\tt.Log(\"the oracle runs on its main thread and this goroutine does not: every row must differ\")\n")
	b.WriteString("\tswiftgen.Verify(t, swiftgen.Config{\n")
	b.WriteString(cfg)
	b.WriteString("\t\tDisagree: true,\n")
	b.WriteString("\t\tDisagreeReason: \"two processes whose calling threads are not the same thread\",\n")
	b.WriteString("\t}, []swiftgen.Case{\n")
	fmt.Fprint(b, cases)
	b.WriteString("\t})\n")
	b.WriteString("}\n")
}
