# T21 — Two Buttons in one folded tree

## Verdict

**PROVED at probe level.** Two directly constructed `Button<Text>` values in
one binary-folded `VStack` receive independent `NSEvent` presses. The test
first presses a known-good bridge Button through the same location-sweep input
path. Only then does it accept the direct Buttons' distinct sentinels as
evidence.

The test also found that the host's normal orientation is flipped for this
input path. It sweeps the candidate locations rather than assuming a
top-to-bottom coordinate mapping.

## Mutations

Swapping the two registrations goes RED at the destination assertion. A
second mutation makes one callback write both sentinels; the reciprocal
cross-route assertion goes RED. Thus both routing directions are observed.

## Scope

This does not add a public Button API. `swiftui.App` has no public Button
constructor, event registration, or window press surface, so exposing press
routing would require a new API and callback-lifetime contract beyond this
graduation.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT21' -v ./internal/swiftuiprobe
```
