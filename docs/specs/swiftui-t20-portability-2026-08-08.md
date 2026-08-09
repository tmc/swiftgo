# SwiftUI T20: artifact closure and portability

## Verdict

**Artifact closure is PROVED on the executed configuration.** An external Go
consumer builds with `GOWORK=off`, contains no source artifact of this project,
links no project dylib, and loads stock SwiftUI and Swift runtime images. The
consumer audit runs on macOS 26.6.1 and was rebuilt with both installed SDKs:
macOS 26.2 (Xcode 26.3) and macOS 26.5 (Xcode 26.5).

**Runtime range is UNVERIFIED.** The two SDK builds run on the same macOS 26.6.1
Swift runtime. They do not establish that the direct symbols or their ABI work
on a lower OS. T19's availability table is source declaration evidence, not a
runtime compatibility promise. No macOS version below the executed runtime is
supported by this evidence.

**Removing cgo is REFUSED for the current call path.** Every outbound Swift
call enters `runtime.cgocall`; the Go runtime disables that path in a
`CGO_ENABLED=0` binary. `TestCgoRequiredRefusal` executes a cgo-disabled
`swiftcall` test binary and requires the actionable `runtime.cgocall` refusal.
Replacing it would require a new foreign-call entry design and its own ABI and
ownership evidence. No such replacement was attempted, and no dependency or
artifact was added. cgo remains a build requirement, not a shipped dylib.

## Artifact audit

`TestConsumerArtifact` creates a separate module and verifies four independent
boundaries:

| stage | evidence | mutation |
|---|---|---|
| consumer source | rejects bridge names, Swift builds, and `@_cdecl` | source marker |
| build trace | rejects a bridge linker value in `go build -x` output | `-ldflags` bridge value |
| consumer links | rejects an injected `AppKit` link | link-stage marker |
| loader trace | requires stock SwiftUI and rejects an injected Swift runtime image | loader-stage marker |

`TestConsumerArtifactMutation` requires both the selected stage label and that
stage's own `contains forbidden` error. A mutation cannot pass by tripping an
earlier audit.

## Source spelling

`TestModifierSourceSymbols` emits SIL from the checked-in availability fixture
and requires all ten exact direct symbols. It covers the defaulted
`scaleEffect(_:anchor:)` and `frame(width:height:alignment:)` declarations, as
well as the explicit sRGB `Color` construction used by `View.Foreground`.
Its mutation removes the scale source call and requires the missing
`scaleEffect` symbol error.

## Reproduction

```
go test -count=1 ./swiftui -run '^(TestConsumerArtifact|TestConsumerArtifactMutation)$'
go test -count=1 ./swiftcall -run '^TestCgoRequired'
go test -count=1 -tags=swiftuioracle ./swiftui \
  -run '^TestModifierSource(Availability|Symbols)'
```
