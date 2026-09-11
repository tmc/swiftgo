# B3b: String ownership and Unicode round trip

Branch `main-pi-session`, on top of `35a3e81` (B3a). This document is committed
with the slice it records.

B3b is String. The engine already had `swiftstring`, which owns the sixteen-byte
value: the inline form it builds and reads itself, the heap-backed and bridged
forms it asks the standard library about, and the release each owes. Nothing in
this slice duplicates that. What B3b adds is the lowering above it — where a
String travels in a call, and who releases it — and the first gate in the
generated package that can see a release at all.

## What was measured, before anything was written

A probe compiled with the same `-enable-library-evolution` shape the fixture
uses, disassembled with `otool -tvV`, plus a second library that *calls* the
first, because the caller's side is where the ownership convention is legible.
Sources are `~/tmp/b3b/probe.swift` and `~/tmp/b3b/caller.swift`.

### Two integer registers, count-and-flags first

[PROVED] `takeString(_ s: String) -> Int` reads x0 into the low word of its
sixteen-byte slot and x1 into the high word:

```
_$s8probelib10takeStringySiSSF:
	str	x0, [sp, #0x10]
	mov	x8, x1
	str	x8, [sp, #0x18]
```

which is `swiftstring.String{CountAndFlags: x0, Object: x1}`.

[PROVED] The pair is **one argument occupying two consecutive registers**.
`mixString(Int, String, Int)` is x0, x1+x2, x3:

```
_$s8probelib9mixStringyS2i_SSSitF:
	mov	x8, x0        ; a
	str	x3, [sp, #0x18]   ; b
	stur	x0, [x29, #-0x18] ; s.countAndFlags  (x1, moved through x0)
	stur	x2, [x29, #-0x10] ; s.object
```

and `twoStrings(String, String)` is x0+x1 and x2+x3. This is the observation
the slice turns on: a one-argument signature starts at register 0 whichever
width you assume, so only a following argument makes the width visible.

### A parameter is +0 guaranteed

[PROVED] The strongest evidence is the caller, not the callee. `callIt` forwards
its own String straight into `takeString` with **no retain and no release
anywhere around the call**:

```
_$s9callerlib6callItySiSSF:
	str	x0, [sp]
	mov	x8, x1
	str	x8, [sp, #0x8]
	bl	_$s8probelib10takeStringySiSSF
	ldp	x29, x30, [sp, #0x10]
	ret
```

[PROVED] And the callee matches: `takeString` calls `swift_bridgeObjectRelease`
exactly once, on the object word the `s.utf8` getter returned at +1, never on
its parameter. The caller keeps the storage; the callee borrows it.

This is the fact that decides who releases what in the generated binding, and
it is not the obvious assumption. "The callee took the value, so the callee owns
it" is how a C-shaped intuition reads a by-value argument, and it is wrong here.

### A result is +1 owned

[PROVED] `echoString` takes its argument at +0, **retains the object word**, and
returns the pair in x0 and x1:

```
_$s8probelib10echoStringyS2SF:
	...
	bl	_swift_bridgeObjectRetain
	ldr	x0, [sp]
	ldr	x1, [sp, #0x8]
	ret
```

`makeString` ends the same way — a `swift_bridgeObjectRetain` and then
`ldr x0` / `ldr x1`. [PROVED] `callEcho` forwards that result as its own return
value without releasing it, which is what forwarding a +1 value looks like.

So the two directions differ, and the generated code has to differ with them:
a parameter's storage is the caller's to release, and a result's reference is
the caller's to release. Two releases, both owed by the Go side, neither
visible in the value.

### Small form and the boundary

[READ] `swiftstring` already measures and documents this: at most fifteen UTF-8
bytes live inline in the sixteen bytes, with the count and the discriminator in
byte 15 (0xE0 all-ASCII, 0xA0 otherwise); sixteen bytes and up is heap-backed
and reference counted. `swiftstring.TestSmallStringDiscriminator` and
`TestFromUTF8Native` pin both forms and the fifteen/sixteen boundary against
Swift.

[PROVED] B3b puts that boundary into the differential rather than taking it on
trust: the argument rows are chosen so that every String binding is exercised
at 0, 15 and 16 bytes and far past it. See below.

## What was implemented

- `swiftinterface/swiftinterface.go`: `isBareString`, and an early return in
  `unmeasuredStdlibType` for it. Only `String` and `Swift.String` exactly.
  `Substring`, `StaticString`, `String?`, `[String]` and `[String : Int]` all
  fall through to the scan that already refused them.
- `swiftgen/shape.go`: `shapeString`; the `scalarShape` case (two words, integer
  file, Go type `string`); the `planResultShape` case (two result registers).
  Placement needed no new code — `alloc.place` already assigns `words`
  consecutive registers, which is exactly what the disassembly shows.
- `swiftgen/emit_shape.go`: the String-argument prelude in `emitFunc`
  (`swiftstring.FromUTF8` plus the deferred release the +0 convention owes),
  the `emitArg` case, `emitStringReturn` (read the pair, copy the text out,
  release the +1 reference), `bindingFallible`/`bindingUsesString`,
  `emitStringVerifyHelper`, `resultRender`, `packageUsesString`, and
  `emitStringBalance`.
- `swiftgen/verify.go`: `sampleString`, `swiftStringLiteral`, and `Balance`.
- `swiftgen/balance_darwin.go`, `balance_other.go`: `LiveBlocks`.
- `internal/fixture/fixture.swift`: seven `b3bx` declarations, and one clamp
  (below).

### The generated binding, verbatim

```go
func B3bxEcho(a string) (string, error) {
	s0, err := swiftstring.FromUTF8(a)
	if err != nil {
		var zero string
		return zero, fmt.Errorf("swiftfixture: B3bxEcho: parameter 0: %w", err)
	}
	defer func() { _ = s0.Release() }()
	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Arg{Lo: uintptr(s0.CountAndFlags), Hi: s0.Object, Kind: swiftcall.KindInt})
	result, err := planB3bxEcho.Execute(symB3bxEcho, 0, 0, args)
	...
	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	...
	if err := ret.Release(); err != nil { ... }
	return text, nil
}
```

A String binding returns `(T, error)`. That is not defensive padding: a Go
string is bytes and need not be well-formed UTF-8, and `String._tryFromUTF8`
really does reject it. `bindingFallible` generalises the machinery B2 built for
resilient struct parameters.

### Plan readback, from the generated package

```go
var planB3bxMixString = swiftcall.Plan{
	Symbol: "$s12swiftfixture13b3bxMixStringyS2i_SSSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
}
```

x0, x1+x2, x3 — the disassembly above, read back out of the generator. Pinned by
`swiftgen.TestB3bStringPlan`, five cases including `g1mxThreeStrings` filling
x0..x5.

## The gate the differential cannot be: ownership

A String binding returns the right text whether or not it releases the storage
it built and the reference Swift handed it. Every differential row passes
either way. [PROVED] — the two release-dropping mutations below leave
`TestDifferential` **PASS** and are caught only by the footprint:

```
--- PASS: TestDifferential (0.85s)
--- FAIL: TestStringOwnershipBalance (0.53s)
```

So the generator now emits `TestStringOwnershipBalance` into the generated
package: a loop calling every String binding, judged by
`swiftgen.Balance` against a deliberately leaking control of the same size,
using the default malloc zone's live block count. A leaked String is exactly one
live block, whatever its size, so a leak of n moves the count by n. This follows
the design `swiftstring`'s `TestExtractionBalance` established, including its
reasons for not using the resident set and for making the control mandatory.

`Balance` refuses to report a clean run if its control did not leak. That guard
has its own gate, `swiftgen.TestBalanceRequiresACalibration`: disabling it is
RED.

## Reachability, five steps per branch

Every branch below was deleted or disabled on a scratch copy of the source
(`~/tmp/b3b/backup` holds the originals; the sweep is `~/tmp/b3b/sweep.py`) and
the named gate re-run. All thirteen are RED.

| # | branch | accepted identity that enters it | gate that fails when it is deleted |
|---|--------|----------------------------------|------------------------------------|
| A | `isBareString` admission in `unmeasuredStdlibType` | `swiftfixture..b3bxEcho:=Swift.String#false->Swift.String` | `swiftgen.TestB3bStringPlan` |
| M | `isBareString` **exactness** (loosened to any spelling containing String) | `swiftfixture..b3bxTakeOptionalString` (refused) | `swiftgen.TestB3bStringRefusals` |
| B | `scalarShape` String case | `swiftfixture..b3bxScalarCount:=Swift.String#false->Swift.Int` | `swiftgen.TestB3bStringPlan` |
| C | `planResultShape` String case | `swiftfixture..swiftstringxMakeLong:=Swift.Int#false->Swift.String` | `swiftgen.TestB3bStringPlan` |
| D | `emitFunc` String-argument prelude | `swiftfixture..b3bxEcho:...` | `go build ./...` |
| E | `emitArg` String case | `swiftfixture..b3bxMixString:...` | `swiftgen.TestGenerateFixture` |
| F | `emitStringReturn` | `swiftfixture..b3bxWrap:=Swift.String#false->Swift.String` | `swiftgen.TestGenerateFixture` |
| G | `bindingFallible`'s String term | `swiftfixture..b3bxEcho:...` | `swiftgen.TestGenerateFixture` |
| H | `packageUsesString` (the swiftstring import) | `swiftfixture..b3bxEcho:...` | `swiftgen.TestGenerateFixture` |
| I | `emitStringVerifyHelper` routing | `swiftfixture..swiftstringxUTF8Count:=Swift.String#false->Swift.Int` | `swiftgen.TestGenerateFixture` |
| J | `sampleShape` String case | `swiftfixture..g1mxThreeStrings:...` | `swiftgen.TestGenerateFixture` |
| K | `emitStringBalance` | `swiftfixture..b3bxWrap:...` | `swiftgen.TestGenerateFixture` |
| L | `Balance`'s leak calibration | — (a guard, not a lowering) | `swiftgen.TestBalanceRequiresACalibration` |

Steps 2 and 3 for each: the plan readback is pinned in
`swiftgen/string_plan_darwin_test.go`, and all nine newly accepted declarations are
executed against Swift as **value round trips** by the generated
`TestDifferential` — 54 rows, six per binding, the expectation being what the
Swift program prints. Step 4 is the teeth section.

### The argument rows, and why they are those rows

`sampleString(row, position)`. The position is a trailing digit so two String
arguments delivered to the wrong registers are different text and the digit does
not move a row off its byte boundary.

| row | value at position 0 | what it reaches |
|---|---|---|
| 0 | `""` | the empty String; sixteen bytes with no text |
| 1 | `small-0-inlines` | 15 bytes — the inline maximum |
| 2 | `large-0-heapishh` | 16 bytes — the first heap-backed size |
| 3 | `e`+U+0301+`cole-cafe`+U+0301+`0` | combining marks, 15 bytes, inline and non-ASCII |
| 4 | `😀𝄞0` | two astral-plane scalars |
| 5 | `héllo-😀-` ×8 + digit | 97 bytes, multi-byte throughout, heap-backed |

Rows 1 and 2 straddle the storage boundary in both directions; rows 3, 4 and 5
are what a byte-boundary truncation cannot survive. A round trip of ASCII would
have passed every one of the wrong implementations the teeth below describe.

## Teeth

`swiftgen.TestB3bStringMutationTeeth`, using the repository's `runMutationTeeth`
discipline — mutate the generated package on disk, read the artifact back, fail
if the generated tests still passed. All six are RED under mutation and GREEN
without.

1. **release of the parameter's storage dropped** — the `defer` in `B3bxWrap`.
   The parameter is +0 guaranteed, so this frame owes the release. Caught by
   `TestStringOwnershipBalance` only; `TestDifferential` stays PASS. [PROVED]
2. **release of the +1 result dropped** — the same silence in the other
   direction. Also caught only by the balance test. [PROVED]
3. **small-form String read as a heap-buffer String** — the returned object word
   is stripped of its 0xA0 tag, so a String whose text is inline is sent down
   the path that dereferences that text as a pointer.
4. **round trip truncated inside a multi-byte scalar** — the second-to-last byte
   of the extracted text is removed, cutting the trailing combining acute of row
   3 and the astral scalar of row 4 in half.
5. **the String's second word not counted against the register file** —
   `b3bxMixString`'s third argument moves from x3 to x2, where it lands on the
   object word.
6. **the two String words swapped on the way in** — Lo and Hi exchanged, so
   Swift is handed a String whose discriminator is a count.

## Ledger

| | before (`35a3e81`) | after |
|---|---|---|
| declarations | 293 | 300 |
| accepted | 105 | 114 |
| refused | 188 | 186 |
| reason buckets | 49 | 48 |

Seven fixture declarations added (**denominator moved, disclosed**), all
functions:

- `swiftfixture..b3bxScalarCount:=Swift.String#false->Swift.Int`
- `swiftfixture..b3bxEcho:=Swift.String#false->Swift.String`
- `swiftfixture..b3bxWrap:=Swift.String#false->Swift.String`
- `swiftfixture..b3bxMixString:=Swift.Int#false:=Swift.String#false:=Swift.Int#false->Swift.Int`
- `swiftfixture..b3bxTakeSubstring:=Swift.Substring#false->Swift.Int` (refused)
- `swiftfixture..b3bxTakeStaticString:=Swift.StaticString#false->Swift.Int` (refused)
- `swiftfixture..b3bxTakeOptionalString:=Swift.String?#false->Swift.Int` (refused)

The three refused ones exist so the exactness of `isBareString` is reachable
rather than dead by construction — branch M above. No type declarations were
added, so no reason bucket moved by a synthesized member.

Nine newly accepted, none lost — a strict superset:

- the four accepted `b3bx` declarations above
- `swiftfixture..swiftstringxUTF8Count:=Swift.String#false->Swift.Int`
- `swiftfixture..swiftstringxChecksum:=Swift.String#false->Swift.Int`
- `swiftfixture..swiftstringxMakeLong:=Swift.Int#false->Swift.String`
- `swiftfixture..swiftstringxMakeBridged->Swift.String`
- `swiftfixture..g1mxThreeStrings:=Swift.String#false:=Swift.String#false:=Swift.String#false->Swift.Int`

The four `swiftstringx` declarations existed already, for swiftstring's
hand-written `swiftcall` tests. They are now also called through a plan, which
is a second, independent reading of the same ABI.

Bucket movement, one removed, none added:

- removed: `unmeasured: unmeasured: String parameter result` (2) — the two
  String-returning declarations are now bound.
- `unmeasured: unmeasured: String parameter` stays at 5, with different
  occupants: `swiftstringxUTF8Count`, `swiftstringxChecksum` and
  `g1mxThreeStrings` leave; `b3bxTakeSubstring`, `b3bxTakeStaticString` and
  `b3bxTakeOptionalString` arrive. A count that did not move is not a bucket
  that did not move, and this one moved.

The refusal surface G1m left in place is untouched: function types,
parenthesised types, labelled tuple elements, nested types, existentials,
implicitly unwrapped optionals, unmeasured generic types, unmeasured stdlib
types, and a back-reference past the letter form. B3b removed nothing from it;
it narrowed one entry — "unmeasured stdlib types" — by exactly the bare String
spelling, and by nothing else. Array, Dictionary, Set, Substring, StaticString
and every container of a String are still refused.

## Findings reported rather than papered over

**The refusal reason for `String?` and `Substring` is imprecise.** All three new
refusals land under `unmeasured: String parameter`, because
`unmeasuredStdlibType`'s identifier scan reports the name it found. For
`Swift.String?` that reads as though the String were the obstruction, when what
is unmeasured is the optional's tag placement over a two-word payload. The
reason is not wrong — the declaration is refused, and a String is what it names
— but it does not name the missing measurement the way B3a's optional reasons
do. Fixing it means teaching `unmeasuredStdlibType` about optionals, which is
the next slice's boundary, not this one's. It is recorded here rather than
adjusted quietly, and `TestB3bStringRefusals` pins the current text so a change
is visible.

**The fixture's `swiftstringxMakeLong` needed a clamp.** It was written for
swiftstring's hand-written callers, which pass positive counts. Binding it means
the differential calls it on row 1, where `sampleInt` is negative, and
`0..<repeats` traps before the ABI under test is reached. The loop now runs to
`max(0, repeats)`. This changes a fixture's behaviour for an input no previous
test used, and it is a fixture accommodation to a gate, so it is disclosed.

**The fuzz oracle had to learn the exception.** `namesUnmeasured` in
`swiftinterface/fuzz_test.go` is deliberately written independently of
`unmeasuredStdlibType` so that agreeing with it is evidence. It now carries the
same bare-String exception, which is a small loss of independence. The
exactness is still checked from the other side by `TestNamesUnmeasured`, which
pins `Swift.String?`, `[Swift.String : Swift.Int]` and `[[Swift.String :
Swift.Double]]` as still reported.

**`TestGenerateFixture`'s `wantIdentities` list was regenerated.** It went from
105 to 114 entries by taking the generator's own output, which on its own would
be circular. What makes it not circular is that the ledger
(`swiftgen/testdata/swiftfixture.ledger.json`) is a separate frozen artifact
checked by `TestB0LedgerGate`, and its before/after diff was read declaration by
declaration to confirm a strict superset with no acceptance lost. Both were
regenerated from the same run; the accounting above is the audit of that run.

**Nothing here measures ownership of a String across a stored reference.** Every
release this slice emits is owed and paid inside one call frame. A String held
by a Go value that outlives the call, or handed to an escaping callback, is a
different lifetime question and is not touched.

## Gates

All four green, run from this tree.

```
$ go build ./...
exit=0

$ go vet -unsafeptr=false ./...
exit=0

$ gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal | wc -l
0

$ go test -count=1 ./...
ok  	github.com/tmc/swiftgo/cmd/swiftgo	1.151s
ok  	github.com/tmc/swiftgo/internal/census	1.591s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	4.019s
ok  	github.com/tmc/swiftgo/internal/dl	0.652s
ok  	github.com/tmc/swiftgo/internal/objcblock	3.878s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	1.677s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.250s
ok  	github.com/tmc/swiftgo/swiftarray	6.990s
ok  	github.com/tmc/swiftgo/swiftcall	22.418s
ok  	github.com/tmc/swiftgo/swiftgen	79.852s
ok  	github.com/tmc/swiftgo/swiftinterface	3.689s
ok  	github.com/tmc/swiftgo/swiftmangle	26.979s
ok  	github.com/tmc/swiftgo/swiftruntime	17.059s
ok  	github.com/tmc/swiftgo/swiftstring	7.392s
ok  	github.com/tmc/swiftgo/swiftui	4.949s
exit=0
```

Anti-vacuity: `go test -count=1 -v ./...` reports exactly five skips, all
pre-existing at `35a3e81` — `swiftui.TestGeneratedSupportedExecution`,
`swiftmangle.TestDlsymResolvesNominalKind/CryptoKit.SymmetricKeySize`, and the
three delegating stubs `TestGetpid`, `TestRuntimeCarrier` and
`TestOnMainFailureReporting`. Every B3b test reports PASS:
`TestB3bStringPlan` with five subtests, `TestB3bStringRefusals`,
`TestB3bStringMutationTeeth` with six subtests, and
`TestBalanceRequiresACalibration`. Inside the generated package, verified from
one clean run:

```
--- PASS: TestDifferential (0.85s)
--- PASS: TestStringOwnershipBalance (0.55s)
```
