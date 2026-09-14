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
