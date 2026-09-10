# CoreML Linear Prediction Service Example

This package provides a bounded, end-to-end implementation of the CoreML linear prediction workload (`ML-F0-1`) using SwiftGo.

## Architecture and Scope Boundaries

- **Helper-mediated workload qualification**: Production Go consumes a minimal, disclosed Swift adapter (`CoreMLLinearService.swift`) compiled as a dynamic library with library evolution enabled. Go bindings are generated via `swiftgo gen` and run under `CGO_ENABLED=0`.
- **Type lowering**: The Swift adapter converts Go/Swift `Double` scalars into typed `Float32` `MLMultiArray` model inputs, invokes synchronous CoreML inference, and converts the `Float32` output multiarray scalar back to a `Double` result.
- **Distinct from direct overlay / ObjC ABI lowering**: This workload qualifies real CoreML inference execution, typed Float32[3] inputs/outputs, model lifecycle, error handling, and deterministic ARC teardown through a helper bridge. It does **not** qualify direct Objective-C selector lowering or the unavailable CoreML Swift overlay in `swiftgen`. In historical checkpoint F1, 0/2 indexed CoreML Swift declarations were reported; the 13 Objective-C selectors were not measured and must not be reported as a measured absence of selector support.
- **Bounded ownership claim**: The observed deinitialization counter tracks the lifecycle and ARC deallocation of the Swift `CoreMLLinearService` adapter object. Deeper framework internals (Apple's `MLModel`, `MLMultiArray`, feature providers, and Espresso backend buffers) are managed by the CoreML runtime and their internal object lifetimes are unmeasured.

## Model Asset Provenance

- **Source model**: `swiftgen/testdata/f0/f0-linear.mlmodel` (108 bytes, sha256 `1eac08b03c7127b680291020572680db45794b4b621ddfeae47919cf2e363a6d`).
- **Architecture**: 1-layer inner product neural network with weights `[2.0, 3.0, -1.0]` and bias `5.0`.
- **Mathematical formula**: $y = 2x_0 + 3x_1 - x_2 + 5$.
- **Compilation**: compiled with `xcrun coremlcompiler compile` to `f0-linear.mlmodelc`.
- **Independent oracle cross-check**: `internal/fixture/f0_coremml_oracle.swift` is executed during build and test to independently verify model outputs:
  - `[1.5, -2.25, 4.0]` -> `-2.750000`
  - `[0.0, 0.0, 0.0]` -> `5.000000`

## Discriminating Inputs & Numerical Verifications

Positive numerical assertions require finite values (`!math.IsNaN` and `!math.IsInf`) before checking floating-point tolerance:

| Input $(x_0, x_1, x_2)$ | Expected Output $y$ | Verification |
|---|---|---|
| `[1.5, -2.25, 4.0]` | `-2.750000` | $2(1.5) + 3(-2.25) - 4.0 + 5.0 = -2.75$ |
| `[0.0, 0.0, 0.0]` | `5.000000` | Bias term $5.0$ |
| `[1.0, 2.0, 3.0]` | `10.000000` | $2(1) + 3(2) - 3 + 5.0 = 10.0$ |
| `[-1.0, -1.0, -1.0]` | `1.000000` | $2(-1) + 3(-1) - (-1) + 5.0 = 1.0$ |

## Lifecycle, Arms, and Negative Controls

1. **Unloaded state control**: `service.IsLoaded()` returns false before model load; `service.Predict3()` returns `NaN`.
2. **Invalid model path**: `service.LoadModel("/nonexistent")` returns -1 without crash or state corruption, leaving state unloaded.
3. **Valid model path**: `service.LoadModel(modelPath)` returns 0 and sets `service.IsLoaded()` to true.
4. **Full-work no-op arm (`COREML_ARM=noop`)**: executes the entire consumer lifecycle (model load, all predictions with identity transform $+0.0$, deinit accounting, handle close) and exits 0 with full receipts.
5. **Swapped-input mutant (`COREML_ARM=mutant_swap`)**: swaps $x_0$ and $x_1$ in `predict3(1.5, -2.25, 4.0)`. The model yields $1.000000$ instead of $-2.750000$. The child detects the semantic mismatch, carries out full graceful teardown, emits `CLEANUP_RECEIPT`, and exits with code 1.
6. **Planted NaN mutant (`COREML_ARM=mutant_nan`)**: simulates an inference failure returning NaN. Caught by `checkScalar`, carries out full teardown, emits `CLEANUP_RECEIPT`, and exits with code 1.
7. **Omitted close control**: omits `service.Close()`. Verified to yield deinit delta 0 (adapter alive), fails cleanup receipt, and exits 1. Exact repair closing the service yields deinit delta 1.
8. **Manifest replay & execution**: `swiftgo gen` reproduces `generated/coremlservice` byte-for-byte from `swiftgen.json`, and the replayed package artifact is compiled and executed.

## Build and Run

Run the full build and verification script:

```sh
./example/coremlservice/build.sh
```

Run tests directly:

```sh
go test -v -tags coremlservice ./example/coremlservice/...
```
