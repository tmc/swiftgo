# HPKE Ciphersuite order-independent nested admission — 2026-08-22

Status: **PROVED and admitted** on macOS 26, Darwin/arm64.

## Finding

CryptoKit prints `HPKE.Ciphersuite` in a module-qualified extension at interface
lines 111–124, but does not print the top-level `HPKE` enum until line 610. The
K5 parser path looked for the extension's local parent only among declarations
already consumed. The same declaration parsed correctly when the parent came
first and conservatively but wrongly remained an extension member when the
parent came later.

The constraint was parser order, not Swift ABI. The fix buffers the interface,
makes the ordinary pass, and makes a second pass only when that first pass finds
a public struct directly inside a simple local extension whose unique usable
parent is present elsewhere in the same interface. The second pass reads the
parent facts from the first; it does not infer them from the extension name.

The conservative boundary is unchanged. Unqualified, foreign, constrained,
conforming, generic-parent and ambiguous-parent controls all remain refused.

## Preregistered measurement

The measurement compared accepted indexes, identities and symbols over the
same 522 CryptoKit declarations.

| Arm | Accepted | Refused | Gained | Lost | Changed symbols at common accepted indexes |
| --- | ---: | ---: | ---: | ---: | ---: |
| committed K5 baseline | 54 | 468 | — | — | — |
| order-independent parse only | 54 | 468 | 0 | 0 | 0 |
| parse plus explicit `HPKE.Ciphersuite` value-chain selection | 59 | 463 | 5 | 0 | 0 |

Thus the parser correction alone is not an admission. The existing explicit
value-chain mechanism is the admission, and it names exactly one new type.
The retained measurement is
`hpke-ciphersuite-order-independent-2026-08-22.json`; its scratch predecessor
was `~/tmp/swiftgo-k6-hpke-measure-2026-08-22.json`, SHA-256
`78fc82d2d6c650119ad6af3d1d5b2f8f5f5af968de9929bf164f4cb36e13ae67`.

The five gains are:

| Index | Identity | Symbol |
| ---: | --- | --- |
| 41 | `CryptoKit.HPKE.Ciphersuite.P256_SHA256_AES_GCM_256.getter` | `$s9CryptoKit4HPKEO11CiphersuiteV23P256_SHA256_AES_GCM_256AEvgZ` |
| 42 | `CryptoKit.HPKE.Ciphersuite.P384_SHA384_AES_GCM_256.getter` | `$s9CryptoKit4HPKEO11CiphersuiteV23P384_SHA384_AES_GCM_256AEvgZ` |
| 43 | `CryptoKit.HPKE.Ciphersuite.P521_SHA512_AES_GCM_256.getter` | `$s9CryptoKit4HPKEO11CiphersuiteV23P521_SHA512_AES_GCM_256AEvgZ` |
| 44 | `CryptoKit.HPKE.Ciphersuite.Curve25519_SHA256_ChachaPoly.getter` | `$s9CryptoKit4HPKEO11CiphersuiteV28Curve25519_SHA256_ChachaPolyAEvgZ` |
| 45 | `CryptoKit.HPKE.Ciphersuite.XWingMLKEM768X25519_SHA256_AES_GCM_256.getter` | `$s9CryptoKit4HPKEO11CiphersuiteV38XWingMLKEM768X25519_SHA256_AES_GCM_256AEvgZ` |

## Correctness evidence

`dyld_info -exports` returned 1,826 lines. A previously proved
`SymmetricKey.bitCount` symbol and all five symbols above were present with the
leading underscore `dyld_info` prints. A fabricated Ciphersuite getter was
absent. The all-pass/all-fail guard therefore did not fire.

A fresh oracle was compiled and run with:

```text
swiftc -Onone -target arm64-apple-macos26.0 main.swift -o oracle
```

The generated Go calls and Swift produced the same VWT-sized storage for every
constant:

| Constant | Go storage | Swift storage | Swift meaning `(kem, kdf, aead)` |
| --- | --- | --- | --- |
| `P256_SHA256_AES_GCM_256` | `000001` | `000001` | `P256_HKDF_SHA256, HKDF_SHA256, AES_GCM_256` |
| `P384_SHA384_AES_GCM_256` | `010101` | `010101` | `P384_HKDF_SHA384, HKDF_SHA384, AES_GCM_256` |
| `P521_SHA512_AES_GCM_256` | `020201` | `020201` | `P521_HKDF_SHA512, HKDF_SHA512, AES_GCM_256` |
| `Curve25519_SHA256_ChachaPoly` | `030002` | `030002` | `Curve25519_HKDF_SHA256, HKDF_SHA256, chaChaPoly` |
| `XWingMLKEM768X25519_SHA256_AES_GCM_256` | `040001` | `040001` | `XWingMLKEM768X25519, HKDF_SHA256, AES_GCM_256` |

On this host the VWT reports size 3, stride 3 and alignment 1. Those numbers
are observations, not a layout promise; the generated wrapper obtains size and
destruction from the live type metadata.

The RED-first parser test failed before the fix because the parent-after form
lost the nested typealias and receiver. The generated call gate separately
failed to compile before regeneration because all five APIs were absent. Under
`swiftgenmutation`, the null control passed and routing only P256's call to the
P384 symbol was caught by the Go-versus-Swift storage assertion.

## Refusal conservation

Parser correction also gives the unaccepted Ciphersuite declarations their
actual identities and downstream reasons. Every bucket movement closes:

| Refusal reason | Before | After | Delta |
| --- | ---: | ---: | ---: |
| `unsupported-shape: member of extension CryptoKit.HPKE; nested extension` | 16 | 11 | -5 |
| `not a function; only functions are bound` | 212 | 208 | -4 |
| `unsupported property type` | 38 | 41 | +3 |
| `initializer is ambiguous or unsupported` | 3 | 4 | +1 |
| `member of extension HPKE; no receiver wrapper is built for that type` | 6 | 5 | -1 |
| `receiver parent is not a resilient struct` | 25 | 26 | +1 |
| **Total refused** | **468** | **463** | **-5** |

Indices 46–48 are the `kem`, `kdf` and `aead` getters moving from the generic
non-function label to unsupported property types. Index 49 is the Ciphersuite
initializer moving to the initializer refusal. Index 40 is the Ciphersuite
nominal moving from an extension-wrapper refusal to the resilient-struct
receiver refusal. No declaration is hidden in “smaller movements.”

The frozen histogram head remains governed by `not a function; only functions
are bound`, now 208 rows. Its 15 buckets at five or more rows cover 395 of 463
refusals.

## Commands

```text
go test -count=1 -timeout 90m ./swiftinterface -run 'TestK5|TestK6' -v
go test -count=1 -timeout 90m ./swiftgen -run TestK6HPKECiphersuiteMovesExactlyFiveDeclarations -v
go test -count=1 -timeout 90m ./internal/cryptokit -run 'TestK1ConformanceAccounting|TestK1GeneratedFilesMatchTheirManifest|TestK5InsecureValueChainsAreCommitted|TestK6HPKECiphersuites' -v
go test -count=1 -timeout 90m -tags swiftgenmutation ./swiftgen -run TestK6HPKECiphersuiteMutationTeeth -v
xcrun dyld_info -exports /System/Library/Frameworks/CryptoKit.framework/CryptoKit
```

## Repository validation

`go test -count=1 -timeout 90m ./...` passed after regeneration and after the
new tagged tooth was added to the untagged mutation manifest. The manifest gate
first went RED on the omitted row; that failure was not bypassed.

The separate SwiftUI oracle command was also run with its required tag:

```text
go test -count=1 -timeout 90m -tags swiftuioracle ./internal/swiftuiprobe -v
```

It reached the already-recorded T10/T13/T16/T17/T21/T22/T23 failures and then
aborted at the known intermittent `TestT29CompiledKeyPath` SIGSEGV after 48.839
seconds. Because the process aborted, that run is not a complete red-set census
and is not reported as one. This slice changes neither SwiftUI nor its probe.

## Coverage boundary, 2026-08-22

[PROVED] The five accepted Ciphersuite getters produce no row in the generated
differential. Their names occur zero times in `cryptokit.gen_test.go`. This is
the emitter's explicit value-result rule, not a missing regeneration:
`emitVerify` skips a binding whose `ValueResult` has no receiver wrapper, since
it has no lowered property through which both Go and Swift can render the
opaque value. Ciphersuite has no such receiver property. By contrast, an
integer result such as `SHA3_256Digest.byteCount` is emitted into the generated
differential.

The five getters are therefore covered by the hand-written
`TestK6HPKECiphersuitesAgreeWithSwift`, which calls every generated API and
compares its VWT-sized storage with a freshly compiled Swift program. The K6
mutation tooth separately proves that routing one getter to a sibling symbol
reddens that assertion. For this result shape, acceptance does not imply a
generated-differential row; the K6 gate is the oracle.
