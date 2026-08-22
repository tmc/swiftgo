# B3f: the indirect enum, B3's fifth over-release shape

## Verdict

**LANDED 2026-08-20 on DEV.** The fixture declares an indirect enum, the shape
that B3's row named and that had no referent. It is measured, it faults on an
over-release like the other four, and the frozen ledger is re-frozen from 683
to 687 declarations with the accepted set unchanged.

One finding falls out of it that this slice does NOT act on: the generator
refuses an indirect enum with the same reason it gives a direct-payload enum,
and that reason is false here. See "The refusal is wrong for this shape".

## The denominator delta — 683 to 687

Authorized by the owner 2026-08-20 ("we can unfreeze anything to get to project
completeness"), which is the review `b0-fixture-ledger-2026-08-14.md:176`
requires before a fixture change commits.

The declarations are APPENDED, following the convention the D2b block at the
end of `fixture.swift` states: the ledger's index order follows the file, so an
append adds entries without moving any that exist.

| | before | after |
|---|---|---|
| total | 683 | 687 |
| accepted | 271 | 271 |
| refused | 412 | 416 |

`[PROVED]` The accepted identity list is **identical, element-wise and in
order**, 271 before and 271 after — none gained, none lost. Exactly four
refusals are gained, zero lost, and zero refusal reasons changed on any
existing declaration. This is the comparison the 246→252 re-freeze made and it
is made the same way here, because a denominator change is only reviewable if
the delta is the whole delta.

The four:

| declaration | reason |
|---|---|
| `B3fList` | not a function; only functions are bound |
| `b3fxMakeList` | result type: enum case carries a payload, whose layout is unmeasured |
| `b3fxSum` | parameter 0: same |
| `b3fxDepth` | parameter 0: same |

`[LIMIT]` The conformance the ledger is frozen from must come from the TEST
HARNESS, not from `swiftgo gen` on the command line. The harness passes
`Substitutions`, `AsyncFuncs`, `Protocols` and `Probe`; the command line has no
flag for the async list, and without them the same fixture reports 256 accepted
rather than 271. A ledger frozen from the CLI output would have been wrong by
fifteen declarations and the gate would have gone red naming the wrong cause.

## What was added

`internal/fixture/fixture.swift`, appended, `b3f` prefix. The `b3e` prefix was
the first choice and is TAKEN — by B3's variadic slice (`b3exFoldVariadic` and
five others). The collision was caught by reading the emitted interface, not by
the compiler: two slices sharing a prefix compile fine.

```swift
@frozen
public indirect enum B3fList {
    case end
    case node(Int, B3fList)
}
```

The recursion is not decoration. `indirect` exists because a case cannot
contain its own type inline, so a recursive payload is the shape that FORCES
the box rather than merely permitting it.

## The layout, measured

`[PROVED: swiftruntime metadata for `12swiftfixture7B3fListO`, this host]`

| property | value |
|---|---|
| size | 8 |
| stride | 8 |
| alignment | 8 |
| trivial | false |
| bitwise-takable | true |
| extra inhabitants | 2147483646 |

One word holding one refcounted pointer. Non-trivial is what makes an
over-release possible at all; bitwise-takable is what makes a copied Go word a
second reference to the same box, which is what the double-destroy needs and is
NOT implied by the first.

`[PROVED]` `b3fxMakeList(4)` returns a pointer whose `RetainCount` is 1, and
`b3fxDepth` and `b3fxSum` read 4 and 6 back through it — the value Go holds
still owns its chain, as distinct from being a well-formed word pointing at
nothing.

## The over-release

`[PROVED]` Balanced: one `Destroy` returns nil, the child prints the marker and
exits 0. Over: a second `Destroy` of a copy of the same word faults.

```
SIGSEGV: segmentation violation
PC=0x19bb26e78 m=0 sigcode=2 addr=0xfffffffffffffff0
```

`0xfffffffffffffff0` is one of the poison addresses B3's row already recorded
for String, Array and Set. The address is NOT asserted, for the reason B3 gives:
it is poison, not a contract.

All four of the parent gate's assertions hold — marker present, exit 2, first
stderr line exactly `SIGSEGV: segmentation violation`, `sigcode=2`. Those four
assertions are now ONE function, `assertOverReleaseFault`, shared by the four
shapes and this one. They were duplicated in the first draft of this slice, and
two copies of a load-bearing conjunction drift invisibly: each copy goes on
passing.

## Teeth

`[PROVED]` Three mutations, each reddening the gate that names it:

| mutation | result |
|---|---|
| the over case does not destroy a second time | `the over case exited 0, want 2` |
| the chain is built with zero nodes (`.end`, no box) | `.end: no box, so there is nothing to over-release`, and the balanced control reddens too |
| the layout gate is handed `Swift.Int` instead | `B3fList reports trivial, so destroy does nothing` |

## The refusal is wrong for this shape

`[FOUND]` swiftgen refuses `b3fxMakeList` with

> result type "swiftfixture.B3fList": enum B3fList case node(Swift.Int,
> swiftfixture.B3fList) carries a payload, whose layout is unmeasured

which is the **same reason, character for character in its tail**, that it
gives `b3axTakePayload` for `B3aPayload`. For a DIRECT payload that reason is
true: where the tag lives depends on the payload's spare bits.

For an indirect payload it is false. The payload is behind a box, so the value
is one refcounted word no matter what the payload contains — which is precisely
the case where the layout IS measurable, and the table above is the
measurement. The generator does not distinguish `indirect` from a direct
payload; it sees "case carries a payload" and stops.

`[LIMIT]` This slice does NOT widen the generator. Measuring a layout is not
the same as lowering a value: admission needs the ownership and cleanup
question answered too — a returned `B3fList` is +1 and someone must own the
release — and none of that is measured here. The refusal stands in the ledger
as it stands.

**A refusal removed does not reveal a binding, it reveals the next refusal.**
The next one here is ownership, not layout.

## What was NOT required, and why

`[PROVED]` "Both generated packages regenerated" does not apply to this change.
`internal/cryptokit/swiftgen.json` and `internal/coreaidelegates/swiftgen.json`
both name an SDK `.swiftinterface` as their input; neither names the fixture,
and nothing under either package mentions `swiftfixture`. A fixture change
cannot move them. `coreaidelegates` also remains unregenerable on this host for
the reason
[coreaidelegates-runtime-gate-2026-08-20.md](coreaidelegates-runtime-gate-2026-08-20.md)
records: the MacOSX27.0 SDK is absent.

## Gates

`go build ./...` and `go test -timeout 90m ./...` pass: 26 packages ok, none
failed. `gofmt -l` clean on every file this slice touched.

## Files

- `internal/fixture/fixture.swift` — appended, `B3f` section
- `swiftgen/testdata/swiftfixture.ledger.json` — re-frozen 683 → 687
- `internal/b3release/indirectenum_darwin_arm64_test.go` — new, the shape
- `internal/b3release/overrelease_darwin_arm64_test.go` — the four assertions
  factored into `assertOverReleaseFault`; child switch delegates unknown names
- `internal/b3release/doc.go` — four shapes becomes five
