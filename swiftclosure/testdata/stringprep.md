# Escaping String getter preparation

This test-only fixture isolates install/read/clear for two escaping String
getters. It is not generated consumer support or a production bridge.

On Apple Swift 6.3.3, arm64 macOS 26.6.2, compiling with language mode 5,
`-Onone`, library evolution, and module name `stringprep` gives:

- SIL closure: `@callee_guaranteed () -> @owned String`.
- LLVM reverse call: `call swiftcc { i64, ptr } %fn(ptr swiftself %context)`.
- Result: direct x0/x1; context: x20. This getter does not use x8.

A private experimental native trampoline using the existing escaping context
registry and purego callback entry completed String content, revocation, panic
fallback, and final context release observations. The result-ownership gate
failed its observer reach check: holding 128 heap Strings moved the default
malloc-zone block count by zero. This does not prove a leak or balanced result
ownership. Fixed/null/mutation qualification remains incomplete; the runtime
experiment is deliberately not added to production or generator admission.

Retained experiment and command/results:
`~/tmp/swiftgo-string-callback/68F50858-prep/`.
The next experiment must establish a result-owner observation independent of
context destruction; do not weaken the required held-result signal to accept
zero. Generated S0 and setter/Binding/TextField work remain outstanding.
