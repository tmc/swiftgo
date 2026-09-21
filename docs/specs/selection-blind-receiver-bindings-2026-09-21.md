# A narrow Selection emits a package that does not compile

2026-09-21, session FCF3C337. Measured at clean HEAD `5c3cee1a` in a throwaway
worktree, and again at `ad3e96b3^`. Nothing here is carried from a report.

## The red

`TestFoundationURLOwnedPropertySDKRoundTrip`
(`swiftgen/urlpropchain_oracle_darwin_test.go:229`) fails with "fixed arm did
not complete its work". It is behind `-tags swiftgenmutation`, which a default
`go test` does not build, so a default run does not see it.

The test's `Selection` names one receiver -- `URL`, with one initializer and
seven properties. The generator honours that: `receivers=1`. But the emitted
`foundation.gen.go` still references wrapper types the selection never declares.
With the compiler's error limit lifted (`-gcflags=-e`), ten references across
five symbols:

    6  Data
    1  URLComponents
    1  URLQueryItem
    1  URLTemplateVariableName
    1  planDataMetadata   (+ symDataMetadata, a missing Handle method)

## One root cause, two shapes

`receiverBindings()` (`swiftgen/bind_receiver.go`) never consults `g.Selection`
-- zero references to it in the function. The selection is enforced only
downstream, in `generate.go`'s per-decl loop at lines 122-168. So any emitter
keyed on `receiverBindings()` rather than on the selection emits code naming a
wrapper the selection will not build.

A **membership** leak: `equalityReceiver` (`swiftgen/equality.go:15`) ends by
looping `receiverBindings()` for `r.TypeName == static.nominal`. It therefore
emits `URLComponentsEquals`, `URLQueryItemEquals` and
`URLTemplateVariableNameEquals` for three receivers that are not selected at
all.

A **dependency** leak: `URL` *is* selected, so its bookmark API is emitted --
`URLWriteBookmarkData`, `URLBookmarkDataWithContentsOf`, `readBookmarkData`,
`dataArgument` and the `planDataMetadata`/`symDataMetadata` helpers. Every one
of them takes or answers `*Data`, and `Data` is not selected.

The guard that exists names this hazard in its own comment
(`swiftgen/generate.go:157`): "letting them reach the top-level static binding
paths would emit unselected helpers (and their dependent value types) into an
otherwise narrow package." It is enforced for `receiverMemberOf(d) != ""` and
these two paths do not go through it.

## It is not the regression it looks like

The test landed at `e9cca419` (2026-09-08); the equality emitters landed at
`ad3e96b3` and `9855d24d` (2026-09-13), five days later, and two of the five
undefined symbols are theirs. That invites the conclusion that they broke it.

They did not. Regenerating the same narrow selection at `ad3e96b3^` and
building it, `Data` is already undefined six times and `URLComponents` once.
The equality commits added two symbols to a package that already would not
compile. The origin is older and is not established here.

## A consequence for anyone lifting receiverBound

`receiverBound` (`swiftgen/bind.go:644`) loops the same selection-blind
`receiverBindings()`. Inside a generator carrying a `Selection` it answers
"bound" for types that selection will never wrap. A `receiverBound` lift run in
a focused generator is therefore removing a conjunct that was already true --
the failure CLAUDE.md records as "a lift with zero acceptance delta and zero
reason delta has not been shown to have been applied." Run such a lift in the
default-policy `blockerGenerator`, which sets no `Selection`.

## The falsifier

If `receiverBindings()` is made selection-aware and
`TestFoundationURLOwnedPropertySDKRoundTrip` still does not compile its child,
this record is wrong about the mechanism. The cheap check is the one used here:
regenerate that exact `Selection`, build the result with `-gcflags=-e`, and
count undefined symbols. Ten is the number at HEAD.
