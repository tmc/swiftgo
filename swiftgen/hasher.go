package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// hash(into: inout Swift.Hasher) on a bound receiver.
//
// Every Hashable conformance the SDK census sees declares one method of one
// shape, `public func hash(into hasher: inout Swift.Hasher)`, and the
// receiver path refused all 379 of them because their one parameter is an
// inout whose pointee is not a word. It is not a word: Swift.Hasher is a
// @frozen, BitwiseCopyable stdlib struct of nine words (Swift.swiftinterface:
// `internal var _core: Swift.Hasher._Core`, where _Core is a one-word
// _TailBuffer and an eight-word _State), and the caller's side of the call is
// three stdlib entry points around the callee's own:
//
//	Hasher.init()      $ss6HasherVABycfC        writes nine words through x8
//	T.hash(into:)      the receiver's symbol     x20 = self, x0 = &hasher
//	Hasher.finalize()  $ss6HasherV8finalizeSiyF  x20 = &hasher, Int in x0
//
// The generated Go method allocates and pins the nine words, runs the three
// calls in that order, and answers the Int. The storage size is a constant
// here and a measurement in the fixture (hasherxSize, hasherxAlignment): the
// hasher gate compares the two, so a constant the stdlib outgrows is a red
// gate rather than a buffer overrun.
//
// The seed is per process. Swift's Hasher reads SWIFT_DETERMINISTIC_HASHING
// once, when libswiftCore loads, and without it seeds every process with
// random bytes. Two processes therefore agree on finalize() for the same
// value only when both were started with that variable set, which is what
// the generated differential requires of itself and its oracle; without it
// the same rows must disagree, and that negative control is run by default.

const (
	// hasherStorageWords is the storage a Hasher occupies, in machine
	// words: MemoryLayout<Hasher>.size is 72 on arm64, measured by the
	// fixture's hasherxSize and compared in TestHasherStorageMeasured.
	hasherStorageWords = 9
	// hasherStorageAlign is MemoryLayout<Hasher>.alignment, which a
	// Go-allocated [hasherStorageWords]uintptr satisfies.
	hasherStorageAlign = 8

	hasherInitSymbol       = "$ss6HasherVABycfC"
	hasherFinalizeSymbol   = "$ss6HasherV8finalizeSiyF"
	hasherInitPlanName     = "HasherInit"
	hasherFinalizePlanName = "HasherFinalize"
)

// hasherInitPlan is Hasher.init(): a struct initializer whose nine-word
// result does not fit the four result registers and so is written through
// x8. The metatype self of a non-generic struct initializer is not read;
// x20 is left unwritten.
func hasherInitPlan() swiftcall.Plan {
	return swiftcall.Plan{
		Symbol:         hasherInitSymbol,
		Self:           swiftcall.SelfNone,
		IndirectResult: true,
	}
}

// hasherFinalizePlan is Hasher.finalize(): a __consuming method of a
// nine-word struct, whose self travels as an address in x20 like every
// receiver wider than the register file, answering an Int in x0.
func hasherFinalizePlan() swiftcall.Plan {
	return swiftcall.Plan{
		Symbol: hasherFinalizeSymbol,
		Self:   swiftcall.SelfPointer,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
}

// isHashInto reports whether d is the Hashable requirement's one shape: an
// instance method named hash with the single parameter `into: inout
// Swift.Hasher` and no result. A static, async, throwing or mutating spelling
// is not that requirement and is left to the other arms.
func isHashInto(d *swiftinterface.Decl) bool {
	return d.Kind == swiftinterface.KindFunc && d.Name == "hash" &&
		len(d.Params) == 1 && d.Params[0].InOut && d.Params[0].Label == "into" &&
		strings.TrimSpace(d.Params[0].Type) == swiftinterface.HasherInOutPointee &&
		len(d.Results) == 0 && !d.IsStatic && !d.IsAsync && !d.IsThrows && !d.IsMutating
}

// hashIntoMethodBinding binds hash(into:) as a Go method with no parameters
// that answers the finalized Int. The symbol is the declaration's own; the
// two stdlib symbols are shared by every such method in the package and are
// resolved once on the handle.
func (g *Generator) hashIntoMethodBinding(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string) (MethodBinding, bool) {
	fromExtension := d.Scope == swiftinterface.ScopeExtension
	module := g.manglingModuleOf(d)
	if fromExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return MethodBinding{}, false
	}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		NominalModule: gr.manglingModule,
		Name:          d.Name,
		Nominal:       typeName,
		NominalKind:   gr.kind,
		Params:        []string{"inout " + swiftinterface.HasherInOutPointee},
		Labels:        []string{"into"},
		// Reached from methodBinding with the same typeName, so it sees
		// the same nested receivers -- see the note on the literal there.
		TypeKinds: g.manglingTypeKinds(gr.manglingModule, typeName, []string{"inout " + swiftinterface.HasherInOutPointee}),
	})
	if err != nil || g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Result:         "int",
		HashInto:       true,
		FromExtension:  fromExtension,
		ManglingModule: module,
		Plan: swiftcall.Plan{
			Symbol: symbol,
			Self:   swiftcall.SelfPointer,
			// The inout address is one integer word in x0, the
			// placement B4 measured for every inout pointee.
			Args: planPlacements([]string{"int"}),
		},
	}, true
}

// packageUsesHashInto reports whether any receiver binds hash(into:), and so
// needs the two stdlib plans and symbols and the pinned storage.
func packageUsesHashInto(res *Result) bool {
	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if method.HashInto {
				return true
			}
		}
	}
	return false
}

// emitHashIntoMethod writes the Go method for one bound hash(into:).
func (g *Generator) emitHashIntoMethod(b *bytes.Buffer, pkg string, receiver ReceiverBinding, method MethodBinding, self string) {
	typeName := receiver.GoName
	fmt.Fprintf(b, "// %s calls %s.hash(into:) with a Hasher this method owns and answers\n", method.GoName, receiver.TypeName)
	fmt.Fprintf(b, "// Hasher.finalize(): the same Int Swift's own hashValue reads for this value\n")
	fmt.Fprintf(b, "// in this process. The seed is per process; two processes agree only when\n")
	fmt.Fprintf(b, "// both were started with SWIFT_DETERMINISTIC_HASHING set.\n")
	if method.FromExtension {
		fmt.Fprintf(b, "// It is declared in an extension of %s.\n", receiver.TypeName)
	}
	fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)
	fmt.Fprintf(b, "func (v *%s) %s() (int, error) {\n", typeName, method.GoName)
	b.WriteString("\tif err := v.check(nil); err != nil { return 0, err }\n")
	// The storage is this frame's, pinned for the three calls that read
	// and write it: Hasher.init() writes it through x8, the callee writes
	// through the inout address, and finalize() reads it through x20.
	fmt.Fprintf(b, "\thasher := new([%d]uintptr)\n", hasherStorageWords)
	b.WriteString("\tvar pinner runtime.Pinner\n\tpinner.Pin(hasher)\n\tdefer pinner.Unpin()\n")
	b.WriteString("\thasherAddr := uintptr(unsafe.Pointer(hasher))\n")
	fmt.Fprintf(b, "\tif _, err := %s.Execute(v.lib.%s, 0, hasherAddr, nil); err != nil { return 0, err }\n", planVar(hasherInitPlanName), symbolVar(hasherInitPlanName))
	fmt.Fprintf(b, "\tif _, err := %s.Execute(v.lib.%s, %s, 0, []swiftcall.Arg{swiftcall.Int(hasherAddr)}); err != nil { return 0, err }\n", planVar(typeName+method.GoName), symbolVar(typeName+method.GoName), self)
	fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, hasherAddr, 0, nil)\n", planVar(hasherFinalizePlanName), symbolVar(hasherFinalizePlanName))
	b.WriteString("\truntime.KeepAlive(v)\n\truntime.KeepAlive(hasher)\n")
	b.WriteString("\tif err != nil { return 0, err }\n")
	b.WriteString("\treturn int(result.R1), nil\n}\n\n")
}

// hashIntoSwiftExpr is the Swift side of a hash(into:) row: Swift's own
// Hasher, fed by the same declaration on the same value, finalized in the
// oracle process.
func hashIntoSwiftExpr(receiver ReceiverBinding, swiftArgs string) string {
	return hashIntoSwiftValueExpr(receiver, receiver.TypeName+"("+swiftArgs+")")
}

// A failable initializer's value is an Optional, and Optional is Hashable in
// its own right: its hash(into:) feeds a discriminator before the wrapped
// value, so it answers a different Int from the one the Go binding computes
// on the unwrapped receiver, under every seed. The row unwraps first and
// spells "nil" where there is no value, as the Go helper does.
func hashIntoSwiftValueExpr(receiver ReceiverBinding, value string) string {
	failable := receiver.differentialInitializer().Failable
	if failable && receiver.InitThrows {
		return "{ () -> String in do { guard let v = try " + value + " else { return \"nil\" }; var hasher = Hasher(); v.hash(into: &hasher); return \"ok:\\(hasher.finalize())\" } catch { return \"threw\" } }()"
	}
	if failable {
		return "{ () -> String in guard let v = " + value + " else { return \"nil\" }; var hasher = Hasher(); v.hash(into: &hasher); return \"\\(hasher.finalize())\" }()"
	}
	if receiver.InitThrows {
		return "{ () -> String in do { var hasher = Hasher(); let v = try " + value + "; v.hash(into: &hasher); return \"ok:\\(hasher.finalize())\" } catch { return \"threw\" } }()"
	}
	return "{ () -> Int in var hasher = Hasher(); " + value + ".hash(into: &hasher); return hasher.finalize() }()"
}

// emitHashIntoDifferential writes the generated package's hash(into:) test.
// cfg is the oracle configuration TestDifferential uses, verbatim, and cases
// the deterministic rows. nondetCases contains rows that depend on process-local
// randomness or time (e.g. UUID, Date clock values) which must differ across
// processes regardless of SWIFT_DETERMINISTIC_HASHING.
//
// The test decides its contract from hashSeedFromEnv, which TestMain reads
// before it sets SWIFT_DETERMINISTIC_HASHING for this process: when the run
// asked for a deterministic seed, deterministic rows must agree; when it did
// not, the oracle is given a per-process seed and every row must differ, which
// is the negative control that proves the rows compare a hash and not a
// constant. Any nondeterministic rows must differ in both regimes. Neither
// branch skips.
func emitHashIntoDifferential(b *bytes.Buffer, cfg, baseEnv, cases, nondetCases string) {
	b.WriteString("\n// TestHashIntoDifferential compares each bound hash(into:) against Swift's\n")
	b.WriteString("// own Hasher, fed by the same declaration on the same value, finalized in\n")
	b.WriteString("// the oracle process. Hasher is seeded per process, so the two agree only\n")
	b.WriteString("// when both processes were started with SWIFT_DETERMINISTIC_HASHING set,\n")
	b.WriteString("// and the oracle inherits this process's environment. Without it the same\n")
	b.WriteString("// rows must DISAGREE: that is the negative control, run by default, and it\n")
	b.WriteString("// is an assertion rather than a skip.\n")
	b.WriteString("func TestHashIntoDifferential(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tdeterministic := hashSeedFromEnv\n")
	b.WriteString("\tif deterministic {\n\t\tt.Log(\"SWIFT_DETERMINISTIC_HASHING is set: Go and Swift must agree\")\n\t} else {\n\t\tt.Log(\"SWIFT_DETERMINISTIC_HASHING is not set: Go and Swift must disagree on every row\")\n\t}\n")
	// TestMain fixed this process's seed so that a Set's iteration order
	// is the same here as in the oracle. The negative control needs the
	// two seeds to differ, so when the run did not ask for determinism the
	// oracle is given a per-process seed instead. The value is "0" and not
	// the empty string: libswiftCore parses the value, and an unparseable
	// one prints a warning on the oracle's stdout, which would land among
	// the expectations.
	fmt.Fprintf(b, "\tvar hashOracleEnv []string = %s\n", baseEnv)
	b.WriteString("\tif !deterministic {\n")
	b.WriteString("\t\thashOracleEnv = append(append([]string(nil), hashOracleEnv...), \"SWIFT_DETERMINISTIC_HASHING=0\")\n")
	b.WriteString("\t}\n")
	if cases != "" {
		b.WriteString("\tswiftgen.Verify(t, swiftgen.Config{\n")
		b.WriteString(cfg)
		b.WriteString("\t\tDisagree: !deterministic,\n")
		b.WriteString("\t}, []swiftgen.Case{\n")
		b.WriteString(cases)
		b.WriteString("\t})\n")
	}
	if nondetCases != "" {
		b.WriteString("\tif deterministic {\n")
		b.WriteString("\t\tt.Log(\"clock/random: rows verified to differ across processes as expected\")\n")
		b.WriteString("\t}\n")
		b.WriteString("\tswiftgen.Verify(t, swiftgen.Config{\n")
		b.WriteString(cfg)
		b.WriteString("\t\tDisagree: true,\n")
		b.WriteString("\t}, []swiftgen.Case{\n")
		b.WriteString(nondetCases)
		b.WriteString("\t})\n")
	}
	b.WriteString("}\n")
}
