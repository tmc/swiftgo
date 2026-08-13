# T32 — AttributeGraph handle reachability

## Verdict

**REFUSED on this arm64 runtime.** AttributeGraph loads and exposes its Swift
ABI, but the private C graph-handle entry points needed to locate or dirty a
host graph are not exported to this process.

The macOS SDK's `AttributeGraph.tbd` lists the C API only for the `arm64e`
slice. At runtime on arm64, `dlopen` succeeds and the exported Swift metadata
accessor `$s14AttributeGraph0A0VMa` resolves, proving that this is not a bad
framework path or an empty shared-cache image. These C symbols do not resolve:

```text
_AGGraphGetCurrent
_AGGraphGetContext
_AGGraphInvalidateAllValues
_AGGraphInvalidateValue
```

Without a graph reference, `AGGraphInvalidate*` cannot be aimed at a hosted
SwiftUI view. NSHostingView exposes no public graph accessor, and the direct
SwiftUI surface used by this project likewise provides no graph handle.

## Scope

This is an architecture-specific boundary, not a statement that AttributeGraph
does not exist or that its private C API is absent on all Apple platforms.
The test distinguishes those cases by resolving a Swift ABI symbol from the
same image before requiring the C entry points to be absent. It makes no calls
through guessed private signatures.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT32AttributeGraphReachability$' ./internal/swiftuiprobe
```
