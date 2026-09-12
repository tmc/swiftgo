# B4 — inout and throws

Slice B4. Two conventions in which the value a caller cares about does not
travel where a caller would look for it.

An **inout** parameter is the address of the caller's storage, which the callee
writes through. A **throwing** call carries its error in x21, out of band, and
on the thrown path the ordinary result registers hold nothing.

Both fail the same way when they are got wrong, and it is this project's
specification section 3.2. Pass a value where an inout address goes and the
callee dereferences an integer. Skip the writeback and the caller reads its own
unchanged variable, which is a plausible number. Ignore x21 and a call that
threw returns whatever was left in x0 — measured, an uninitialised stack slot
at `-Onone` and the incoming argument for a Void-returning function — with no
fault and no error. Release the error box twice and the process dies later,
somewhere else.

Baseline: 0b3840f, tree clean. Toolchain: `swiftc --version` reports
`Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)`,
`Target: arm64-apple-macosx26.0`. Host: darwin/arm64, macOS 26.6.1.

## What landed

* **`swiftmangle`** emits the inout marker. `z` follows the parameter's own
  type and precedes the tuple separator, inside the parameter list, where `K`
  closes the whole function type and stands outside it. Gated in
  `swiftmangle/inout_test.go` against seven symbols read out of
  `nm -gU libswiftfixture.dylib`.
* **`swiftinterface`** stops reading the throws effect with a keyword scan.
  `declThrows` reads it at bracket depth zero and before the top-level arrow,
  which is the only way to tell the declaration's own effect from the effect of
  a function type it mentions. It also records `Decl.ThrowsType` and refuses a
  typed throw under a verdict of its own, `typed-throws`, because that is a
  different ABI.
* **`swiftinterface`** admits an untyped throwing *function* and admits an
  `inout` parameter whose pointee is one whole machine word of integer.
  Everything else on both axes is refused by name.
* **`swiftinterface`** records a throwing accessor from its accessor line. The
  keyword is not on the `var` line and the symbol does not carry `K`, so that
  line is the only place the fact appears.
* **`swiftcall.ArgSpec.InOut`**, a placement fact rather than a decoration.
  `Plan.Validate` holds it to one whole integer word in an argument register;
  `Plan.Execute` refuses a nil address.
* **`swiftcall.Plan.Throws`** became load-bearing. The trampoline already
  zeroed x21 before every call and read it back after every call; the plan now
  decides whether `Result.Err` reports it.
* **`swiftgen`** binds a throwing top-level function, with a value result or
  with none, and binds an inout of `Swift.Int`-shaped storage. A Void result is
  admitted only where the call answers something else: whether it threw, or
  what it wrote back.
* **`internal/fixture/fixture.swift`** gained five declarations and one error
  class: the non-trivial inout, an inout beside an ordinary parameter, the void
  throw, a counted void throw, and a throw whose payload has a deinit.

## The generated shape

```go
func (lib *Handle) IncrementScalarInout(a *int) error {
	if err := lib.check(); err != nil {
		return err
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	if a == nil {
		return fmt.Errorf("swiftfixture: IncrementScalarInout: parameter 0: nil inout storage")
	}
	p0io := [1]uintptr{uintptr(*a)}
	pinner.Pin(&p0io)
	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&p0io))))
	_, err := planIncrementScalarInout.Execute(lib.symIncrementScalarInout, 0, 0, args)
	if err != nil {
		panic(fmt.Sprintf("swiftfixture: IncrementScalarInout: %v", err))
	}
	*a = int(p0io[0])
	return nil
}

func (lib *Handle) SwifterrorxVoid(a int) error {
	...
	result, err := planSwifterrorxVoid.Execute(lib.symSwifterrorxVoid, 0, 0, args)
	...
	if result.Err != 0 {
		thrown := swiftruntime.ExtractError(result.Err)
		lib.runtime.ErrorRelease(result.Err)
		return fmt.Errorf("swiftfixture: SwifterrorxVoid: %w", thrown)
	}
	return nil
}
```

Three decisions in there are worth naming.

The buffer is this frame's, not the caller's variable. The caller's `*int` may
address a field of a larger object or a slice element, and the pin has to cover
exactly the word Swift writes. This is copy-in/copy-out, which is also what the
Swift compiler does for a non-addressable argument.

The writeback is after the throw check. Measured: on the thrown path a callee
leaves the caller's indirect result buffer untouched — a sentinel survives
intact — and there is no promise that a callee which threw finished writing
through an inout address either. A binding that copied back regardless would
hand the caller a value it has no evidence for, alongside an error.

The release is before the return, not deferred, and only on the path that has a
box. The Go caller may drop the error; nothing else would then run.

And `swift_errorRelease` is required at `Open` for a package with a throwing
binding. It is an *optional* symbol of `swiftruntime`'s binding, and
`(*Runtime).ErrorRelease` returns silently when it is absent — which for this
slice would be a leaked box on every thrown call with nothing anywhere to read.
The generated `Open` checks `lib.runtime.Missing()` and refuses, so the absence
is an error a caller sees rather than a leak nobody does.

## The writeback is emitted, not executed by swiftcall

`Plan.Execute` has no post-call copy-back loop and did not get one. The word in
the register is the address of storage the *caller* pinned, and the callee
writes into that storage directly; there is nothing for the executor to copy
back. What swiftcall owns is the marker and its validation — a plan whose
argument is an address is not the same plan as one whose argument is a value,
and before B4 the two serialized identically.

This is a real split and it is disclosed here rather than described as
"threaded through swiftcall" without qualification. The consequence is that
`ArgSpec.InOut` is enforced (kind, width, count, register) but the exactly-once
property of the copy-out lives in `swiftgen/emit_shape.go`
(`emitInOutWriteback`) and is gated by the M3 mutation below.

## Gates

Command 1, `go test -count=1 ./...`, exit 0 on this tree: 20 packages with
tests all `ok`, 2 with no test files, no `FAIL` line.

| gate | where | what it establishes |
| --- | --- | --- |
| `TestDifferential` | generated package | Swift's own answer for every accepted binding, six rows each. For a throwing or inout binding the Swift side is a closure expression: `{ () -> String in var a0 = 3; incrementScalarInout(&a0); return "ok:\(a0)" }()` and `{ () -> String in do { let r = try swifterrorxNative(0); return "ok:\(r)" } catch { return "threw" } }()`. Both paths are compared, not just one — the integer schedule for a throwing declaration is `0, -1, 3, -7, 11, -13` rather than `sampleInt`'s, because `sampleInt` is negative in row 1 and the same positive value in the other five, and never zero, so five of six rows would have taken the same branch and `swifterrorxNative` would never have been compared on a value it returns. |
| `TestB4ThrownErrorReleasedExactlyOnce` | generated package | 32 thrown calls destroy exactly 32 error boxes, counted by `SwifterrorxBoxed.deinitCount` in Swift. |
| `swifterrorxBoxedDeinits` differential rows | generated package | a bonus the differential gets for free, and a deliberate coupling: the Swift program and the Go run execute the same rows in the same order, so by the time this counter is read both sides have thrown three `SwifterrorxBoxed`. Swift's `do`/`catch` destroys three; Go must too. A Go binding that leaked would print `0` against Swift's `3`. It depends on `zz_b4_test.go` sorting after `swiftfixture_verify_test.go`, which is why the gate above exists as well and reads deltas rather than absolutes. |
| `TestB4SuccessfulCallReleasesNothing` | generated package | 32 successful calls destroy 0. |
| `TestB4VoidThrowDiscriminator` | generated package | threw-or-not for a call with no result register to read. |
| `TestB4InOutWritebackHappensOncePerCall` | generated package | 17 calls advance the caller's variable by exactly 17. |
| `TestB4InOutBesideAnOrdinaryArgument` | generated package | the address in x0 and the value in x1, in that order. |
| `TestB4InOutRejectsNilStorage` | generated package | a nil pointer is an error, not an address the callee dereferences. |
| `TestB4NonTrivialInOutDestroysTheOldValueExactlyOnce` | `swiftcall` | 8 assignments through an `inout NonTrivialValue` address run exactly 8 deinits, plus one for the final value. This is the non-trivial half of the matrix and the only place the destroy is observable. |
| `TestB4PlanThrowsGatesTheErrorRegister` | `swiftcall` | the same call, the same trampoline, reported and withheld by the plan. |
| `TestB4InOutPlanRules` | `swiftcall` | four unmeasured placements refused, one admitted, and a nil address refused at execution. |
| `TestB4DeclThrowsSeparatesTheDeclarationFromItsTypes` | `swiftinterface` | twelve rows, each carrying the `nm` symbol that decides it. |
| `TestB4TypedThrowsIsRefusedByName` | `swiftinterface` | `throws`, `throws(any Error)` and `throws(Never)` direct; `throws(E)` refused. |
| `TestB4ThrowingAccessorIsRecorded` | `swiftinterface` | `get throws` reaches the property. |
| `TestB4InOutAndThrowsSymbols` | `swiftmangle` | seven symbols from `nm`. |
| `TestB4ThrowingReceiverMethodIsRefusedByName` | `swiftgen` | the false-refusal hazard lifting the throws gate created. |
| `TestB0LedgerGate` | `swiftgen` | the regenerated ledger agrees with the generator. |

## Teeth

Command 2, `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`.

`TestB4InOutAndThrowsMutationTeeth` (`swiftgen/inoutthrows_teeth_darwin_test.go`).
Each case generates the package fresh, rewrites exactly one span (refusing to
run if the span is not unique), reads the file back off disk before believing
anything, and requires a **named** gate to have run and gone red. A build
failure, a vet failure or a skipped gate is rejected, not credited.

The null control runs first and requires not only that the unmutated package
passes but that each case's named gate is among the tests that passed in it.

| # | mutation | gate | outcome |
| --- | --- | --- | --- |
| M1 | the inout argument passed as the value instead of its address | `TestDifferential` | RED, fault |
| M2 | the throwing plan's error register suppressed (`Throws: true` dropped from `planSwifterrorxVoid`) | `TestB4VoidThrowDiscriminator` | RED, assertion |
| M3 | the inout writeback skipped (`*a = int(p0io[0])` → `_ = p0io`) | `TestB4InOutWritebackHappensOncePerCall` | RED, assertion |
| M4 | the thrown error released twice | `TestDifferential` | RED, fault |

Quoted output, `SWIFTGO_B4_TEETH_EVIDENCE=1 go test -count=1 -tags swiftgenmutation -run TestB4InOutAndThrowsMutationTeeth -v ./swiftgen/`:

```
=== RUN   TestB4InOutAndThrowsMutationTeeth/the_inout_argument_passed_as_the_value_instead_of_its_address
    EVIDENCE TestDifferential
        === RUN   TestDifferential
        SIGSEGV: segmentation violation
        .../swiftfixture_verify_test.go:756 +0x40a0
        FAIL	github.com/tmc/swiftgo/swiftgen/testdata/gen1629984318	2.296s

=== RUN   TestB4InOutAndThrowsMutationTeeth/the_throwing_plan's_error_register_suppressed
    EVIDENCE TestB4VoidThrowDiscriminator
        === RUN   TestB4VoidThrowDiscriminator
            zz_b4_test.go:96: SwifterrorxVoid(-1) error = <nil>, want threw = true
            zz_b4_test.go:96: SwifterrorxVoid(-1099511627776) error = <nil>, want threw = true
        --- FAIL: TestB4VoidThrowDiscriminator (0.00s)

=== RUN   TestB4InOutAndThrowsMutationTeeth/the_inout_writeback_skipped
    EVIDENCE TestB4InOutWritebackHappensOncePerCall
        === RUN   TestB4InOutWritebackHappensOncePerCall
            zz_b4_test.go:120: 17 calls of IncrementScalarInout(&v) left v = 41, want 58
        --- FAIL: TestB4InOutWritebackHappensOncePerCall (0.00s)

=== RUN   TestB4InOutAndThrowsMutationTeeth/the_thrown_error_released_twice
    EVIDENCE TestDifferential
        === RUN   TestDifferential
        SIGSEGV: segmentation violation
        .../swiftfixture_verify_test.go:756 +0x40a0
        FAIL	github.com/tmc/swiftgo/swiftgen/testdata/gen168314569	2.229s
```

M1 and M4 are caught by a fault rather than by an assertion, and that is
recorded as the weaker evidence it is: the runner logs which of the two
happened, and both cases reached `=== RUN   TestDifferential` before dying, so
neither is a build error being credited.

The four cases are registered in `swiftgen/mutationmanifest_test.go`, which is
built untagged and fails both directions — a tagged case not in the manifest,
and a manifest entry whose anchor is no longer in the tagged source.

The teeth never touch tracked files: each case generates a throwaway package
under `swiftgen/testdata/genNNNN` and removes it. That is asserted rather than
assumed — `liveTreeDigest` hashes every file of `swiftgen/` outside `testdata`
plus `internal/fixture/`, and the runner requires the digest to be unchanged
after each case. The live repository was also `git status`-checked after each
run and carries only the intended edits.

## Changed expectations

Nothing was deleted. Every entry below changed value.

**`swiftgen/swiftgen_darwin_test.go`**

* `wantAccepted` (the bound list) gained eight names: `IncrementScalarInout`,
  `SwifterrorxBoxed`, `SwifterrorxBoxedDeinits`, `SwifterrorxLocalized`,
  `SwifterrorxNative`, `SwifterrorxVoid`, `SwifterrorxVoidCounted`,
  `SwiftinoutxAddTo`.
* `wantIdentities` gained the same eight, spelled:
  `swiftfixture..incrementScalarInout:=Swift.Int#true`,
  `swiftfixture..swifterrorxNative:=Swift.Int#false->Swift.Int`,
  `swiftfixture..swifterrorxLocalized:=Swift.Int#false->Swift.Int`,
  `swiftfixture..swiftinoutxAddTo:=Swift.Int#true:amount=Swift.Int#false`,
  `swiftfixture..swifterrorxVoid:=Swift.Int#false`,
  `swiftfixture..swifterrorxVoidCounted:=Swift.Int#false`,
  `swiftfixture..swifterrorxBoxed:=Swift.Int#false->Swift.Int`,
  `swiftfixture..swifterrorxBoxedDeinits->Swift.Int`.
  The inout identity spelling is unchanged by admission: the `#true` suffix has
  always recorded the flag, so that line moved lists with the same text.
* `TestGenerateFixtureRefusals`: `{"swifterrorxNative", "throwing declaration"}`
  → `{"bump", "receiver parent is not a resilient struct"}`. The reason
  `Counter.bump` carries is its receiver's, not its throw's; the throwing-method
  refusal is exercised on its own in
  `TestB4ThrowingReceiverMethodIsRefusedByName`.
* `TestGenerateFixtureRefusals`: `{"incrementScalarInout", "inout parameter"}`
  → `{"swiftinoutxReplaceTracker", "inout parameter of type
  swiftfixture.NonTrivialValue; only a whole-word integer pointee's storage is
  measured"}`.
* `TestGenerateFixtureRefusals`: `{"updatePointInout", "inout parameter"}` →
  `{"updatePointInout", "inout parameter of type swiftfixture.ResilientPoint;
  only a whole-word integer pointee's storage is measured"}`. Same declaration,
  narrower reason.
* `wantReceiverReasons`, four counts, each +1, all from the new
  `SwifterrorxBoxed` class rather than from any rule:
  `"deinitializer is not callable from Go"` 12 → 13,
  `"receiver parent is not a resilient struct"` 43 → 44,
  `"static receiver property is unsupported"` 7 → 8,
  `"unsupported property type"` 18 → 19.

**`swiftinterface/corpus_test.go`**

* `throwsIsRefused`: `want: VerdictThrowsUnmeasured` → `want: VerdictDirect`.
  The case name now records what it used to assert. It is kept rather than
  replaced because the hazard it was written for has moved rather than gone:
  what stops a thrown error being dropped is now the generated release, gated
  by `TestB4ThrownErrorReleasedExactlyOnce` and the M4 mutation. The
  declaration itself is still not bound — its existential parameter is refused
  by the generator, which is a separate answer from the classifier's.
* `rethrowsIsRefused`: `want: VerdictThrowsUnmeasured` → `want:
  VerdictCallbackSwift`. `rethrows` and `throws` are byte-identical in the
  mangled name, so B4 could not move one without the other; what refuses this
  declaration now is the function-type parameter `rethrows` requires.

**`swiftinterface/scope_test.go`**

* `TestInOutParameterRefused/inout parameter, value result`:
  `VerdictUnsupportedShape` → `VerdictDirect`.
* `TestInOutParameterRefused/inout parameter, void result`:
  `VerdictUnsupportedShape` → `VerdictDirect`.
* Two rows added, not replacing anything: an `inout Swift.Int32` and an
  `inout mp.Holder`, both `VerdictUnsupportedShape`. They keep the test's
  original hazard live — if `Parse` stopped recording `Param.InOut`, those two
  would go green while naming pointees nothing measured.

**`swiftgen/testdata/swiftfixture.ledger.json`** — regenerated with
`swiftgo ledger write`.

* `total` 558 → 570 (the five new fixture declarations plus the members
  `SwifterrorxBoxed` contributes; a reviewed input change, disclosed here rather
  than adjusted away).
* accepted 220 → 228, refused 338 → 342, distinct reasons 80 → 80.
* Index 31 `swiftfixture..incrementScalarInout:=Swift.Int#true`: refused
  (`unsupported-shape: inout parameter; the caller's storage is unmeasured`) →
  accepted.
* `swiftfixture..updatePointInout:...`: reason changed to `unsupported-shape:
  inout parameter of type swiftfixture.ResilientPoint; only a whole-word
  integer pointee's storage is measured`.
* `swiftfixture..swifterrorxNative:=Swift.Int#false->Swift.Int` and
  `swiftfixture..swifterrorxLocalized:...`: refused (`throws-unmeasured:
  throwing declaration; x21 is read but no error is extracted or released`) →
  accepted.
* The two histogram keys `unsupported-shape: inout parameter; the caller's
  storage is unmeasured` and `throws-unmeasured: throwing declaration; x21 is
  read but no error is extracted or released` no longer exist. Two new keys
  replace the first at count 1 each; nothing replaces the second, because no
  declaration in this fixture is now refused for throwing.

**`docs/specs/b0-fixture-ledger-2026-08-14.md`**

* Class-catalogue row `| throwing | B4 | swifterrorxNative | refused: throwing
  declaration |` → `accepted (B4; …)`.
* Class-catalogue row `| inout | B4 | incrementScalarInout | refused: inout
  parameter |` → `accepted (B4; …)`.
* Histogram rows for the two B4 reasons: `2` → `0`, each annotated with what
  replaced it. Those rows were already stale against the 558-row ledger; B4
  makes them wrong in a second way and they are corrected rather than removed.

**`swiftcall`** — `ArgSpec` gained a field, so the plan JSON gained an `InOut`
key. `Plan.Execute` now returns `Result.Err == 0` for a plan that does not
declare a throw; every existing reader of `Result.Err` in the repository goes
through `Call`/`Invoke`, which are unchanged.

**`internal/fixture/fixture.swift`** — five public declarations and one public
class added. They sit before the `// MARK: - E1x` marker, because the E1 tests
compile everything from that marker to end-of-file as a standalone module and
`NonTrivialValue` is not in that slice.

## What this does not do

**Non-trivial inout is not landed in the generator.** `inout NonTrivialValue`
and `inout ResilientPoint` are both refused, by name, with a reason that says
the pointee is not one whole integer word. The ABI for them *is* measured — see
`TestB4NonTrivialInOutDestroysTheOldValueExactlyOnce`, which drives
`swiftinoutxReplaceTracker` through eight assignments and counts eight deinits
— but that measurement lives at the swiftcall tier and is not expressed in a
generated binding. The generated side of B4's four-cell matrix is therefore:
trivial inout YES, non-trivial inout NO, value-returning throw YES, void throw
YES.

**Sub-word inout is refused.** `inout Swift.Int32` and narrower: the callee
writes only its own bytes and what the rest of the word holds afterwards was
not measured. `inout Swift.Double` is refused for the same reason — no fixture
ran the float pointee.

**Typed throws is refused, by a verdict of its own.** It is a different ABI:
x21 is a 0/1 flag and the thrown value comes back in the ordinary result
registers under ordinary ownership. Applying the untyped contract to it —
`swift_errorRelease(x21)` — dereferences the literal `1`. The two are
distinguishable only in the mangled name (`YK` with a preceding error type
against a bare `K`); `swift demangle` prints both as the word "throws".

**Async throwing is not covered.** Every measurement behind this slice is for
the synchronous convention. Whether x21 carries the error across an async
resume was not established, and the async gate refuses those declarations
before the throws rule is reached anyway.

**A throwing initializer and a throwing accessor are refused.** An initializer's
self register carries metadata and its symbol is `KcfC`; an accessor's symbol
carries no `K` at all — measured, `$s2m21GV1pSivg` is shaped exactly like a
non-throwing getter and its disassembly calls `swift_allocError` and writes
x21 — so nothing in the symbol tells a caller to check. The refusal names the
entity kind.

**A throwing receiver method is refused.** Lifting the classifier's throws gate
made this reachable, and `addReceiverMember`'s filter would have dropped such a
method silently. The reason is now composed by name. The fixture cannot
exercise it — `Counter.bump` is refused for its class parent first — so the
branch is gated by a hand-built declaration in
`TestB4ThrowingReceiverMethodIsRefusedByName` rather than by the fixture.

**`mutating` is out of scope.** Inout-of-self is a distinct verdict
(`mutating-self`) and is untouched. Stated rather than left silent, because a
reader would otherwise assume B4 covered it.

**The error message is an address.** `swiftruntime.SwiftError` prints
`swift error at 0x…`. Extracting a description means reading the existential
through its `Error` conformance, which is witness dispatch. The generated
binding wraps the address and releases the box; it does not describe it.

**M1 and M4 are caught by a fault, not an assertion.** Both mutations kill the
test process rather than producing a disagreement. That is a caught mutation
and the runner rejects a build error, but it is weaker evidence than M2 and M3,
which fail an assertion with a number in it.

**`swiftcall.Shape` is still vestigial.** Its `Throws` and `InOut` fields have
no non-test consumers and B4 did not use them; the live path is
`Plan` → `Execute`. It was left alone rather than deleted, so nothing in
`swiftcall/shape_test.go` moved.
