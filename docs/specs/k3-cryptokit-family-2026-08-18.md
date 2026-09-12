# K3 — the value chain generalizes to a family

Date: 2026-08-18. Host: DEV (macOS 26.6.1, arm64, Swift 6.3.3/6.4, go1.26.3,
SDK 26.5). H27 not used and not needed.

## What this slice claims

Naming `SHA384` and `SHA512` in `-valuechains` binds the same three members
K2 bound for `SHA256`, and the digests they compute match the published FIPS
180-4 vectors, a Swift program run on this host, and Go's `crypto/sha512`.

**No generator code changed.** The entire slice is two more names in
`internal/cryptokit/swiftgen.json`, the regenerated package, and the gates and
teeth that check it. That is the point: K2 measured one type, and a chain that
worked for one type could have worked because the generator understood the
shape or because SHA256's sizes happened to fall out right. Those two readings
differ in exactly one observable, and this slice supplies it.

The counts, from `internal/cryptokit/conformance.json`:

| | K1 | K2 | K3 |
|---|---|---|---|
| declarations | 522 | 522 | 522 |
| accepted | 19 | 22 | **28** |
| refused | 503 | 500 | **494** |

## Changed expectations

Two checked-in values move. Both are in
`internal/cryptokit/family_gate_darwin_test.go`, both change by value, and neither
expectation is deleted.

- `k1Accepted`: 22 → **28**. The six are SHA384's and SHA512's `init`,
  `update(bufferPointer:)` and `finalize()`.
- `k1TopRefusals["receiver parent has inheritance or conformance"]`: 22 → **16**.
  The same six came out of this bucket and out of no other; the rest of the
  histogram is byte-for-byte what K2 left, and the denominator is unchanged
  at 522.

`k1AcceptedIdentities` gains the six by name, in the interface's own order —
interleaved with the static getters rather than appended, which is what says
the generator walked one interface rather than special-casing.

The bucket is not empty, and the reason is unchanged in kind: the admission is
BY NAME and the list now has three entries. The three SHA3 hash functions
declare the same shape and are still refused, because nothing has measured
them.

## Why SHA384 and SHA512 rather than any two types

- Their declarations are byte-identical to SHA256's up to the type name. So
  nothing about the admission changed, and a failure is about the shape and
  not about a new spelling.
- Their digests are 48 and 64 bytes where SHA256's is 32, and their block is
  128 where SHA256's is 64. A binding that had baked in any of SHA256's four
  sizes goes red here and **cannot** go red in K2.
- SHA-384 IS a truncated SHA-512 under a different initial vector. That is the
  sharpest available discriminator between "the right symbol was called" and
  "a plausible number of bytes came back".

## What was found: Plan.Symbol is not what the call jumps to

The most useful thing in this slice is a refutation of a claim K2 shipped in a
comment.

`TestK2TheChainCallsTheMeasuredSymbols` said that exchanging a member's symbol
for a sibling's "still returns a plausible digest of the right length, and the
value comparison catches that". The first draft of K3's copy-and-rename tooth
did exactly that — replaced all four `planSHA384*` `Symbol` fields with
SHA512's — **and the gate stayed green**.

The reason is that the generated package resolves every mangled name ONCE, in
the table `Open` fills in, and each call passes the resolved address alongside
its plan:

```go
_, err := planSHA384Update.Execute(v.lib.symSHA384Update, uintptr(v.value.Pointer()), 0, args)
```

`Plan.Symbol` is documentation. It is the package's account of what it calls,
not the thing it calls. So a gate over the plans measures nothing about which
function runs.

Both comments are corrected in place, and the tooth now rewrites the
**resolution table**, where the mutation does move the answer. The plan-level
mutation is kept as a separate case with its own gate, because corrupting the
package's account of itself is a real defect — it is just a different one.

This is RULE 6 again: an observable (a symbol name in the source) that several
mechanisms produce (the plan's documentation, the table's resolution) was read
as if it named one.

## Gates

`internal/cryptokit/sha2family_gate_darwin_test.go`:

- `TestK3TheFamilyAgreesWithNISTAndWithSwift` — six messages × two types,
  each checked three ways: published FIPS 180-4 vector where one exists, a
  Swift oracle compiled and run on this host reaching the digest through
  `withUnsafeBytes`, and Go's `crypto/sha512`. Includes a 1 MiB message in 45
  uneven chunks, none a multiple of 128.
- `TestK3SHA384IsNotATruncatedSHA512` — the discriminator, stated in the
  direction that fails.
- `TestK3EachDigestStorageIsTheSizeItsOwnFrameworkTypeReports` — per type, the
  value witness size equals the framework's `byteCount`, and the three sizes
  differ from each other. Measured per type rather than inherited, because
  `Insecure.SHA1Digest` in this same framework is 24 bytes of storage for a
  20-byte digest.
- `TestK3EachChainCallsItsOwnSymbols` — the fifteen plans name fifteen
  distinct symbols. Now documented as a check on the package's account of
  itself, not on which function runs.
- `TestK3NothingMaySkipOnAHostThatHasCryptoKit` — K1's rule, extended.

Measured: `48`/`48`/`48` for SHA384Digest and `64`/`64`/`64` for SHA512Digest
(VWT size / framework byteCount / StorageBytes).

## Teeth

`swiftgen/cryptokitfamily_teeth_darwin_test.go`, four cases, **all four caught by an
assertion** (none by a fault), 9.4s:

| mutation | gate |
|---|---|
| SHA384's answer sized from SHA256Digest's metadata | `TestK3EachDigestStorageIsTheSizeItsOwnFrameworkTypeReports` |
| SHA384's resolution table entries given SHA512's symbols | `TestK3SHA384IsNotATruncatedSHA512` |
| SHA512's plan metadata symbol is SHA384's | `TestK3EachChainCallsItsOwnSymbols` |
| SHA512's update never makes its call | `TestK3TheFamilyAgreesWithNISTAndWithSwift` |

All four are in `swiftgen/mutationmanifest_test.go`.

## Commands

```
go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e \
  -valuechains SHA256,SHA384,SHA512 \
  /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface \
  CryptoKit /System/Library/Frameworks/CryptoKit.framework/CryptoKit -o internal/cryptokit

go test -count=1 ./...                                     # 1m56s, green
go test -count=1 -tags swiftgenmutation -timeout 30m -run TestK3CryptoKitFamilyMutationTeeth ./swiftgen/   # 15.3s, 4/4
```

The full tagged suite has not been re-run end to end for K3. What was run is
the K3 teeth, the manifest and null-control gates, the drift gate, and the
whole untagged suite. K3 adds no generator code, so no existing tooth's
mutated span moved; that is a reason to expect the rest to be unaffected and
not a substitute for running it.

## What this does not claim

- Nothing about SHA3. Those five hash functions declare the same shape and are
  still refused, because nothing has measured them — in particular their
  block sizes (136, 104, 72) are not multiples of anything this slice touched.
- Nothing about HMAC, `SymmetricKey`, or any keyed operation. No value in
  swiftgo yet owns a secret.
- Nothing about `Foundation.Data`, which is what `hash(data:)` and the
  ergonomic API would need.
- The 64-into-48 overflow that the copy-and-rename tooth produces is a real
  heap overflow in the mutant. It is caught by an assertion before anything
  else happens, but the mutant is not a safe program and is not meant to be.
