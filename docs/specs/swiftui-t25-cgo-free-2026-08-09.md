# T25 — cgo-free call-path probe

## Kill criterion

This probe is refused if a `CGO_ENABLED=0` Go binary cannot both resolve a
stock dynamic symbol and call it through a Go assembly trampoline while
preserving the required arm64 foreign-call registers (`x20`, `x21`, and `x8`)
and the Go runtime remains stable after the call. A successful build alone is
not evidence: the decisive positive control is a resolved stock function that
returns its documented value through the no-cgo trampoline.

If the positive control fails, this document will name the first failing
mechanism (loader relocation, foreign-call ABI, or runtime stack/transition)
and record that the current `runtime.cgocall` path remains required. It will
not claim that every possible cgo-free design is impossible.

## Probe

`internal/cgofreeprobe` is a darwin/arm64 Go assembly experiment with no cgo
files. It resolves `getpid` from the stock `/usr/lib/libSystem.B.dylib` through
the existing no-cgo `internal/dl` loader, then branches to it from a `NOSPLIT`
arm64 trampoline. The trampoline saves its callee-saved registers and
initializes `x8`, `x20`, and `x21` before the call.

The loader control passes under `CGO_ENABLED=0`: `dlopen` and `dlsym` find
`getpid`. The call child then fails deterministically with:

```text
runtime: unexpected return pc for runtime.sigpanic called from ...
```

`TestNoCgoCallRefusal` runs that child and requires this exact return-PC
diagnostic. It is green only when the loader succeeds and the direct foreign
branch reaches the named failure; `TestGetpid` is skipped outside that child
so the ordinary suite remains safe.

## Verdict

**REFUSED for this direct Go-stack trampoline.** The first failing mechanism
is the Go runtime's foreign-call stack/return-PC accounting, before Swift ABI
or SwiftUI can be reached. A raw `BL` to a stock C function leaves a return
address the runtime cannot account for during fault handling. The current
`runtime.cgocall` path therefore remains required for the implementation that
ships today.

This does **not** prove every cgo-free design impossible. In particular, it
does not test a purpose-built runtime transition or a call on `g0`; those
would be a separate design and require their own kill criterion and oracle.

## Reproduction

```sh
CGO_ENABLED=0 go test -count=1 ./internal/cgofreeprobe
```
