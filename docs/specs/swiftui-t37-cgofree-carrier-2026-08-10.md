# T37: cgo-free carrier probe

This is a probe, not shipping code.

The first `internal/cgofreeprobe` attempt called a foreign address directly
from Go assembly. Under `CGO_ENABLED=0` the loader resolved `getpid`, but the
Go runtime rejected the return program counter. That establishes that a raw
branch is not a carrier.

This probe first calls a C-ABI leaf through `runtime.asmcgocall`, using a small
assembly stub which receives a pointer to a frame, invokes the requested
function, and stores its return value. Its positive control is `getpid`.
Only if that passes does it call the exported Swift runtime entry
`swift_getGenericMetadata` to instantiate `SwiftUI.Binding<Swift.Int>`.

Kill criterion: if `runtime.asmcgocall` cannot be linked from a cgo-free
binary, or either call faults or returns an invalid result, this probe stops.
The resulting wall is the missing runtime-supported carrier for foreign calls;
it is not evidence that every possible cgo-free design is impossible.

Callback reentry is deliberately out of scope until the carrier passes. Even a
passing carrier does not provide the cgo callback bookkeeping required for
Swift-to-Go reentry.

## Result

The carrier passes under `CGO_ENABLED=0`: its `getpid` control agrees with Go's
process ID, and the same carrier instantiates `SwiftUI.Binding<Swift.Int>` with
`swift_getGenericMetadata`. This is a direct, runtime-mediated foreign-call
path, not a replacement for cgo.

The callback assessment is negative. A cgo-free linked test binary retains
`runtime.asmcgocall`, `runtime.needm`, and `runtime.dropm`, but has no
`runtime.cgocallback`; it also has no cgo-generated `crosscall2` or `_cgoexp`
adapter to turn the foreign frame into a Go call. `needm` alone is not a stable
or sufficient callback contract. Therefore T37 proves a cgo-free outbound
carrier only. Swift-to-Go callback reentry remains unimplemented and is not
claimed by this probe.
