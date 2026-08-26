# S5 dated addendum — main-actor hazard: swiftui and swiftmainloop are not connected

Author: path-a (7A91760B). Dated 2026-08-25. Append-only addendum to the
S3/S4/S5 gate record; discovered during A2 scoping (see
docs/specs/a2-actors-and-main-actor-2026-08-25.md §9).

## The two loops

swiftui's TestMain (mainthread_darwin_arm64_test.go:60) runs a Go channel
select loop on the locked main thread, draining `swiftuiMain` — a channel of
`func()` closures that `onMain` uses to pin test work to the main thread. It
does NOT drain the dispatch main queue.

swiftmainloop's `Loop.Run` (mainloop_darwin.go:215) IS a CFRunLoop on the
main thread, woken by main-queue blocks via `Loop.Do` (:187). It is what
drains the dispatch main queue that the Swift main actor enqueues onto.

These are NOT connected. No file in swiftui/ imports or references
swiftmainloop. A swiftui process that made a main-actor call today would
enqueue onto the dispatch main queue and wait forever for it to drain.

## The exact symptom

HANGS FOREVER. Does not error, does not panic, does not produce a diagnostic.
A `@MainActor` API called from a goroutine compiles fine, enqueues its block,
and blocks the calling goroutine indefinitely. From the operator's chair this
looks like slowness, and slowness looks like the machine.

## Falsifier (what would demonstrate the pump is wired)

A swiftui test that makes a `@MainActor` call from a non-main goroutine and
observes completion on the main thread within a bounded window. Today this
test does not exist because the call would hang rather than fail.

## Self-announcing guard feasibility

Feasible and cheap. A guard can detect the condition without entering the
hang: if a goroutine calls a function annotated to require the main queue,
and the dispatch main queue has no active CFRunLoop draining it, the guard
can fail immediately with a named diagnostic instead of deadlocking. The
mechanism exists in swiftmainloop already (`Loop.Run` refuses off-main;
`OnMainThread` at :121 checks `pthread_main_np`). What is missing is a
bridge: either (a) wire swiftmainloop into swiftui's TestMain so both loops
are served by one run loop, or (b) install a watchdog that detects an
undrained main queue after a timeout and fails with the callee named. Option
(a) is the real fix; option (b) is the cheap guard. Neither is built here.

## Standing negative

The physical-UI negative recorded above (s5-compatibility-handoff-2026-08-13
[PROVED]) remains unchanged by this discovery.
