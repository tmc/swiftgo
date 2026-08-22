# Rung 0 census: LightweightCodeRequirements

## Verdict

**Census only. Nothing is bound and nothing is claimed bound.** A first
Rung 0 accounting against an Apple framework swiftgo does not bind:
199 declarations, 0 accepted, 199 refused. [PROVED: `~/tmp/pi-census/lwcr/conformance.json`]

The value of this record is not the zero. It is that two refusal buckets
account for 115 of the 199, and one of them is a parser gap rather than an
ABI limit.

## How it was produced

```sh
SDK=/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk
go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e \
  "$SDK/System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/Modules/LightweightCodeRequirements.swiftmodule/arm64e-apple-macos.swiftinterface" \
  LightweightCodeRequirements \
  /System/Library/Frameworks/LightweightCodeRequirements.framework/LightweightCodeRequirements \
  -o ~/tmp/pi-census/lwcr
```

Printed `0 accepted, 199 refused` in 2.7s. [PROVED: observed output]

`-arch arm64e` was required: the SDK ships no arm64 slice for this module.
Per `cmd/swiftgo/main.go:162-168` that flag is the caller stating the call
path has been measured on arm64e. **It has not been.** This census is an
accounting of what the generator admits, not a claim that any of it would
execute correctly under pointer authentication. [LIMIT]

## Refusal buckets

Derived from `refused[].reason` in the ledger; the ledger for this run has
no `reason_histogram` key, only `module/total/accepted/refused`, and
`accepted` is null rather than an empty list. [READ: `conformance.json`]

| n | bucket |
| --- | --- |
| 74 | receiver parent has inheritance or conformance |
| 23 | no top-level declaration of this module names `ValueSet` |
| 22 | not a function; only functions are bound |
| 18 | metatype-self |
| 18 | no top-level declaration of this module names `Value` |
| 14 | non-final class method; dispatch thunk dispatch is unmeasured |
| 8 | unsupported property type |
| 6 | callback-swift: function-type parameter |
| 4 | unsupported-shape |
| 4 | receiver parent is not a resilient struct |
| 2 | initializer is ambiguous or unsupported |
| 4 | parameter has a `Security.SecCode`/`SecTask`/`SecStaticCode` type |
| 2 | deinitializer / unresolved property accessor |

Sums to 199. [PROVED]

## The finding: nested nominal types are invisible to the parser

The 23 + 18 = **41 refusals (21% of the census)** naming `ValueSet` and
`Value` are not a capability gap. Both types are declared in *this* module.
They are nested:

| interface line | parent | nested type |
| --- | --- | --- |
| 125 | `ProcessCodeSigningFlags` | `ValueSet` |
| 157 | `OnDiskCodeSigningFlags` | `ValueSet` |
| 246 | `PlatformType` | `Value` |
| 300 | `ValidationCategory` | `Value` |

[PROVED: the four declarations in the `.swiftinterface`]

The refusal reason says "no **top-level** declaration of this module names
`ValueSet`". The nominal-kind table is built from top-level declarations
only, so any nested type is unresolvable and every signature mentioning one
is refused.

These are the simplest shapes in the framework:

```swift
public struct ProcessCodeSigningFlags : ProcessConstraint, LaunchConstraint {
  public struct ValueSet {
    public let rawValue: Swift.Int64
    public init(rawValue: Swift.Int64)
```

A struct wrapping one `Int64` is squarely inside what swiftgo already binds
at Rung 2. The refusal is bookkeeping, not ABI. [INFERRED: from the shape;
no binding was attempted]

## Recommended next rung

**Record nested nominal kinds during parse.** It is the cheapest bucket in
the census and it is blocked by no rung below it — the lowering already
handles single-scalar structs. Closing it does not by itself bind these
declarations, because most also sit under the 74-refusal parent-conformance
bucket; it removes one of the two reasons.

The 74-bucket ("receiver parent has inheritance or conformance") is the
larger prize and the harder one: every constraint type here conforms to
`ProcessConstraint`/`LaunchConstraint`/`OnDiskConstraint`. Until a receiver
whose parent carries a protocol conformance is admitted, this framework
yields nothing regardless of the nesting fix.

**A refusal removed does not reveal a binding, it reveals the next
refusal.** For these types the order is: nesting, then parent conformance.
Neither has been done and no percentage of this framework is claimed.

## A second reading of the same histogram

The session that ran the census recommended **Rung 5 (receivers)** rather
than the nesting fix, going straight at the 74-bucket. Its argument, which
is sound: the 74 are nominal structs whose parents carry a protocol
conformance, so the bucket is not Rung 2/4 (not an aggregate-vocabulary
problem), not Rung 7 (four *separate* declarations are refused for "receiver
parent is not a resilient struct", so that shape class is already
distinguished), and not Rung 12 (nothing here asks Go to create a
conformance Swift did not compile). [READ:
`~/tmp/agent-collab/swiftgo/20260820-805051B1-rung0-result.md`]

The two readings do not conflict about the destination — both identify the
74-bucket as the prize. They differ on order: cheapest-first (nesting, 41,
unblocked, but yields nothing alone) against blocker-first (receivers, 74,
the thing actually gating the framework). Blocker-first is the better call if
only one is done, because the nesting fix on its own cannot produce a single
binding here.

Its stated limits are correct and are not to be quietly dropped: nothing was
bound, the accepted set is 0, the Rung 0 mutation gates were not re-run, and
the "cheapest" judgment is [INFERRED] from reasons alone.

## Provenance

Run by pi session 805051B1 under direction; the framework, the exact
invocation, and the flags were chosen and verified by 4700E2BD. The
histogram, the nesting diagnosis, and the parent mapping in this record were
derived here by reading `conformance.json` and the `.swiftinterface`
directly, not from the peer's report. [PROVED]
