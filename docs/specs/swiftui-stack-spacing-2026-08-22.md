# SwiftUI non-nil stack spacing, 2026-08-22

## Result

The leaves path now constructs `Optional<Double>.some` through Swift runtime
metadata and the payload's single-payload enum witnesses, then passes its
payload and tag to the already-generated VStack and HStack initializer plans.
It exposes:

- `App.VStackAlignedSpaced(HorizontalAlignmentLeading, spacing, children...)`;
- `App.HStackAlignedSpaced(VerticalAlignmentTop, spacing, children...)`.

The implementation is commit `67aa5e8`.

This is the deliberately isolated cross-shape Optional interval. The earlier
Optional consumers passed an indirect resilient value or a direct nominal
payload. Stack spacing passes a direct `i64` Double payload plus an `i8` tag.

The retained caller-IR inputs use 7.5 and 11.25. Their exact encodings are
`0x401e000000000000` and `0x4026800000000000`; both are exact binary fractions,
chosen deliberately so the oracle has no decimal-rounding ambiguity. Swift
passes `.some` as tag 0 and `.none` as tag 1.

## Conservation

The interval was preregistered against the post-migration baseline. The
prediction was not changed to fit the result.

| Artifact | Before | After | Gained | Lost | Changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| S1 calls | 36 | 36 | 0 | 0 | 0 |
| S1 lookups | 18 | 18 | 0 | 0 | 0 |
| Supported operations | 34 | 36 | 2 | 0 | 0 |

The two operations share the same four real S1 identities as their unspaced
aligned forms. No exemption was added; `nonPlannedSupportedExemptions` remains at
9. The conservation gate now permits sharing only through four exact declared
relations. `TestS1SupportedSharingIsExact` proves:

- removing a real backing identity reports that exact unbacked identity;
- naming a fabricated identity is rejected; and
- an unrelated operation cannot borrow an identity from a declared pair.

The last assertion is enforced by the `declared sharing` error from
`supportedConservationErrors`; sharing is not globally permissive.
Each control was also observed red after disabling only its owning check, with
the final null control green. The three failures respectively reported
`want absent-identity failure`, `want declared-sharing failure`, and `want
unbacked-identity failure`; none failed through compilation or an unrelated
fault. Raw transcripts are retained under the interval artifact directory
named in the handoff.

## Oracles and teeth

`TestStackSpacingOptionalEncoding` checks the exact payload bits and `.some`
tag before any Swift call. `TestStackSpacingMutation` has independent getter
and consumer symbol teeth for both stacks. Its wrong-payload and wrong-tag
arms are separate. Each first runs an unmodified rendering null control, then
compares the direct result with the sibling Swift implementation. The tag arm
is caught by the assertion `wrong Optional<Double> tag survived the rendering
oracle`; symbol lookup cannot satisfy that tooth.

`TestStackSpacingOracle` compares both direct renderings byte-for-byte with
Swift. After explicit lane handback, the focused tagged command selected
exactly two top-level tests and both passed: `TestStackSpacingOracle` and
`TestStackSpacingMutation`. The mutation test's six subtests were four routing
teeth, wrong payload, and wrong tag. The package terminal action was PASS. The
full tagged `internal/swiftuiprobe` suite was not used as an interval gate; the
coordinator independently reported its current clean population as 139 PASS,
19 SKIP, 0 FAIL over two runs at `db31ffc`.

## Cost

The economic comparison is **UNMEASURED**, not a fitted ratio. Retained source
timestamps span 19:07:54 through 19:18:17 (623 seconds), but the exact
shared-identity gate work and handoff drafting were interleaved inside that
window, and the first gate edit preceded the first retained timestamp. The
final focused tagged run took 2.381 seconds after an ownership wait; the wait
is excluded. Those facts do not support a clean split between reused Optional
machinery, new direct `i64+i8` call-shape work, and conservation-gate work.

Therefore PointerStyle's 100-second same-shape reuse remains measured, while a
cross-shape implementation-cost ratio remains ambiguous. What is proved is the
capability result: the same witness-built Optional representation works for
the direct payload-plus-tag ABI as well as the earlier indirect shape.

## Commands

```sh
jq '{calls:(.calls|length), lookups:(.lookups|length)}' \
  internal/swiftuiprobe/testdata/s1/callplans.json
jq 'length' internal/swiftuiprobe/testdata/v2/operations.json
go generate ./swiftui
go test -count=1 -timeout 90m ./swiftui \
  -run 'Test(S1SupportedSharingIsExact|StackSpacingOptionalEncoding|GeneratedSupported)$'
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui \
  -run '^TestStackSpacing(Oracle|Mutation)$' -v
go test -count=1 -timeout 90m ./...
```
