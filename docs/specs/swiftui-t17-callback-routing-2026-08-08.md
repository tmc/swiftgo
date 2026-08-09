# T17 — Button closure routing

## Verdict

**PROVED for Swift-side routing; no public event API yet.** Two directly
constructed `Button<Text>` values can hold distinct action function/context
pairs. A stock AppKit `NSEvent` press reaches each independently after forced
GC. Swapping their registrations makes the first action arrive at the second
destination and goes RED at the routing assertion.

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
then goes RED with its own marker.

## Input control

Before the direct Buttons are tested, the same test presses a bridge Button in
a hosted window with the same `NSEvent` mechanism. The bridge sentinel must be
written. This is the positive control required for an input negative.

## Scope

This does not design callback identity or Go-closure lifetime for the public
API. A Go entry trampoline and an App-scoped registry remain separate work.
The result only removes the Swift-side multiple-closure and replacement
retirement questions as unknowns.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT(10ButtonConstruction|17)' -v \
  ./internal/swiftuiprobe
```
