# Stored `let` decision-site measurement — 2026-08-22

## Result

The proposed `let` admission was already present. Commit `dc74e9a` changed
`Generator.propertyBinding` so an empty accessor block gives a stored `let` a
getter but no setter. It predates the SwiftUI census commit `e1f93da`; the
published 343 accepted / 5,152 refused baseline therefore already contains
this effect. The 11 declarations below are not additional yield on top of that
baseline.

The fixture prediction was 0 of 11 stored lets bound. `dc74e9a` refuted it:
the asserted current result is 9 of 11 bound, all getter-only, and 0 settable.
The old statement survived because it existed only in prose. The replacement
tests assert the counts and were observed failing under the old derivation.

## SwiftUI counterfactual

The population at the accessor-derivation decision site is six, not the 30
rows previously attributed to the downstream refusal label:

- `SwiftUI.DropOperation.Set.rawValue.getter`
- `SwiftUI.FileDialogBrowserOptions.rawValue.getter`
- `SwiftUI.NSHostingSceneBridgingOptions.rawValue.getter`
- `SwiftUI.NSHostingSizingOptions.rawValue.getter`
- `SwiftUI._PlatformViewRepresentableLayoutOptions.rawValue.getter`
- `SwiftUI.__DesignTimeSelectionIdentifier.identifier.getter`

Restoring the old broken inference and diffing accepted indices against the
current derivation gives 11 gained, 0 lost, and 0 common-index symbol changes
for the correction. The arithmetic is five receiver couplings times two
declarations — `init(rawValue:)` plus `rawValue.getter` — and one independent
`identifier.getter`: `5*2+1 = 11`. Both the six identities and this arithmetic
are executable assertions.

## Controls

The unmodified focused suite passed:

```sh
go test -count=1 -timeout 90m ./swiftgen \
  -run '^Test(LetNeverBindsAsSettable|LetRefusalIsSymbolResolution|StoredLetDecisionSiteCounterfactual)$' -v
```

Replacing the IsLet-aware setter derivation with the old
`hasSetter := len(d.Accessors) == 0` made two assertions fail:

- the SwiftUI baseline moved from 343/5,152 to 332/5,163;
- the fixture moved from the asserted 11/9/0 lets/bound/settable to 11/0/0.

The subscript derivation does not share this defect. Swift has no stored or
`let` subscript; a get-only subscript carries an explicit accessor block, while
an empty block is the parser representation used for implicit get/set. IsLet
therefore has no role in `subscriptBinding`.

## Prose-tripwire audit

A bounded search for `go red`, `goes red`, `redden`, `turn red`, `fail when`,
and `must be rewritten` found many comments describing executable mutation
tests. The stale `emit_lifetime.go` note was the only production comment found
that claimed its own wording would go red and force an update. The Plan 013
history also repeats the old claim, but it is an immutable record of the
refuted prediction; the live tests now carry the enforceable expectations.

No admission code changed in this slice.

## Gate-status correction — 2026-08-22

The tagged `internal/swiftuiprobe` gate is **NOT RUN for this slice**. Another
session owns that package and held six modified or untracked T22/T23 files
during verification. A run attempted against that moving tree produced
duplicate `swiftfixture` images and failures, so it is not evidence about this
change. The scoped `swiftgen` test and untagged `go test ./...` results above
are the gates attributable to this slice. Do not run the tagged suite while
that package remains peer-owned.
