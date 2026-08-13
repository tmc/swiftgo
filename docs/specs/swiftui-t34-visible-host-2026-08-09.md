# T30 — visible Host lifetime

## Verdict

**PROVED and public.** `Host.Show` orders the host window in front, pumps one
main-run-loop turn, and requires AppKit to report it visible. It deliberately
does not make the window key, so running a visible-host oracle does not steal
focus from the user.

`Host` remains owned by the `Run` callback that created it. `Close` removes it
from that App's ownership set and is idempotent; `Run` closes a remaining host
at callback exit.

## Oracle and mutation

`TestVisibleHostOracle` creates a text host, calls `Show`, verifies it is not
key, survives the run-loop turn, then closes it twice and requires the App's
host count to return to its baseline. A closed host rejects `Show`.

`TestVisibleHostMutation` skips the first `Close` in a child process. It must
fail the ownership-count assertion and print:

```text
swiftgo v2 visible Host close mutation active
```

## Scope

This proves programmatic presentation and deterministic lifetime inside
`Run`. It does not claim `NSApplication.run`, cross-thread use, hardware input
delivery, or that a visible host remains alive after its owning `Run` callback
returns.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestVisibleHost(Oracle|Mutation)?$' ./swiftui
```
