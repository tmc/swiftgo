# NIST private-key value-chain admission — 2026-08-22

Status: **PROVED and admitted** on macOS 26, Darwin/arm64.

Implementation commit: `ca8bcbd`.

## Parser prerequisite

[PROVED] CryptoKit writes types such as
`P256.Signing.PrivateKey` two nominal levels below a simple, local extension.
The parser previously collapsed that path to the extension target and therefore
could not name the receiver, initializer, or getter correctly. The RED-first
test observed `P256.Signing.PrivateKey` collapse before the parser change.

The correction preserves a complete public, non-generic struct/enum path only
when at least one nested nominal exists below the direct extension member.
Direct extension members remain on the existing extension path. Generic,
non-public, class, protocol, foreign, constrained, conforming, ambiguous, and
unknown-parent controls remain refused. An initially broader change moved
direct extension members too; the existing full parser gates caught that
over-admission before it was retained.

The parser-only regeneration remains 59 accepted and 463 refused. It corrects
166 refused identities and sends each to a more specific named blocker:

| Prior family | New family | Rows |
| --- | --- | ---: |
| generic `D : DataProtocol` | same reason, complete identity | 6 |
| extension member: AES | receiver parent not resilient | 2 |
| extension member: Curve25519 | named downstream reasons | 2 |
| extension member: HPKE | named downstream reasons | 5 |
| extension member: KEM | named downstream reason | 1 |
| extension member: P256/P384/P521 | named downstream reasons | 6 |
| extension member: SecureEnclave | named downstream reasons | 5 |
| not a function | initializer ambiguous | 8 |
| not a function | receiver parent not resilient | 24 |
| not a function | throwing init | 20 |
| not a function | unsupported property type | 84 |
| nested Curve25519 member | throwing receiver method | 1 |
| nested SecureEnclave member | metatype-self | 2 |
| **Total** | | **166** |

This is a refusal reclassification, not an admission. It also changes the
standing initializer-kind population: CryptoKit 35→7 and Foundation 456→448,
with SwiftUI unchanged at 600. The permanent initializer census preserves that
dependency and still proves 0/0/0 sole/lost/changed.

## Measured admission

[PROVED] The standing candidate census found 91 non-selected receiver paths.
Selecting each independently produced exactly six winners and 85 exact zeros:

- `P256.KeyAgreement.PrivateKey`
- `P256.Signing.PrivateKey`
- `P384.KeyAgreement.PrivateKey`
- `P384.Signing.PrivateKey`
- `P521.KeyAgreement.PrivateKey`
- `P521.Signing.PrivateKey`

Each winner contributes its `init(compactRepresentable: Bool)` and
`pemRepresentation` getter. Regeneration against the parser-only baseline
therefore moves CryptoKit from 59/463 to 71/451: twelve gained, zero lost, and
zero changed identities or symbols among common accepted indexes. The complete
identity and symbol list is retained in
`nist-private-key-valuechains-2026-08-22.json`.

Refusal conservation closes exactly:

| Refusal reason | Before | After | Delta |
| --- | ---: | ---: | ---: |
| `initializer is ambiguous or unsupported` | 12 | 6 | -6 |
| `unsupported property type` | 125 | 119 | -6 |
| **Total refused** | **463** | **451** | **-12** |

The positive movement control removes the already-admitted
`HPKE.Ciphersuite` chain and moves 59→54. A fabricated candidate changes no
accepted index. These controls prove the candidate counter is neither empty
nor globally permissive.

## ABI and symbol controls

[PROVED] A fresh caller-side probe was compiled with:

```text
xcrun swiftc -emit-ir -Onone -parse-as-library \
  -target arm64-apple-macos26.0 -sdk "$SDK" \
  docs/specs/nist-private-key-valuechains-probe-2026-08-22.swift \
  -o ~/tmp/swiftgo-k7-evidence/nested_private_keys.ll
xcrun dyld_info -exports \
  /System/Library/Frameworks/CryptoKit.framework/CryptoKit \
  > ~/tmp/swiftgo-k7-evidence/cryptokit.exports.txt
```

For all six types, caller IR declares the initializer as `swiftcc void` with
an indirect `sret` result and one `i1` argument, and the getter as
`swiftcc { i64, ptr }` with `swiftself`. Those are the already-shipping
resilient receiver, Bool parameter, and Swift.String result paths.

The dyld export artifact is non-empty at 1,826 lines. All twelve candidate
symbols and three known-positive controls are present; a fabricated symbol is
absent. The retained artifact records SHA-256 hashes for the source, IR, and
export list. No `nm` result is used.

## Call proof and differential boundary

[PROVED] `TestK7NestedPrivateKeysAgreeWithGoAndSwift` calls every admitted
initializer with `compactRepresentable=true`, then calls every PEM getter.
Go's independent `crypto/x509` parser accepts each returned PKCS#8 key as an
ECDSA private key on exactly P-256, P-384, or P-521. A fresh Swift program then
parses the same Go-returned PEM through the exact CryptoKit nominal, re-emits
the identical PEM bytes, and checks that the public key has a compact
representation. `swiftc` absence is a hard failure.

These getters are randomized. Constructing an independent key on each side of
the generic differential cannot yield equal PEM bytes, so the verification
input names each getter explicitly as externally checked and cites the K7
gate. Generator validation rejects empty, duplicate, source-less, or
non-accepted entries. A movement test proves the ordinary generated case and
helper are present without that policy and that only the named property is
removed with it. Acceptance therefore does not silently imply an exact-value
generic differential for randomized results.

[PROVED] The mutation gate runs the unmodified K7 call proof first. One mutant
skips the P256 Signing initializer; another returns an empty PEM without
calling its getter. Both are caught by K7 assertions, not build failures or
faults.

## Commands

```text
go test -count=1 -timeout 90m ./swiftinterface -run 'TestK7|TestK5|TestK6' -v
go test -count=1 -timeout 90m ./swiftgen -run 'TestK7NestedValueChainCandidatesMoveExactlyTwelveDeclarations|TestExternalPropertyOracle' -v
go test -count=1 -timeout 90m ./internal/cryptokit -run 'TestK1ConformanceAccounting|TestK1GeneratedFilesMatchTheirManifest|TestK7NestedPrivateKeys' -v
go test -count=1 -timeout 90m -tags swiftgenmutation ./swiftgen -run '^TestK7NestedPrivateKeyMutationTeeth$' -v
```

## Repository validation

[PROVED] The final generated tree passed:

```text
go test -count=1 -timeout 90m ./...
```

The tagged SwiftUI oracle was run separately so the untagged package result
could not masquerade as coverage:

```text
go test -count=1 -timeout 90m -tags swiftuioracle \
  ./internal/swiftuiprobe -v
```

It failed in the already-recorded T10, T13, T16, T17, T21, T22, and T23
families, then aborted in the known intermittent `TestT29CompiledKeyPath`
SIGSEGV after 67.612 seconds. Because the process aborted, that run is not a
complete red-set census and is not reported as one. K7 changes no SwiftUI
source or generated output.
