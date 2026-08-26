# Rung 0 result — LightweightCodeRequirements

## 1. Headline line, verbatim

    0 accepted, 199 refused

## 2. Totals (from the ledger on disk)

- total: 199
- accepted: 0 (the field is `null`; refused list has 199 entries)
- refused: 199

Ledger file read: `/Users/tmc/tmp/pi-census/lwcr/conformance.json`
(Siblings in the same dir: `lightweightcoderequirements.go`, `swiftgen.json`.)

## 3. reason_histogram, sorted descending by count

    74  receiver parent has inheritance or conformance
    23  no top-level declaration of this module names ValueSet, so its nominal kind was not read
    22  not a function; only functions are bound
    18  metatype-self: static method; self is type metadata, which is not obtained
    18  no top-level declaration of this module names Value, so its nominal kind was not read
    14  non-final class method; dispatch thunk dispatch is unmeasured — the direct symbol is local and only the thunk is exported
     8  unsupported property type
     6  callback-swift: function-type parameter; a Swift closure is a function pointer and a context, and no reverse trampoline exists
     4  receiver parent is not a resilient struct
     2  initializer is ambiguous or unsupported
     2  parameter 0 has type "Security.SecCode": type "Security.SecCode" has no measured Go lowering
     1  unsupported-shape: member of extension LightweightCodeRequirements.ProcessCodeRequirement; extension has conformance
     1  unsupported-shape: member of extension LightweightCodeRequirements.LaunchCodeRequirement; extension has conformance
     1  unsupported-shape: member of extension LightweightCodeRequirements.OnDiskCodeRequirement; extension has conformance
     1  unsupported-shape: member of extension XPC.XPCPeerRequirement; extension target is foreign module
     1  deinitializer is not callable from Go
     1  parameter 0 has type "Security.SecTask": type "Security.SecTask" has no measured Go lowering
     1  property accessor is unresolved or unsupported
     1  parameter 0 has type "Security.SecStaticCode": type "Security.SecStaticCode" has no measured Go lowering

Sum = 199.

## 4. Recommendation: Rung 5 (Receivers)

The largest bucket is 74/199, "receiver parent has inheritance or conformance".
Almost all of it is members of the option-set wrappers — `PlatformType`,
`ValidationCategory`, `ProcessCodeSigningFlags`, `OnDiskCodeSigningFlags`,
`CodeDirectoryHash`, `SigningIdentifier`, `TeamIdentifier`, `Is*` — whose
nominal kind in the interface is a resilient option-set `struct` that conforms
to `RawRepresentable, Hashable, Codable`.

Why this maps to Rung 5 and is not blocked by a rung below it:

- It is *not* Rung 2/4: the receiver is a nominal struct, not an aggregate
  being packed, and the scalar payloads (`Int64` raw values, `Bool`, `String`)
  are the vocabulary Rung 4 already covers in this repo.
- It is *not* Rung 7: these are the option-set `struct`s whose resilient-size
  issue Rung 7 exists for, but the refusal reason is specifically the
  *conformance* on the parent, not the absence of a public field layout.
  Rung 7 is *already admitted* in this same census — 4 declarations of the
  same shape class are refused only for "receiver parent is not a resilient
  struct" (the EntitlementsQuery class), i.e. the generator handles
  inheritance-free resilient structs and stops when inheritance or a
  conformance appears. The conformance, not the layout, is the blocker.
- It is *not* Rung 12: Rung 12 is creating conformances Go did not compile;
  here the conformance exists in the framework and the generator refuses the
  receiver on the mere presence of a conformance. No Go-side conformance is
  needed to read a stored property off the struct.

So the cheapest unblocked rung is 5: extend receiver admission past the
"no inheritance and no conformance" gate for structs whose receiver is passed
in `x20` like any other value, keeping the owner/borrowed distinction from
Rung 3/7. The 74 declarations (plus the adjacent 23+18 nested-nominal
declarations, whose owners are the same option-set structs and which are
separate parser-lookup refusals) are the direct dividend.

## 5. What I did not claim

- I did not bind any declaration; the accepted set is 0 and I touched
  nothing in the generator.
- I did not rerun the Rung 0 mutation gates (delete-a-declaration, byte
  stability); I read the ledger the generator wrote.
- The "cheapest" judgment is [INFERRED] from the histogram plus the reason
  strings and the interface text; I have not measured the lowering work.
- [LIMIT] Census is one host (arm64e macOS SDK 26.0 target) and one run;
  I did not repeat it to check byte stability.
