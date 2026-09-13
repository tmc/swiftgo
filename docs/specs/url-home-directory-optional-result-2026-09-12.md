# URL home-directory optional result

`Foundation.URL.homeDirectory(forUser:) -> Foundation.URL?` now uses the owned result route. Admission is limited to this static, nonthrowing, synchronous declaration with one non-inout String argument. Optional owned instance methods, other static methods, free functions, throwing results and optional owned setters remain refused.

The native Swift SIL signature is `(@guaranteed String, @thin URL.Type) -> @out Optional<URL>`. The exported symbol is `$s10Foundation3URLV13homeDirectory7forUserACSgSS_tFZ`. The String argument occupies two integer words; the result is indirect through x8. URL is resilient. Neither its size nor its Optional representation is inferred from a spare-bit constant.

The emitter obtains URL metadata, derives Optional<URL> metadata, and allocates the indirect result using that Optional type. After the call it reads the URL value witness table's single-payload tag. None destroys the temporary and returns `(nil, nil)`. Some copies the payload into its own managed allocation, destroys the temporary, and returns the owned wrapper. The caller closes the wrapper. The shared cleanup tail also serves existing optional property results.

The generated differential uses root and an intentionally nonexistent account, three rows each. Swift independently supplies the expected absoluteString or nil. The native test also exercises result reuse after a subsequent none call, closed-result rejection, and 256-iteration allocation controls for each arm. On the development host both balanced arms changed live malloc blocks by zero. Withholding Close for 256 some results grew the live count by 768 blocks; closing those values recovered 768. These are allocator observations, not a claim about a universal byte layout.

Forcing the tag reader to return none for every valid tag produces three explicit differential disagreements for root. An exploratory inverted-tag mutation also faulted after an earlier disagreement; it is not retained as a semantic control. The retained always-none mutation runs safely and fails on value disagreement.

Reproduce the generator, native Swift comparison, ownership controls and mutation:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^(TestFoundationURLHomeDirectoryOptionalResult|TestOptionalOwnedFunctionResultBoundary)$' -count=1 -v
```

The generated String ownership loop now closes owned results directly. It previously tried to call a scalar verifier that is not emitted for an owned result, producing a generated-package compile error as soon as this declaration bound.

The Go method is URLHomeDirectoryForUser, preserving URLHomeDirectory for the existing static property. The native fixture contains both declarations; the full census must admit the new method without losing the property.
