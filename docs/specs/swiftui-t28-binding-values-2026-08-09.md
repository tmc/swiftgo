# T28 — Binding value witnesses beyond `Int`

## Kill criterion

Before exposing a nontrivial value type, the probe must make a large,
heap-backed `String` survive `set -> get -> set -> get` through Swift's
`wrappedValue` accessors under Guard Malloc. A mutation that omits the
copy-initialize witness when storing the input must go RED after the source
value has been destroyed. A value round trip without that ownership mutation
is insufficient: it can read the caller's still-live temporary.

`Bool` is separate: its known fixed layout can use the same indirect generic
closure convention as `Int`, but it does not establish `String` ownership.

## Verdict

**REFUSED for heap-backed `String` under the current callback carrier.** The
first candidate stored a large `String` in C memory with
`Swift.String.InitializeWithCopy`, then called that same witness from the
hand-built SwiftCC getter and setter closures. The Go-side preflight copy was
valid. The first `Binding.wrappedValue` getter returned a String whose storage
was already dangling; `String.utf8CString` faulted before the round-trip
assertion.

That distinguishes this from the tempting two-word implementation. The value
witness is necessary, but its raw function pointer is not yet a measured C
callback ABI. `swiftruntime.Type.Copy` reaches it through `swiftcall`; directly
calling the pointer from the C portion of a SwiftCC closure does not preserve
the ownership convention on this runtime. A future attempt must measure that
carrier (including pointer authentication and the witness's calling
convention), not reuse the Go call recipe as though it were C ABI.

`Bool` remains a separate, feasible fixed-layout candidate, but the target
requires both Bool and String. No partial Binding API is graduated.
