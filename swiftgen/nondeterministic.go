package swiftgen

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
// coverage through the hash differential, where [receiverHashIsProcessLocal]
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

// receiverValueIsProcessLocal reports whether constructing a receiver of
// typeName reads the clock or process randomness, so that the oracle process
// and the test process hold different values before any property is read. It
// names the same types as [receiverHashIsProcessLocal], which states the same
// fact about the same constructors for the hash differential.
func receiverValueIsProcessLocal(typeName string) bool {
	return receiverHashIsProcessLocal(typeName)
}

// staticPropertyIsUndifferentiated reports whether the row reading property
// off the static member name of receiver compares two unshared inputs.
func staticPropertyIsUndifferentiated(receiver, name, property string) bool {
	return processLocalValueName(receiver, name) || clockRelativeProperty(property)
}

// receiverPropertyIsUndifferentiated reports whether the row reading property
// off a constructed receiver of typeName compares two unshared inputs.
func receiverPropertyIsUndifferentiated(typeName, property string) bool {
	return receiverValueIsProcessLocal(typeName) || clockRelativeProperty(property)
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
		return !receiverPropertyIsUndifferentiated(receiver.TypeName, property.Name)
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
