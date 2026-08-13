# SwiftUI trampoline mutation follow-up

Measurement report. macOS 26 arm64, Apple Swift 6.4.0, 2026-08-13.

The prior report recorded six fallback survivors. The fallback branches are now
deleted from all four binding trampolines. `bindingContextFill` always stores
the payload at `words[4]`, and `firstCapture` is always 32, so `32(R20)` is
non-nil on every reachable context. The former `24(R20)` fallback would read
the zero `words[3]` word and dereference null. The six old fallback rows are
therefore resolved by deletion, not by coverage:

| former survivor | disposition |
|---|---|
| bindingGet fallback +24 | deleted as unreachable and invalid |
| bindingSet fallback +24 | deleted as unreachable and invalid |
| bindingSet fallback payload +32 | deleted with fallback branch |
| boolBindingGet fallback +24 | deleted as unreachable and invalid |
| boolBindingGet fallback payload +32 | deleted with fallback branch |
| boolBindingSet fallback +24 | deleted as unreachable and invalid |

For every mutation below, the source file was read back with `grep` before the
test ran. The original assembly and export file were copied before testing to
`~/tmp/claude-tmp/swiftgo-mutations-20260813-final/`; each mutation was
restored with a source edit, never with `git checkout --`. Binding and Button
deallocation mutations were run with:

```text
MallocScribble=1 MallocPreScribble=1 MallocErrorAbort=1 go test -count=1 -tags swiftuioracle -run ... ./swiftui/
```

| constant | mutation | witness | result |
|---|---|---|---|
| bindingGet direct capture `32(R20)` | `40(R20)` | TestBindingOracle | **RED** (fault during Binding construction) |
| bindingSet direct capture `32(R20)` | `40(R20)` | TestBindingOracle | **RED** |
| boolBindingGet direct capture `32(R20)` | `40(R20)` | TestBoolBindingOracle | **RED** |
| boolBindingSet counter `24(R20)` | `32(R20)` | TestBoolBindingOracle | **RED** |
| boolBindingSet direct capture `32(R10)` | `40(R10)` | TestBoolBindingOracle | **RED** |
| button action counter `24(R20)` | `32(R20)` | TestButtonOracle | **RED** |
| binding dealloc size `48` | `56` | TestBindingOracle | **SURVIVED**: `swift_deallocObject` and the allocator accept this wrong size on the reachable object/zone; the close path did execute |
| binding dealloc alignment `7` | `8` | TestBindingOracle | **SURVIVED**: the reachable deallocation did not reject this wrong alignment mask |
| Button dealloc size `32` | `24` | TestButtonOracle | **SURVIVED**: the allocator bucket accepts both sizes and the deallocator did not reject the mismatch |
| Button dealloc alignment `7` | `8` | TestButtonOracle | **SURVIVED**: the reachable deallocation did not reject this wrong alignment mask |

The BoolBinding setter witness now asserts exactly one native setter
invocation, and the Button control witness already asserts exactly one native
action invocation. Mutating either increment goes RED. The Button contexts are
32 bytes so the native +24 counter is within the allocated foreign object;
ordinary and control Button contexts use the same size and deallocation pair.
