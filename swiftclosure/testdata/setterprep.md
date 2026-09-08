# Private escaping String setter preparation

This fixture and the `swiftsetterprobe` test establish a bounded input-copy
experiment. They do not add a production setter, generator admission, or qualify
S1/S2. The production getter owner chooses the runtime design separately.

## Measured contract

Apple Swift 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101), arm64 macOS target
26.0, SDK 26.5; language mode 5, `-Onone`, library evolution enabled:

- SIL stores `@callee_guaranteed (@guaranteed String) -> ()`. Both public write
  functions take `@guaranteed String`; the reverse callback borrows its input.
- LLVM IR calls `swiftcc void %fn(i64 %value0, ptr %value1, ptr swiftself %context)`.
  The caller retains/releases the closure context around this invocation.
- Assembly reloads the String words into x0/x1, the context into x20, and branches
  to the closure function. There is no indirect result storage for this Void
  result. x1 remains part of String's representation, not an independently
  releasable object pointer.

The private trampoline saves LR/x27/x20, puts both input words in a 64-byte
native stack frame with 16-byte stack alignment and enters Go through `purego.NewCallback`. It reuses
an integer registry slot only as private test plumbing, passing the frame address
through that slot's argument. The callback calls the existing typed `GoString`
conversion while the input is live, and stores only the copied Go string. It does
not release or retain the borrowed input, store its raw words as Go state, decode
Object masks, or bridge the String to AnyObject. The caller releases its own input
only after the write returns. Void revocation performs no user mutation and needs
no synthetic String result.

## Controls and limits

The fixed arm checks empty, ASCII, Unicode, embedded NUL, long heap input and a
later write, with separate A/B state. Assertions run after caller release and Go
GC. A revoked setter does not copy or mutate state; B remains usable. Final Swift
clear and Go handle close retire two contexts. Counts are 14 writes, 14 releases,
13 input copies, and two destroyed contexts.

The full-work null replaces both stored closures with native Swift no-ops before
performing the same 14 writes/releases. It requires zero Go copies and unchanged
state. The ABI-valid wrong-state arm stores A's copied value in B instead: it
completes all work and cleanup, but fails state assertions. A timeout or crash is
not a successful semantic negative.

On macOS 26.6.2/25G83, Go 1.26.3, CGO_ENABLED=0, fixed and null each passed the
parent and six case tests. Wrong-state failed five case tests and the parent with
ordinary state mismatches; it still recorded the fixed arm's complete work counts.
No skips, crashes or timeouts occurred in those three fresh-process runs.

Post-release copied-value checks establish Go value persistence, not Swift ARC
owner death. **Input-owner deallocation is UNMEASURED**: this experiment does not
add or calibrate a weak owner witness. Context destruction is a separate lifetime
observation. Foreign threads, reentrancy, register-pressure mutation controls,
other optimization levels/toolchains and CGO_ENABLED=1 remain unqualified.

## Reproduction

Use a fresh persistent scratch directory and retain SIL, IR, assembly, symbols,
commands and process output. Run from the repository root:

```sh
work=$HOME/tmp/swiftgo-setter-preparation
mkdir -p "$work/tmp"
for kind in sil ir assembly library; do
    swiftc -language-mode 5 -Onone -parse-as-library \
        -enable-library-evolution -module-name setterprep -emit-"$kind" \
        swiftclosure/testdata/setterprep.swift -o "$work/fixture.$kind"
done
TMPDIR="$work/tmp" CGO_ENABLED=0 go test -c -tags=swiftsetterprobe \
    -o "$work/setter.test" ./swiftclosure
```

Run each arm sequentially from `swiftclosure`, which the existing TestMain needs
for its fixture. Set `SWIFTGO_SETTER_LIBRARY` to the absolute `fixture.library`
path. For each of `fixed`, `null`, and `wrong-state`:

```sh
cd swiftclosure
TMPDIR="$work/tmp" SWIFTGO_SETTER_LIBRARY="$work/fixture.library" \
    SWIFTGO_SETTER_MODE=fixed "$work/setter.test" \
    -test.run='^TestSetterPreparation$' -test.v -test.count=1 -test.timeout=30s
```

The wrong-state process must fail specifically on state assertions after named
case execution and full work/cleanup; the other two must pass. Missing prerequisites
fail explicitly under this private build tag. No native coverage instrumentation
is required or measured.

After S0 lands, S1 still needs its own production setter lender/reverse-entry and
input conversion design, fresh generator output for the escaping `(String) -> Void`
shape, and generated install/write/clear consumer qualification. Reuse these ABI
facts only for the recorded target; retain the same ownership boundary and add a
qualified actual-input-owner witness if making an ARC lifetime claim.
