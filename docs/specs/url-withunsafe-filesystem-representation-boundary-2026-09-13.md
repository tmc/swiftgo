# URL filesystem-representation closure boundary

The exact census identity is:

```text
Foundation.URL.withUnsafeFileSystemRepresentation:
  (Swift.UnsafePointer<Swift.Int8>?) throws -> ResultType
```

The live census refuses it as `generic: generic signature`. A direct
`swiftc -emit-silgen` caller measures:

```text
$s10Foundation3URLV34withUnsafeFileSystemRepresentationyxxSPys4Int8VGSgKXEKlF
(@guaranteed @noescape @callee_guaranteed @substituted
  <ResultType>(Optional<UnsafePointer<Int8>>) -> (@out ResultType, @error any Error),
 @in_guaranteed URL)
  -> (@out ResultType, @error any Error)
```

The closure is nonescaping and receives an optional borrowed C-string pointer.
The result and error are both indirect. The pointer is valid only while the
Swift call invokes the closure; retaining it for Go use would be invalid, and
the callback may throw. This is a closure adapter boundary, not a regular
borrowed receiver method.

The generic refusal is correct for this identity: `ResultType` is a type
parameter on the declaration, while `UnsafePointer<Int8>` is only a concrete
parameter type. The parser has separate controls for those cases:
`TestNamedGenericFunctionWithConcretePointerRemainsGeneric` keeps this row
generic, and `TestConcreteGenericParameterTypeDoesNotMarkInitializerGeneric`
keeps the filesystem-pointer initializer from inheriting that reason. The
initializer therefore remains blocked by its concrete pointer, borrowed
optional URL, and indirect resilient result ABI, rather than by a generic
signature.

Reaching this identity requires a fixed result specialization and a callback
contract, such as copying the optional bytes into owned Go storage before the
closure returns. The adapter must preserve nil versus nonnil pointers, embedded
NUL behavior, thrown errors, callback nonescape, and receiver lifetime. Native
controls must compare the copied result with an independent Swift oracle,
exercise file and non-file URLs, closed and foreign handles, repeated calls,
and a mutation that returns a pointer after the callback or replaces the
callback result. Until a concrete specialization and those scoped-lifetime
controls exist, the generic row remains refused.

## Native probe receipt (2026-09-14)

The probe source is retained at
`~/tmp/swiftgo-url-pointer-probe-20260914/pointer.swift`; it was compiled with
the installed macOS 26.5 SDK and Swift 6.3.3. The callback copied the pointer
before returning and exercised file, non-file, and relative URLs, plus a
throwing callback. Its output was:

```text
copy file:///etc/hosts nonnil=true value=/etc/hosts
copy https://example.com/a nonnil=true value=/a
copy relative nonnil=true value=relative
throw caught=TestError
```

The closure is nonescaping, so these copied strings are valid controls while
the pointer itself is not. The emitted SIL retains the generic symbol and
shows the substituted callback returning an indirect `(out Result, error)`:

```text
@$s10Foundation3URLV34withUnsafeFileSystemRepresentationyxxSPys4Int8VGSgKXEKlF
@convention(method) <τ_0_0>
  (@guaranteed @noescape @callee_guaranteed @substituted
    <τ_0_0> (Optional<UnsafePointer<Int8>>) -> (@out τ_0_0, @error any Error)
    for <τ_0_0>, @in_guaranteed URL)
  -> (@out τ_0_0, @error any Error)
```

This receipt strengthens the native semantics, but does not qualify an
admission: a Go route still needs a fixed result specialization, thrown-error
transport, nil/non-nil and post-callback lifetime controls, and closed/foreign
receiver behavior.

## Generator admission audit (2026-09-13)

The current refusal is also enforced before emission. `substitutionsFor` in
`swiftgen/generic.go:69-83` accepts substitutions only for a top-level
function. `withUnsafeFileSystemRepresentation` is a receiver member, so a
`-substitutions` entry cannot reach the generic binder. Extending that filter
alone would still be insufficient: the generated call would need to construct
a nonescaping substituted closure, pass its indirect result storage, transport
the `@error any Error` result, and keep the borrowed pointer confined to the
callback. The ordinary substituted-value emitter only emits an indirect value
argument (`swiftgen/emit_shape.go:921-937`); it has no closure-result adapter.

The current census records the exact identity as
`Foundation.URL.withUnsafeFileSystemRepresentation:=(Swift.UnsafePointer<Swift.Int8>?) throws -> ResultType#false->ResultType`,
with reason `generic: generic signature`. A current `swiftc -emit-silgen`
probe is retained at
`~/tmp/swiftgo-url-generic-audit-20260913/probe.sil`; it specializes the same
symbol once for `String` and once for `Int`. Both calls use
`(@guaranteed @noescape @callee_guaranteed @substituted <τ>
(Optional<UnsafePointer<Int8>>) -> (@out τ, @error any Error),
@in_guaranteed URL) -> (@out τ, @error any Error)`. The probe copies the
pointer before the closure returns and therefore establishes callback-scoped
copying only. It does not establish a Go binding, pointer retention, closed or
foreign receiver semantics, or thrown-error transport.

Consequently no name-only opt-in is justified. A future implementation must
name one fixed result specialization and add native controls for file,
non-file, relative, nil-pointer, embedded-NUL, throwing, closed, foreign, and
repeated-lifetime cases, including a negative control that retains the pointer
after callback return. Until those controls exist, this row remains a measured
boundary rather than an admission.
