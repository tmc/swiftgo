# CryptoKit.Insecure nested value chains, 2026-08-22

## Preregistered measurement

[PROVED] The first counterfactual used a full `Generator.Generate` rerun and
compared accepted indices rather than reading the sole-refusal switch. With
the committed six value-chain names it reproduced 42 accepted and 480 refused.
Adding `Insecure.SHA1` and `Insecure.MD5`, while supplying the nested nominal
facts the parser had dropped, produced 54 accepted and 468 refused: twelve
gained, zero lost, and zero changed symbol lists among the 42 common accepted
declarations.

The implementation gate repeats the measurement against the real SDK
interface and dylib. It runs the generator once with the six committed names
and once with the two additions, then freezes the exact twelve identities and
symbols. It does not use the counterfactual switch that was previously found
to over-lift a gate.

The twelve gains are:

| index | identity |
| ---: | --- |
| 176 | `CryptoKit.Insecure.SHA1.blockByteCount.getter` |
| 177 | `CryptoKit.Insecure.SHA1.byteCount.getter` |
| 178 | `CryptoKit.Insecure.SHA1.init()` |
| 179 | `CryptoKit.Insecure.SHA1.update:bufferPointer=Swift.UnsafeRawBufferPointer#false` |
| 180 | `CryptoKit.Insecure.SHA1.finalize->CryptoKit.Insecure.SHA1.Digest` |
| 182 | `CryptoKit.Insecure.MD5.blockByteCount.getter` |
| 183 | `CryptoKit.Insecure.MD5.byteCount.getter` |
| 184 | `CryptoKit.Insecure.MD5.init()` |
| 185 | `CryptoKit.Insecure.MD5.update:bufferPointer=Swift.UnsafeRawBufferPointer#false` |
| 186 | `CryptoKit.Insecure.MD5.finalize->CryptoKit.Insecure.MD5.Digest` |
| 335 | `CryptoKit.Insecure.SHA1Digest.byteCount.getter` |
| 341 | `CryptoKit.Insecure.MD5Digest.byteCount.getter` |

## Parser and admission boundary

[PROVED] The parser formerly collapsed both nested aliases into one key,
`CryptoKit.Digest`. The RED-first parser gate requires the distinct mappings

```
CryptoKit.Insecure.SHA1.Digest = CryptoKit.Insecure.SHA1Digest
CryptoKit.Insecure.MD5.Digest  = CryptoKit.Insecure.MD5Digest
```

and requires that no `CryptoKit.Digest` key exist. It also checks the nested
receiver facts. Before the fix, both qualified keys were absent, the collapsed
key was present, and every nested declaration retained extension scope.

[PROVED] Correct parsing is not admission. The first implementation let every
newly nameable nested static and receiver path proceed. The independent Plan
013 LWCR gate went from its frozen four accepted declarations to 45. That
`4 -> 45` failure caught an over-broad admission before regeneration. The
generator now requires a nested static or extension-nested receiver to belong
to the explicit value-chain closure: a selected receiver or an owned result a
selected chain returns. The same LWCR gate is back to exactly four, including
its generated-package differential. Unqualified, foreign, constrained,
conforming, generic and ambiguous extension shapes retain their conservative
path.

## Execution proof

[PROVED] Before regeneration, `TestK5InsecureValueChainsAreCommitted` failed
with 42/480 and twelve assertions naming the absent identities. The generated
package was then regenerated from the eight-name input and reports 54/468.

[PROVED] `TestK5InsecureHashesAgreeWithGoAndSwift` calls both initializers,
both update methods and both finalizers over the empty message, one-update
`abc`, three-update `abc`, and a one-mebibyte unevenly chunked message. Every
digest agrees with Go's independent `crypto/sha1` or `crypto/md5`
implementation and with a freshly compiled Swift program using CryptoKit.

[PROVED] `TestK5InsecureCountsAndStorageMatchSwift` calls all six static
getters and compares them with freshly compiled Swift. It also checks each
digest's VWT-sized storage against Swift `MemoryLayout`: SHA1Digest carries 20
logical digest bytes in 24 bytes of resilient storage, while MD5Digest uses 16
logical and 16 storage bytes. `TestK5InsecurePlansNameTheirOwnSymbols` freezes
the twelve declaration symbols and four required metadata accessors.

[PROVED] The mutation tooth first runs the unmodified Go-vs-Swift gate green,
then removes only the generated Insecure.SHA1 update call. A digest assertion
catches the mutant; the child still builds and does not fault.

```
go test -count=1 -tags swiftgenmutation -timeout 90m ./swiftgen \
  -run '^TestK5InsecureMutationTeeth$' -v
```

## Refusal-family conservation

Correct nested scope exposes downstream blockers for unselected nested
nominals. This is a refusal-only reclassification apart from the twelve
accepted rows above. The full conservation identity is:

| refusal reason | before | after | delta |
| --- | ---: | ---: | ---: |
| `not a function; only functions are bound` | 248 | 212 | -36 |
| `unsupported property type` | 11 | 38 | +27 |
| `receiver parent is not a resilient struct` | 7 | 25 | +18 |
| `unsupported-shape: member of extension CryptoKit.Insecure; nested extension` | 12 | 0 | -12 |
| `member of extension Insecure; no receiver wrapper is built for that type` | 4 | 0 | -4 |
| `throwing receiver method; x20 self and x21 are separate measurements and B4 made only the second` | 0 | 4 | +4 |
| `throws-unmeasured: throwing init; only a throwing function's error register is measured` | 1 | 5 | +4 |
| `metatype-self: static method; self is type metadata, which is not obtained` | 1 | 4 | +3 |
| `unsupported-shape: member of extension CryptoKit.XWingMLKEM768X25519; nested extension` | 3 | 0 | -3 |
| `member of extension ChaChaPoly; no receiver wrapper is built for that type` | 2 | 0 | -2 |
| `member of extension HPKE; no receiver wrapper is built for that type` | 8 | 6 | -2 |
| `member of extension MLDSA65; no receiver wrapper is built for that type` | 2 | 0 | -2 |
| `member of extension MLDSA87; no receiver wrapper is built for that type` | 2 | 0 | -2 |
| `member of extension MLKEM1024; no receiver wrapper is built for that type` | 2 | 0 | -2 |
| `member of extension MLKEM768; no receiver wrapper is built for that type` | 2 | 0 | -2 |
| `member of extension XWingMLKEM768X25519; no receiver wrapper is built for that type` | 2 | 0 | -2 |
| `property accessor is unresolved or unsupported` | 11 | 13 | +2 |
| `unsupported-shape: inout parameter of type Swift.Hasher; only a whole-word integer pointee's storage is measured` | 6 | 8 | +2 |
| `unsupported-shape: member of extension CryptoKit.MLKEM1024; nested extension` | 2 | 0 | -2 |
| `unsupported-shape: member of extension CryptoKit.MLKEM768; nested extension` | 2 | 0 | -2 |
| `initializer is ambiguous or unsupported` | 2 | 3 | +1 |
| `unmeasured: Array parameter result` | 0 | 1 | +1 |
| `unsupported-shape: member of extension CryptoKit.ChaChaPoly; nested extension` | 1 | 0 | -1 |
| **all refusals; unchanged families cancel** | **480** | **468** | **-12** |

The four headline movements `-36 + 27 + 18 - 12` net to `-3`; the other
nineteen named rows net to `-9`, closing exactly on the twelve accepted
declarations. No row disappears into an unnamed family.

The frozen histogram head still includes every family with at least five
rows. The newly governing threshold-edge entrant is `throws-unmeasured:
throwing init; only a throwing function's error register is measured`, which
moves from one to exactly five. It ties the existing five-row
`generic-runtime: ... S : Foundation.DataProtocol` and `member of extension
SecureEnclave` families at the threshold. Fifteen frozen families now cover
401 of 468 refusals.

## Commands

```
go test -count=1 -timeout 90m ./swiftinterface \
  -run '^TestK5QualifiedExtensionNestedTypesKeepTheirReceiver$' -v
go test -count=1 -timeout 90m ./swiftgen \
  -run '^(TestK5InsecureValueChainsMoveExactlyTwelveDeclarations|TestPlan013LWCRRoundTrip)$' -v
go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e \
  -valuechains SHA256,SHA384,SHA512,SHA3_256,SHA3_384,SHA3_512,Insecure.SHA1,Insecure.MD5 \
  -verify-samples internal/cryptokit/verify_samples.json \
  /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface \
  CryptoKit /System/Library/Frameworks/CryptoKit.framework/CryptoKit \
  -o internal/cryptokit
go test -count=1 -timeout 90m ./internal/cryptokit -run '^TestK5' -v
```
