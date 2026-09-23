package swiftgen

import "regexp"

// A differential compares a Go binding against the same declaration compiled
// into a SEPARATE oracle process, on identical arguments, and requires the two
// to print the same value. That comparison says something about the binding
// only when the declaration computes a function of its arguments. A
// declaration whose value comes from the clock or from process randomness
// computes a function of WHEN and WHERE it ran instead, so the two sides are
// not two computations of one value: they are two processes reporting their
// own unrelated state, and equality between them is not a property the binding
// can have. This is the same shape [bindingReadsAmbientThreadState] names for
// a thread read, and the same answer to it.
//
// Measured at b128b90, example/localefacts/internal/foundation's
// TestDifferential reported 35 such rows across ten declarations:
//
//	Date.timeIntervalSince1970          Go = 1789157959.593723, Swift = 1789157959.5670729
//	UUID.uuidString                     Go = 1FBA8519-..., Swift = C4885ECE-...
//	distantFuture.timeIntervalSinceNow  Go = 62303053240.41579, Swift = 62303053240.451614
//
// The rows divide by WHICH input is unshared, and the division is not the
// obvious one. It is not enough to name the types built from the clock,
// because distantFuture and distantPast are fixed points in time whose
// timeIntervalSince1970 agrees exactly and is real evidence; it is their
// timeIntervalSinceNow that cannot agree, because the property itself is
// relative to the moment of the call. Both conditions are therefore checked,
// and each alone is sufficient.
//
// These rows are dropped from the differential rather than inverted into a
// Disagree control. Disagreement is an invariant for a 128-bit Hasher seed and
// for a thread identity, which is why those cases assert it; it is NOT an
// invariant for a clock read. Date().timeIntervalSinceNow is approximately
// zero in both processes by construction -- the Swift side printed exactly
// 0.0 against Go's -9.5367431640625e-07 -- so requiring the two to differ
// would fail whenever they happen to round alike. UUID keeps its Disagree
// coverage through the hash differential, where [Generator.receiverIsProcessLocal]
// already routes it.

// clockRelativeProperty reports whether reading property yields a value
// measured from the moment of the call. Such a property answers a different
// question in each process however fixed its receiver is.
func clockRelativeProperty(name string) bool {
	return name == "timeIntervalSinceNow"
}

// processLocalValueName reports whether a Foundation static member of receiver
// names a value read from the clock when it is touched. Date.now is the corpus
// case; distantFuture and distantPast are deliberately absent, because they
// name fixed points in time and their non-relative properties agree.
func processLocalValueName(receiver, name string) bool {
	if !foundationDateReceiver(receiver) {
		return false
	}
	return name == "now"
}

// foundationDateReceiver reports whether spelling names Foundation.Date, with
// or without its module. A .swiftinterface prints the qualified form and a
// generated sample prints the bare one, and both reach these predicates.
func foundationDateReceiver(spelling string) bool {
	return spelling == "Foundation.Date" || spelling == "Date"
}

// ambientSwiftValue matches a Swift expression whose value is read from the
// clock or drawn from the system random generator rather than computed from
// anything the caller supplied. Each alternative is a whole nullary call, and
// the boundary matters: Foundation.Date() is one of these and MyDate() is not.
//
// The same types spelled WITH arguments are deliberately absent. UUID(uuidString:)
// parses the string it is handed and Date(timeIntervalSince1970:) converts the
// number it is handed; two processes given the same literal hold the same value,
// and comparing them is real evidence about the binding.
//
// timeIntervalSinceNow is the exception, and it is the one argument list here.
// The number the caller supplies is an OFFSET from the moment of the call, so
// the value still differs between the oracle process and the test process --
// the same fact clockRelativeProperty records about reading the property.
// Nothing needed this until the differential began building one receiver per
// constructor: Date's primary is the nullary Date(), so every row of the
// receiver was already routed out before any arm existed. Measured 2026-09-19,
// with the arm and without this alternative, the Date[WithTimeIntervalSinceNow]
// rows disagreed with the oracle by about 0.15s -- the gap between the two
// processes -- on every row of both timeIntervalSince1970 and
// timeIntervalSinceReferenceDate.
var ambientSwiftValue = regexp.MustCompile(`\b(?:DateInterval|Date|UUID)\(\)|\b(?:DateInterval|Date)\(timeIntervalSinceNow:`)

// swiftExprReadsAmbientState reports whether expr builds any part of its value
// from the clock or from process randomness.
func swiftExprReadsAmbientState(expr string) bool {
	return ambientSwiftValue.MatchString(expr)
}

// receiverIsProcessLocal reports whether the value the differential builds for
// this receiver comes from the clock or from process randomness, so that the
// oracle process and the test process hold different values before any member
// is touched.
//
// The question is about the CONSTRUCTION, not about the type. Foundation
// answers it both ways for one spelling: UUID() draws from the system
// generator, while UUID(uuidString:) parses the string it is handed. A
// predicate reading only the name "UUID" must answer one of the two wrongly,
// and it answers the deterministic one wrongly -- every row of a
// UUID(uuidString:) binding leaves TestDifferential for the liveness test,
// which carries no expectation, and the differential is left comparing
// nothing.
//
// So the question is put to the expression the oracle actually compiles, which
// is the expression the rows already carry. Whatever builds the receiver --
// an initializer and its sample schedule, or a SwiftReceiverFactories override
// -- is in that string, and an ambient read is visible there or it is not
// there at all. Every row is asked, because the routing is per receiver: one
// ambient row makes the whole set unshared.
func (g *Generator) receiverIsProcessLocal(receiver ReceiverBinding) bool {
	for row := 0; row < g.receiverSampleRows(receiver); row++ {
		if swiftExprReadsAmbientState(g.receiverSwiftExpr(receiver, g.receiverSwiftArgs(receiver, row))) {
			return true
		}
	}
	return false
}

// hashRowIsProcessLocal reports whether a hash row of receiver, called with
// goArgs, hashes a value that differs between two processes, and so must
// disagree with the oracle however the Hasher was seeded.
//
// The routing above is per receiver, and a hash row is stricter than a
// liveness row: it asserts disagreement even under one seed. A non-finite
// argument absorbs the clock. Date(timeIntervalSinceNow: .infinity) is the
// same infinite date in every process, and a NaN offset the same NaN date,
// so under SWIFT_DETERMINISTIC_HASHING their hashes agree -- measured
// 2026-09-22, rows 4 and 5 of Date[WithTimeIntervalSinceNow]. Those rows
// hash a shared value and belong with the rows that do.
func (g *Generator) hashRowIsProcessLocal(receiver ReceiverBinding, goArgs string) bool {
	return g.receiverIsProcessLocal(receiver) && !nonFiniteGoArgs(goArgs)
}

// staticPropertyIsUndifferentiated reports whether the row reading property
// off the static member name of receiver compares two unshared inputs.
func staticPropertyIsUndifferentiated(receiver, name, property string) bool {
	return processLocalValueName(receiver, name) || clockRelativeProperty(property)
}

// receiverPropertyIsUndifferentiated reports whether the row reading property
// off this constructed receiver compares two unshared inputs.
func (g *Generator) receiverPropertyIsUndifferentiated(receiver ReceiverBinding, property string) bool {
	return g.receiverIsProcessLocal(receiver) || clockRelativeProperty(property)
}

// receiverPropertyIsEmitted reports whether the verify file emits a
// swiftVerify helper for this property of this receiver.
//
// The verify file is built by two separate walks over receiver.Properties: one
// emits the helper that reads the property through the Go binding, the other
// emits the rows that call it. A helper no row calls is dead generated code,
// and an unused package-level func is exactly what go vet does not report, so
// nothing fails and the file still looks like the coverage is there. Both
// walks ask this question instead of each repeating the conditions.
//
// Being undifferentiated does not answer no: those rows move to the liveness
// test, which calls the same helper. See emitUndifferentiatedLiveness.
func (g *Generator) receiverPropertyIsEmitted(receiver ReceiverBinding, property PropertyBinding) bool {
	if g.hasExternalPropertyOracle(property) {
		return false
	}
	if property.Name == "hashValue" {
		// A throwing initializer renders "ok:" and "threw" on the
		// Swift side alone, which no hash row matches, so the hash
		// rows stay out and nothing calls the helper.
		return !receiver.InitThrows
	}
	if property.ValueResult != "" {
		// An owned-value property is read through a witness helper per
		// scalar, and the liveness test does not reach two indirect
		// results deep, so an undifferentiated one emits nothing.
		return !g.receiverPropertyIsUndifferentiated(receiver, property.Name)
	}
	return true
}

// staticValuePropertyIsEmitted answers for the static-member walk what
// receiverPropertyIsEmitted answers for the receiver walk, and for the same
// reason: the helper and the rows come from two separate walks.
func (g *Generator) staticValuePropertyIsEmitted(bind Binding, property PropertyBinding) bool {
	if g.hasExternalPropertyOracle(property) || property.ValueResult != "" {
		// An owned-value property of a value result is two indirect
		// results deep; its witness rows are emitted for the receiver.
		return false
	}
	return true
}
