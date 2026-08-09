# T17 — Button closure routing

## Verdict

**PROVED for Swift-side routing; no public event API yet.** Two directly
constructed `Button<Text>` values can hold distinct action function/context
pairs. A stock AppKit `NSEvent` press reaches each independently after forced
GC. Swapping their registrations makes the first action arrive at the second
destination and goes RED at the routing assertion. A separate mutation makes
the second action write both destinations; the second cross-route assertion
goes RED at its own check.

The destinations are C sentinels, not Go closures. That is intentional: this
measures the Swift closure ABI, context association, and Button invocation
without conflating them with a Go callback-entry mechanism. The existing T10
test supplies the ownership witness for the same borrowed `JSONDecoder`
context: its release-early mutation goes RED under Guard Malloc with
`MallocScribble=1` and `MallocNanoZone=0`.

## Retirement

Replacing the host root with `Text("retired")` changes the rendered host.
The old accessible element still accepts a synthetic `NSEvent`, but it no
longer invokes its action: the sentinel remains zero. The no-replacement
mutation preserves the old render and makes the old action write its sentinel,
then goes RED with its own marker. This proves action retirement, not that the
closure context was individually freed.

## Input control

Before the direct Buttons are tested, the same test presses a bridge Button in
a hosted window with the same `NSEvent` mechanism. The bridge sentinel must be
written. This is the positive control required for an input negative.

## Scope

This test uses two separate hosted windows. It proves independent hosts route
to independent destinations; it does not prove multiple Buttons in one view
tree. That is the dynamic-composition question. This also does not design
callback identity or Go-closure lifetime for the public API. A Go entry
trampoline and an App-scoped registry remain separate work.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT(10ButtonConstruction|17)' -v \
  ./internal/swiftuiprobe
```
