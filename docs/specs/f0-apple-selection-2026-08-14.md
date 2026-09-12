# F0 Apple scenario selection — 2026-08-14

Status: milestone F0 freeze, complete. [INFERRED: milestone definition from
`docs/specs/generic-interop-roadmap-2026-08-14.md` milestone table, row F0]

F0 selects and freezes one useful CryptoKit scenario and one useful CoreML
scenario from the live macOS SDK on this machine. This is selection, not
implementation: no generator, runtime, parser, or product code changed. The
deliverable is the frozen selection manifest, two baseline Swift oracle
programs, the CoreML model asset, and the gate that reads the selection back
from disk and bites on mutation.

The selected scenarios:

| ID | module | scenario | declaration closure | oracle output identity |
| --- | --- | --- | --- | --- |
| CK-F0-1 | CryptoKit | HMAC-SHA256 over a fixed key and message | 18 indexed swiftinterface declarations + 1 named parser-gap entry | `8cff724878cd9d023165dfd7add7dbe73e79572c3a8af6683a506c92c6a75eed` |
| ML-F0-1 | CoreML | linear model load, typed input, predict, typed output | 2 swiftinterface anchors + 13 ObjC selector entries + 7 header hashes | `-2.750000` |

The frozen facts live in `swiftgen/testdata/f0/f0-selection.json` and are
read back by `swiftgen/selection_gate_test.go` from disk, never from an
in-memory result. [PROVED: `go test -count=1 -run '^TestF0Selection' ./swiftgen`]

## 1. Environment and inputs

| Fact | Value |
| --- | --- |
| host | macOS 26.6.1 (build 25G76), Darwin arm64 [PROVED: `sw_vers`] |
| SDK | MacOSX27.0.sdk at `/Applications/Xcode-beta.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX27.0.sdk` [PROVED: `xcrun --sdk macosx --show-sdk-path`] |
| swiftc | Apple Swift 6.4 (swiftlang-6.4.0.30.4), target arm64-apple-macosx26.0 [PROVED: `swiftc --version`] |
| go | go1.26.3 darwin/arm64 [PROVED: `go version`] |
| coremltools | 9.0 on Python 3.14.6 (used only to author the model asset) [PROVED: `python3 -c "import coremltools"`] |

Census read back from disk on this host (command
`go run ./cmd/swiftgo census -config ... -o census-report.json`, inputs pinned
with `expected_total`):

```text
CoreML-sdk27-host26.6.1       total=383 accepted=0 refused=383
CryptoKit-sdk27-host26.6.1    total=527 accepted=0 refused=527
```

[PROVED: `jq '.inputs[] | {total, accepted, refused}' census-report.json`]

## 2. Interface provenance and the arm64e tension

Both SDK interfaces are built for `arm64e-apple-macos27.0`, and generation
correctly refuses both. The census publishes the refusal verbatim for each
input:

```text
interface header: target "arm64e-apple-macos27.0" is arm64e; swiftgo generates for arm64 only
```

[PROVED: `censusHeader.generation_refusal` in census-report.json for both
inputs; READ: `swiftinterface/header.go@a81885ee4f55:122-174` and `swiftgen/swiftgen.go`
target constants]

The roadmap section 9 lists arm64e as a separate architecture program whose
first completion target remains macOS arm64. F0 therefore selects and freezes
against the only interface the SDK publishes, records the tension, and does
not claim that any declaration is generatable today. F1 must resolve this
tension before the selected scenarios stop being zero: either an arm64 SDK
interface becomes available, or the project explicitly extends the target
matrix to arm64e. [INFERRED: the refusal text is the reason the current
accepted count is 0; READ: `docs/specs/generic-interop-roadmap-2026-08-14.md`
section 9]

The interface files and their hashes (SHA-256 of the on-disk file):

| module | interface (relative to SDK root) | sha256 | parsed total |
| --- | --- | --- | --- |
| CryptoKit | `System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface` | `438e51dae27430fc2d243c9bf644f4106007e99a7958965c828af23926e82c90` | 527 |
| CoreML | `System/Library/Frameworks/CoreML.framework/Versions/A/Modules/CoreML.swiftmodule/arm64e-apple-macos.swiftinterface` | `2d957bab68035c3cc2865ef4cce224dc710ca4d51d4c3bd7956d060b72e0dcb9` | 383 |

[PROVED: `shasum -a 256` on both files; the totals are the fresh parse counts
in the census report, `len(f.Decls)`]

## 3. Scenario CK-F0-1: CryptoKit HMAC-SHA256

An executable value-heavy scenario: a fixed 32-byte key and a fixed message
are turned into a non-trivial `HashedAuthenticationCode<SHA256>` value by the
static generic `HMAC<SHA256>.authenticationCode`, the MAC is converted to a
hex string through its buffer API, the MAC validates the message, the same
message is hashed one-shot and incrementally with `SHA256`, and a key rebuilt
from the same bytes produces the same MAC. Every output is deterministic.

### 3.1 Declaration closure

The closure is the set of CryptoKit swiftinterface declarations the oracle's
call path resolves, frozen by parse index and identity. The readback parses
the live interface and requires each frozen identity at its frozen index.

| index | identity | role |
| --- | --- | --- |
| 37 | `CryptoKit..HMAC<H>` | generic struct `HMAC<H>`, `H: HashFunction` |
| 40 | `CryptoKit.HMAC.authenticationCode:for=D#false:using=CryptoKit.SymmetricKey#false->CryptoKit.HMAC<H>.CryptoKit.MAC` | static generic one-shot MAC |
| 42 | `CryptoKit.HMAC.isValidAuthenticationCode:=CryptoKit.HMAC<H>.CryptoKit.MAC#false:authenticating=D#false:using=CryptoKit.SymmetricKey#false->Swift.Bool` | static generic validation |
| 47 | `CryptoKit..HashedAuthenticationCode<H>` | generic MAC value struct |
| 48 | `CryptoKit.HashedAuthenticationCode.byteCount.getter` | MAC length |
| 50 | `CryptoKit.HashedAuthenticationCode.withUnsafeBytes:=(Swift.UnsafeRawBufferPointer) throws -> R#false->R` | MAC buffer conversion |
| 64 | `CryptoKit.Digest.==:lhs=Self#false:rhs=Self#false->Swift.Bool` | digest equality control |
| 96 | `CryptoKit..SHA256` | hasher struct |
| 97 | `CryptoKit.SHA256.init()` | hasher construction |
| 98 | `CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false` | incremental update |
| 99 | `CryptoKit.SHA256.finalize->CryptoKit.SHA256.CryptoKit.Digest` | digest finalization |
| 129 | `CryptoKit..SymmetricKey` | key value struct |
| 137 | `CryptoKit.SymmetricKey.==:lhs=CryptoKit.SymmetricKey#false:rhs=CryptoKit.SymmetricKey#false->Swift.Bool` | key equality control |
| 147 | `CryptoKit.HashFunction.hash:data=D#false->Self.Digest` | `@inlinable` one-shot hash |
| 149 | `CryptoKit.HashFunction.update:data=D#false` | `@inlinable` update |
| 185 | `CryptoKit.MessageAuthenticationCode.==:lhs=Self#false:rhs=Self#false->Swift.Bool` | MAC equality control |
| 329 | `CryptoKit..SHA256Digest` | digest value struct |
| 331 | `CryptoKit.SHA256Digest.withUnsafeBytes:=(Swift.UnsafeRawBufferPointer) throws -> R#false->R` | digest buffer conversion |

**closure denominator: 18** indexed declarations, frozen in
`f0-selection.json`. [PROVED: every identity and index verified against a
fresh parse by the manifest generator and by `TestF0SelectionGate`]

Named gap entry (not indexed; the parser does not retain it):

| interface line | text | note |
| --- | --- | --- |
| 445 | `public init<D>(data: D) where D : Foundation::ContiguousBytes` | `SymmetricKey.init<D>(data:)` prints as a generic initializer. The parser matches `init(` and does not retain `init<`, so this declaration is absent from the 527-declaration census view. It is the oracle's deterministic key constructor and a named F1 blocker for this exact declaration: F1 must either teach the parser the `init<` form or bind the mangled generic initializer symbol directly. [READ: `swiftinterface/swiftinterface.go:314-317` (the `init(` match)] |

Conformance anchors (raw text the readback requires in the interface, needed
by F1's generic substitution and witness resolution):

| interface line | text |
| --- | --- |
| 133 | `public struct HMAC<H> : Swift::Sendable where H : CryptoKit::HashFunction {` |
| 150 | `public struct HashedAuthenticationCode<H> : CryptoKit::MessageAuthenticationCode, Swift::Sendable where H : CryptoKit::HashFunction {` |
| 464 | `extension CryptoKit::SymmetricKey : Swift::Equatable {` |
| 1775 | `extension CryptoKit::SHA256 : CryptoKit::HashFunction {}` |
| 1789 | `extension CryptoKit::SHA256Digest : CryptoKit::Digest {}` |

### 3.2 Output semantics

The oracle prints, in order:

1. `mac.hex` — hex of the HMAC-SHA256 over the fixed message with the fixed key.
2. `mac.byteCount` — 32.
3. `valid` — `isValidAuthenticationCode` over the same message.
4. `wrongMessageValid` — the same MAC authenticated against a different
   message; must be `false`.
5. `sha256.hex` — hex of `SHA256.hash(data:)` of the same message.
6. `incrementalEqual` — incremental `SHA256` finalize equals the one-shot digest.
7. `keyRoundTripEqual` — a key rebuilt from the same bytes yields the same MAC.
8. `keyEqual` — the rebuilt key equals the original.

### 3.3 Baseline Swift program and oracle

Program: `internal/fixture/f0_cryptokit_oracle.swift` (sha256
`75917025d7008f55ff564b065e30e3154b71e9ef2aa53295a645fc4a6d6e7c69`).
Compile and run:

```sh
swiftc -O internal/fixture/f0_cryptokit_oracle.swift -o f0-cryptokit-oracle
./f0-cryptokit-oracle
```

Frozen output (`swiftgen/testdata/f0/f0-cryptokit-oracle.out`, sha256
`489d2d4cb76060cec532e501abfc3f0ad947635d566f1d0c79dae45447b2b4ee`):

```text
mac.hex=8cff724878cd9d023165dfd7add7dbe73e79572c3a8af6683a506c92c6a75eed
mac.byteCount=32
valid=true
wrongMessageValid=false
sha256.hex=56e973f73ff687a63f60bb3c106aa97d77b5acfd85ccab756415e64a6f484aa6
incrementalEqual=true
keyRoundTripEqual=true
keyEqual=true
```

Determinism: two consecutive runs are byte-identical. [PROVED: `cmp` on the
two outputs]. The two hex values are cross-validated against independent
implementations: Python `hmac.new(key, msg, hashlib.sha256)` and
`hashlib.sha256(msg)` and `shasum -a 256` produce the identical hex strings.
[PROVED: command output above]

## 4. Scenario ML-F0-1: CoreML linear predict

An executable class-heavy scenario: a compiled linear model is loaded through
`MLModelConfiguration` + `MLModel`, a typed `MLMultiArray` input is
constructed, prediction runs synchronously, the typed output is read back,
and every owned value (configuration, model, multi-array, provider,
prediction) closes deterministically at scope teardown. The model computes
`y = 2*x0 + 3*x1 - x2 + 5` with Float32 `[3]` input and Float32 `[1]` output,
so expected values are hand-checkable.

### 4.1 Input asset: the model

Source asset: `swiftgen/testdata/f0/f0-linear.mlmodel` (108 bytes, sha256
`1eac08b03c7127b680291020572680db45794b4b621ddfeae47919cf2e363a6d`). It is a
one-layer neural network (inner product with weights `[2.0, 3.0, -1.0]` and
bias `5.0`), authored reproducibly:

```sh
python3 - <<'EOF'
import coremltools as ct, numpy as np
from coremltools.models.datatypes import Array
from coremltools.models import neural_network
from coremltools.proto import FeatureTypes_pb2 as ft
W = np.array([[2.0, 3.0, -1.0]], dtype=np.float32)
b = np.array([5.0], dtype=np.float32)
builder = neural_network.NeuralNetworkBuilder(
    input_features=[('input', Array(3))], output_features=[('output', Array(1))])
builder.add_inner_product(name='linear', W=W, b=b, input_channels=3,
                          output_channels=1, has_bias=True,
                          input_name='input', output_name='output')
spec = builder.spec
for i in spec.description.input:
    i.type.multiArrayType.dataType = ft.ArrayFeatureType.ArrayDataType.Value('FLOAT32')
for o in spec.description.output:
    o.type.multiArrayType.dataType = ft.ArrayFeatureType.ArrayDataType.Value('FLOAT32')
ct.models.MLModel(spec).save('f0-linear.mlmodel')
EOF
```

Compile to a loadable bundle (recorded command; the compiled bundle is not
checked in):

```sh
xcrun coremlcompiler compile f0-linear.mlmodel f0-linear.mlmodelc
```

The compiled bundle predicts `-2.750000` for `[1.5, -2.25, 4.0]` and
`5.000000` for `[0, 0, 0]`, matching the hand-computed `2*1.5 + 3*(-2.25) +
(-1)*4 + 5 = -2.75` and `5`. [PROVED: oracle run against the compiled model]

### 4.2 Declaration closure

The CoreML scenario's callable entries are Objective-C selectors: `MLModel`,
`MLModelConfiguration`, `MLMultiArray`, `MLDictionaryFeatureProvider`,
`MLFeatureValue`, `MLFeatureProvider`, and `MLModelDescription` are
Objective-C classes whose initializers, prediction, and properties are not
printed in the swiftinterface. The oracle's binary resolves them as
`objc_msgSend` selectors; the selector closure below is read from `nm` of the
compiled oracle and each selector is anchored to its header declaration.
[PROVED: `nm -m f0-coremml-oracle` selector list; `grep` of each header]

Swiftinterface anchor declarations (the interface's Swift view of the same
surface; the oracle binds the ObjC twins at runtime):

| index | identity | note |
| --- | --- | --- |
| 247 | `CoreML.MLMultiArray.init(shape: [Swift.Int], dataType: CoreML.MLMultiArrayDataType, strides: [Swift.Int])` | Swift overlay constructor; the oracle's `MLMultiArray(shape:dataType:)` binds the ObjC `initWithShape:dataType:error:` |
| 378 | `CoreML.MLModel.prediction:fromFeatures=any CoreML.MLFeatureProvider#false:options=CoreML.MLPredictionOptions#false->any CoreML.MLFeatureProvider` | the interface's only sync prediction trace, printed `@available(macOS, unavailable)`; the oracle binds the ObjC `predictionFromFeatures:error:` |

Objective-C selector entries (13), each with class, selector, header, header
line, and the needle the readback requires in the header text:

| class | selector | header | line |
| --- | --- | --- | --- |
| MLModel | `modelWithContentsOfURL:configuration:error:` | MLModel.h | 41 |
| MLModel | `predictionFromFeatures:error:` | MLModel.h | 66 |
| MLModel | `modelDescription` | MLModel.h | 31 |
| MLModelConfiguration | `computeUnits` | MLModelConfiguration.h | 42 |
| MLMultiArray | `initWithShape:dataType:error:` | MLMultiArray.h | 91 |
| MLMultiArray | `objectAtIndexedSubscript:` | MLMultiArray.h | 267 |
| MLMultiArray | `setObject:atIndexedSubscript:` | MLMultiArray.h | 271 |
| MLMultiArray | `shape` | MLMultiArray.h | 59 |
| MLDictionaryFeatureProvider | `initWithDictionary:error:` | MLDictionaryFeatureProvider.h | 31 |
| MLFeatureValue | `multiArrayValue` | MLFeatureValue.h | 44 |
| MLFeatureProvider | `featureValueForName:` | MLFeatureProvider.h | 22 |
| MLModelDescription | `inputDescriptionsByName` | MLModelDescription.h | 25 |
| MLModelDescription | `outputDescriptionsByName` | MLModelDescription.h | 28 |

**closure denominator: 15** (2 swiftinterface anchors + 13 selector entries),
frozen in `f0-selection.json`. Foundation-provided entries exercised by the
oracle (`NSNumber` `initWithDouble:`/`floatValue`/`integerValue`, `NSObject`
`description` on `MLModelDescription`) are recorded in the manifest as notes,
not counted, because they are not CoreML-module declarations. [PROVED:
`nm -m f0-coremml-oracle`]

Header provenance: the seven CoreML headers above are hashed into the
manifest (e.g. `MLModel.h`
`c7fd69bf32b3c2ef70c6eb500d9002c82afc7c4122f62f4de1eab0c908229a7b`); the
readback requires each file and each selector needle.

The two absence anchors (documented, not presence-checked):
`MLModel`'s class declaration, initializer, and sync prediction are not
printed in the swiftinterface; the interface prints only the async
`prediction(from:options:)` and the unavailable `prediction(fromFeatures:)`.
The sync entry the oracle binds is the ObjC selector `predictionFromFeatures:error:`.
This makes selector/block machinery (roadmap D2) a hard dependency of F1 for
this scenario. [READ: `MLModel.h:31-98`, the swiftinterface lines 1209-1243;
PROVED: `nm` of the oracle binary]

### 4.3 Output semantics

The oracle prints, in order:

1. `model.description` — the full `MLModelDescription.description` block,
   including `input : MultiArray (Float32, 3)` and
   `output : MultiArray (Float32, 1)`.
2. `input.shape=[3]` and `input.scalars=1.500000 -2.250000 4.000000`.
3. `output.shape=[1]` and `output.scalar=-2.750000` (the expected identity).
4. `output.zero=5.000000` for the second all-zero input (model reuse, second
   owned input/provider/prediction cycle).
5. `inputName=input` and `outputName=output` from the model description.

### 4.4 Baseline Swift program and oracle

Program: `internal/fixture/f0_coremml_oracle.swift` (sha256
`0f1dc817a2fa7c8b5ed73379ecf817d1a15b0329b29282a5ac759d92728335fd`).
Compile and run:

```sh
swiftc -O internal/fixture/f0_coremml_oracle.swift -o f0-coremml-oracle
xcrun coremlcompiler compile f0-linear.mlmodel f0-linear.mlmodelc
./f0-coremml-oracle f0-linear.mlmodelc/f0-linear.mlmodelc
```

Frozen output (`swiftgen/testdata/f0/f0-coremml-oracle.out`, sha256
`d6abf88b034e2219e1d06e712eab5bd6c49d2ee98fbb2904dcd9bc9f84291b19`):

```text
model.description=
functionName: (null)
inputs: (
    "input : MultiArray (Float32, 3)"
)
outputs: (
    "output : MultiArray (Float32, 1)"
)
states: (
)
predictedFeatureName: (null)
predictedProbabilitiesName: (null)
classLabels: (null)
updatable: NO
trainingInputs: (
)
parameters: (
)
metadata: {
    MLModelAuthorKey = "";
    MLModelCreatorDefinedKey =     {
    };
    MLModelDescriptionKey = "";
    MLModelLicenseKey = "";
    MLModelVersionStringKey = "";
}
input.shape=[3]
input.scalars=1.500000 -2.250000 4.000000
output.shape=[1]
output.scalar=-2.750000
output.zero=5.000000
inputName=input
outputName=output
```

Determinism: two consecutive runs are byte-identical. [PROVED: `cmp` on the
two outputs]

## 5. Gate

Each scenario has a numbered declaration denominator (CK-F0-1: 18; ML-F0-1:
15), a deterministic Swift oracle, and no unresolved input asset or runtime
mismatch: the interfaces, headers, model, oracle programs, and frozen outputs
all exist on disk, and every selector the oracle binds is present in the SDK
headers. The census denominators (CryptoKit 527, CoreML 383, both with 0
accepted) are re-pinned and read back from disk by the same gate.

`TestF0SelectionGate` reads the manifest and the live SDK and requires them to
agree; `TestF0SelectionMutationTeeth` applies the four mutation kinds to
scratch copies. [READ: `swiftgen/selection_gate_test.go`]

Observed gate output:

```text
=== RUN   TestF0SelectionGate
--- PASS: TestF0SelectionGate (0.01s)
=== RUN   TestF0SelectionMutationTeeth
=== RUN   TestF0SelectionMutationTeeth/change_input_declaration_(CryptoKit_swiftinterface)
=== RUN   TestF0SelectionMutationTeeth/change_input_declaration_(CoreML_ObjC_header)
=== RUN   TestF0SelectionMutationTeeth/SDK_interface_hash_(CryptoKit)
=== RUN   TestF0SelectionMutationTeeth/SDK_interface_hash_(CoreML)
=== RUN   TestF0SelectionMutationTeeth/model_hash_(CoreML_asset)
=== RUN   TestF0SelectionMutationTeeth/oracle_output_hash_vector_(CryptoKit)
=== RUN   TestF0SelectionMutationTeeth/expected_identity_(CryptoKit)
=== RUN   TestF0SelectionMutationTeeth/expected_identity_(CoreML)
--- PASS: TestF0SelectionMutationTeeth (0.03s)
    --- PASS: TestF0SelectionMutationTeeth/change_input_declaration_(CryptoKit_swiftinterface) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/change_input_declaration_(CoreML_ObjC_header) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/SDK_interface_hash_(CryptoKit) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/SDK_interface_hash_(CoreML) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/model_hash_(CoreML_asset) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/oracle_output_hash_vector_(CryptoKit) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/expected_identity_(CryptoKit) (0.00s)
    --- PASS: TestF0SelectionMutationTeeth/expected_identity_(CoreML) (0.00s)
PASS
```

[PROVED: `go test -count=1 -run '^TestF0Selection' ./swiftgen -v`]

## 6. Mutation teeth

The teeth follow the repo's established shape: each mutation first proves its
target exists in the source, mutates a scratch copy (never a checked-in file),
and then requires the readback to go RED. The observed RED reasons, one per
tooth, were captured by exercising the same mutations with error printing:

1. change an input declaration (CryptoKit): the `authenticationCode` label
   `using` renamed to `usingKey` in a scratch copy of the interface, with the
   frozen hash matched to the mutated file so only the declaration readback
   can fail:
   `closure declaration at index 40: got identity "CryptoKit.HMAC.authenticationCode:for=D#false:usingKey=CryptoKit.SymmetricKey#false->...", want "CryptoKit.HMAC.authenticationCode:for=D#false:using=CryptoKit.SymmetricKey#false->..."`.
2. change an input declaration (CoreML): `predictionFromFeatures:` renamed to
   `predictionFromFeaturesX:` in a scratch copy of MLModel.h, with the frozen
   header hash matched to the mutated file:
   `ML-F0-1: selector predictionFromFeatures:error: missing from Headers/MLModel.h`.
3. SDK interface hash (CryptoKit): the frozen `interface_sha256` replaced with
   all zeros:
   `CK-F0-1 interface sha256: got 438e51..., want 0000...`.
4. SDK interface hash (CoreML): the frozen `interface_sha256` replaced with
   all zeros:
   `ML-F0-1 interface sha256: got 2d957b..., want 0000...`.
5. model hash: one byte of a scratch copy of `f0-linear.mlmodel` flipped:
   `ML-F0-1 model sha256: got cfe27f..., want 1eac08...`.
6. hash vector: one byte appended to a scratch copy of the CryptoKit oracle
   output:
   `CK-F0-1 oracle output sha256: got b019b2..., want 489d2d...`.
7. expected identity (CryptoKit): the frozen identity replaced with
   `deadbeefdeadbeef`:
   `CK-F0-1: expected identity "deadbeefdeadbeef" absent from the oracle output`.
8. expected identity (CoreML): the frozen identity replaced with `x`:
   `ML-F0-1: expected identity "x" absent from the oracle output`.

Each tooth went RED before generation: in F0 there is no generation of these
modules at all, because the interface header is refused at
`Header.Validate`, so "before generation" is vacuously true and the readback
is the milestone gate. [INFERRED: census generation refusal strings in
section 2]

## 7. Findings for the next slices

1. **arm64e tension (F1 blocker)**: both SDK interfaces are
   `arm64e-apple-macos27.0`; generation refuses the header
   (`swiftgo generates for arm64 only`). F1 needs an explicit target
   decision before any accepted count can stop being zero.
2. **`SymmetricKey.init<D>(data:)` parser gap (F1 blocker for this exact
   declaration)**: the interface prints it as a generic initializer; the
   parser matches `init(` and drops it. The closure records it as a named gap
   (interface line 445) with the interface text as the readback anchor.
3. **CoreML is an ObjC-class scenario**: `MLModel(contentsOf:configuration:)`,
   sync `prediction(from:)` (`predictionFromFeatures:error:`), `MLMultiArray`
   construction/subscript, `MLDictionaryFeatureProvider` construction, and the
   output property reads are Objective-C selectors; none are printed in the
   swiftinterface. The selector path (roadmap D2) is a hard dependency of F1.
   The interface's only sync prediction trace is marked unavailable.
4. **Inlinable members**: `SHA256.hash(data:)` and `update(data:)` are
   `@inlinable` extension members of `HashFunction` (indices 147/149); their
   bodies lower to the concrete `SHA256` declarations (indices 97-99) that are
   in the closure.

## 8. Full gates

`go build ./...`, `go vet -unsafeptr=false ./...`, and `go test ./...` all
pass on this host. `gofmt -l cmd swiftgen swiftinterface swiftcall
swiftruntime swiftmangle swiftarray swiftstring swiftui internal` lists only
the pre-existing `internal/objcblock` and `internal/swiftuiprobe` findings
already noted by the B0 ledger; none of the F0 files are listed. (A
concurrently-written `internal/census` package appeared and was formatted
while this milestone ran; it passed all gates and is not part of F0.)
[PROVED: command output]

F0 files created:

| path | purpose |
| --- | --- |
| `docs/specs/f0-apple-selection-2026-08-14.md` | this document |
| `swiftgen/selection_gate_test.go` | selection readback gate + 8 mutation teeth |
| `swiftgen/testdata/f0/f0-selection.json` | frozen selection manifest |
| `swiftgen/testdata/f0/f0-linear.mlmodel` | CoreML model source asset |
| `swiftgen/testdata/f0/f0-cryptokit-oracle.out` | frozen CryptoKit oracle output |
| `swiftgen/testdata/f0/f0-coremml-oracle.out` | frozen CoreML oracle output |
| `internal/fixture/f0_cryptokit_oracle.swift` | baseline CryptoKit oracle program |
| `internal/fixture/f0_coremml_oracle.swift` | baseline CoreML oracle program |
