# URL resource-key sets and throwing resource lookups

`URL.resourceValues(forKeys:)` accepts raw resource-key names as `[]string` and returns an owned `*URLResourceValues`. This is one named declaration, not general support for Set parameters or throwing resilient results. `promisedItemResourceValues(forKeys:)`, bookmark variants, optional sets and other element types remain refused.

URLResourceKey is a Clang-imported newtype with mangled type name `So16NSURLResourceKeya`. It does not occur as a Swift struct declaration in Foundation.swiftinterface. Native SIL constructs it from one owned NSString. Its layout on the measured host is size 8, stride 8, alignment 8; the runtime builder checks that layout. Treating the key as a two-word Swift.String is incorrect.

`swifthashed.NewURLResourceKeySet` calls Foundation's exported Swift String-to-NSString bridge to build each key. It resolves imported-key metadata and the key's Hashable witness through the existing Swift runtime. The standard library's Set array-literal initializer consumes a typed array of those keys. No C shim or fabricated witness table is involved. Unknown names, empty names, Unicode and embedded NUL survive the native key round trip. Swift deduplicates repeated names. Invalid UTF-8 is rejected, with cleanup of any earlier keys constructed in the same call.

The measured lookup symbol is `$s10Foundation3URLV14resourceValues7forKeysAA011URLResourceD0VShySo16NSURLResourceKeyaG_tKF`. Native SIL shows `(@guaranteed Set<URLResourceKey>, @in_guaranteed URL) -> (@out URLResourceValues, @error any Error)`. The generated plan places the Set word in x0, URL storage in x20, output storage in x8 and the error in x21. On a throw the output is uninitialized: the caller discards its allocation, releases the error and returns it. Only the success arm marks the resource values initialized.

The method symbol is pinned in the generator's named route because the mangler has no general Clang-newtype declaration source. This admission does not add URLResourceKey to the Swift nominal catalogue or enable arbitrary imported types.

## Autorelease boundary

Releasing x21 alone did not balance missing-file calls. A 256-call loop retained 1536 malloc blocks. The same loop inside an Objective-C autorelease pool retained zero. The generated lookup therefore uses `swiftruntime.WithAutoreleasePool`, which locks the OS thread until the pool drains and unlocks it even if the callback panics. Its owned result remains valid after the pool drains and after the source URL closes.

Two independent ownership mutants preserve the semantic results but fail the allocation gate: omit the autorelease pool, or omit the x21 error release. Each grows the missing-file loop by 1536 blocks. These are measured allocator deltas, not portable layout constants.

## Verification

The generated consumer compares 21 cases against native Swift: a directory, a regular file and a missing path, each with seven key lists (empty, individual keys, both keys, unknown, duplicate and Unicode/NUL). Dropping every requested key produces explicit semantic disagreements. Successful and thrown 256-call loops both have zero malloc growth. Withholding Close on 256 key sets grows the live count by 768 blocks; closing the sets recovers 768.

The standalone Set test calls a compiled Swift-ABI function that reads and sorts the raw names. It verifies duplicates and exact Unicode/NUL bytes, so replacing unknown keys with arbitrary other unknown keys cannot pass. Construction and partial invalid-input cleanup leave zero malloc growth over 256 iterations.

The pool test uses a test-only Objective-C sentinel to prove an autoreleased object is destroyed when the callback panics. A calibrated kernel-thread-ID check compares 64 panic callbacks with 64 callbacks carrying one deliberate extra thread pin; the balanced callbacks must reuse threads while the extra-pin control forces thread retirement. The Objective-C fixture is a test oracle, not a runtime adapter.

Reproduce the native checks:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestFoundationURLResourceKeyLookup$' -count=1 -v
TMPDIR="$HOME/tmp" go test ./swifthashed -run '^(TestURLResourceKeySetRoundTrip|ExampleNewURLResourceKeySet)$' -count=1 -v
TMPDIR="$HOME/tmp" go test ./swiftruntime -run '^(TestAutoreleasePool.*|ExampleWithAutoreleasePool)$' -count=1 -v
```

The next named experiment is promised-item resource values on both ordinary and genuinely promised files. Bookmark resource lookups additionally need Data arguments and optional owned results; the Set prerequisite alone does not qualify those calls.

Combined census after this slice: Foundation 695 accepted and 6041 refused; the three-type URL family is 194/285. The only new default identity in this commit is URL.resourceValues(forKeys:).
