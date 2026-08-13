# SwiftUI trampoline constant mutations

Measurement report. macOS 26 arm64, Apple Swift 6.4.0, 2026-08-13.

Every result below is from a one-constant mutation. Before each mutation, the
file was read back with `grep` to confirm that the edit landed. Afterward the
original files were restored from:

`~/tmp/claude-tmp/swiftgo-mutations-20260813/swiftui_trampolines.original.s`

The direct Binding and BoolBinding oracles were green before mutation after
removing an unrelated WIP overwrite of the indirect result buffer. The Button
oracle was not a valid deallocation witness: it failed earlier in its C
callback control positive control.

| constant | mutation | test | result |
|---|---|---|---|
| `bindingGetTrampoline: 32(R20)` | `40(R20)` | `TestBindingOracle` | **RED** |
| `bindingGetTrampoline: 24(R20)` | `32(R20)` | `TestBindingOracle` | **SURVIVED** — direct capture at +32 is always nonnil; fallback is unexercised |
| `bindingGetTrampoline: 32(R10)` | `40(R10)` | `TestBindingOracle` | **RED** |
| `bindingSetTrampoline: 32(R20)` | `40(R20)` | `TestBindingOracle` | **RED** |
| `bindingSetTrampoline: 24(R20)` | `32(R20)` | `TestBindingOracle` | **SURVIVED** — direct capture at +32 is always nonnil; fallback is unexercised |
| `bindingSetTrampoline: 32(R9)` | `40(R9)` | `TestBindingOracle` | **SURVIVED** — direct capture at +32 is always nonnil; fallback is unexercised |
| `boolBindingGetTrampoline: 32(R20)` | `40(R20)` | `TestBoolBindingOracle` | **RED** |
| `boolBindingGetTrampoline: 24(R20)` | `32(R20)` | `TestBoolBindingOracle` | **SURVIVED** — direct capture at +32 is always nonnil; fallback is unexercised |
| `boolBindingGetTrampoline: 32(R10)` | `40(R10)` | `TestBoolBindingOracle` | **SURVIVED** — fallback is unexercised |
| `boolBindingSetTrampoline: 32(R20)` | `40(R20)` | `TestBoolBindingOracle` | **RED** |
| `boolBindingSetTrampoline: 24(R20)` | `32(R20)` | `TestBoolBindingOracle` | **SURVIVED** — direct capture at +32 is always nonnil; fallback is unexercised |
| `boolBindingSetTrampoline: 32(R9)` | `40(R9)` | `TestBoolBindingOracle` | **SURVIVED** — fallback is unexercised |
| `bindingContextDestroyTrampoline: 48` | `56` | `TestBindingOracle` | **SURVIVED** — current close oracle observes no failure |
| `bindingContextDestroyTrampoline: 7` | `8` | `TestBindingOracle` | **SURVIVED** — current close oracle observes no failure |
| `buttonContext: 24` | `32` | `TestButtonOracle` | **RED_OR_BASELINE_FAIL** — Button C-callback positive control fails before deallocation |
| `buttonContext: 7` | `8` | `TestButtonOracle` | **RED_OR_BASELINE_FAIL** — Button C-callback positive control fails before deallocation |

The first twelve rows cover every literal binding offset occurrence; the nested
fallback payload offsets and the Button allocation pair are included because
they are also hardcoded ABI constants in the WIP. The six fallback survivors
are not evidence that the values are correct; they are explicit untested
branches and need a future context-shape fixture that makes the direct capture
nil. The deallocation and Button survivors likewise need a positive lifetime
oracle that can distinguish a bad argument from the current earlier failures.
