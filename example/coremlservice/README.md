# CoreML Linear Prediction Service Example

This package provides a bounded, end-to-end implementation of the CoreML linear prediction workload (`ML-F0-1`) using SwiftGo.

## Architecture and Scope Boundaries

- **Helper-mediated workload qualification**: Production Go consumes a minimal, disclosed Swift adapter (`CoreMLLinearService.swift`) compiled as a dynamic library with library evolution enabled. Go bindings are generated via `swiftgo gen` and run under `CGO_ENABLED=0`.
- **Distinct from direct overlay / ObjC ABI lowering**: This workload qualifies real CoreML inference execution, typed Float32[3] inputs/outputs, model lifecycle, and deterministic ARC teardown through a helper bridge. It does **not** qualify direct Objective-C selector lowering or the unavailable CoreML Swift overlay in `swiftgen` F0 interface admission counts.

## Model Asset Provenance

- Source model: `swiftgen/testdata/f0/f0-linear.mlmodel` (108 bytes).
- Architecture: 1-layer inner product neural network with weights `[2.0, 3.0, -1.0]` and bias `5.0`.
- Mathematical formula: $y = 2x_0 + 3x_1 - x_2 + 5$.
- Compilation: compiled with `xcrun coremlcompiler compile` to `f0-linear.mlmodelc`.

## Discriminating Inputs

| Input $(x_0, x_1, x_2)$ | Expected Output $y$ | Verification |
|---|---|---|
| `[1.5, -2.25, 4.0]` | `-2.750000` | $2(1.5) + 3(-2.25) - 4.0 + 5.0 = -2.75$ |
| `[0.0, 0.0, 0.0]` | `5.000000` | Bias term $5.0$ |
| `[1.0, 2.0, 3.0]` | `10.000000` | $2(1) + 3(2) - 3 + 5.0 = 10.0$ |
| `[-1.0, -1.0, -1.0]` | `1.000000` | $2(-1) + 3(-1) - (-1) + 5.0 = 1.0$ |

## Lifecycle and Negative Controls

1. **No-op control**: `service.Noop()` returns 0.
2. **Unloaded state control**: `service.IsLoaded()` returns false before model load; `service.Predict3()` returns `NaN`.
3. **Invalid model path**: `service.LoadModel("/nonexistent")` returns -1 without crash, leaving state unloaded.
4. **Valid model path**: `service.LoadModel(modelPath)` returns 0 and sets `service.IsLoaded()` to true.
5. **Semantic negative**: probe wrong expectation, verify discrepancy is detected, and execute complete cleanup.
6. **Deterministic teardown**: `service.Close()` increments `CoremlServiceDeinitCount()` by exactly 1; subsequent calls return `swiftcall.ErrClosed`.
7. **Manifest replay**: `swiftgo gen` reproduces `generated/coremlservice` byte-for-byte from `swiftgen.json`.

## Build and Run

Run the build script:

```sh
./example/coremlservice/build.sh
```

Or run tests directly after building:

```sh
go test -v -tags coremlservice ./example/coremlservice/...
```
