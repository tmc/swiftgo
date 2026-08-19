# D2's foreign-thread delegate

Date: 2026-08-19. Branch: main-pi-session. Host: DEV.

D2a measured an Objective-C message sent through a typed plan, on the thread
that sent it. This slice measures the other direction on a thread the Go
runtime did not create: compiled Swift, and the runtime itself, entering a
Go-realized delegate from a foreign pthread.

`[LIMIT]` DEV only, on every claim below. Nothing here has run on H27.

## Baseline, established before anything was changed

`[PROVED]` At `2a1093c`, `go test -count=1 ./...` is green: 16 packages, 55.5s.
This is recorded because the slice touches `swiftgen`'s manifest and
`swiftobjc`'s dispatch, and a red afterwards would otherwise be
indistinguishable from a red that was already there.

## A goroutine is not a thread

A different goroutine proves nothing about this route. The scheduler may run a
goroutine on any thread it already owns, so a goroutine-based test can pass
while every entry still arrives on a thread the runtime created and attached
itself. Every foreign case below comes from `pthread_create`, so the runtime
learns of the thread only when the callback is entered.

## The measurement

`[PROVED]` Taken through a throwaway probe (`scratch/d2fthread`, git-ignored,
not committed) before the gate was written. Five runs, all agreeing:

| case | thread | route | observed |
|---|---|---|---|
| same-thread control | parent | `objc_msgSend` | the parent's own id |
| msgSend | foreign | `objc_msgSend` from a Go callback | the foreign id |
| direct | foreign | none — the IMP *is* the start routine | the foreign id |
| swift | foreign | compiled Swift sends the selector | the foreign id |

The delegate is reached in all three foreign cases and runs on the thread the
message arrived on. Nothing bounces to a runtime-owned thread.

The three foreign cases separate the THREAD from the ROUTING, which one case
cannot. In `msgSend` the pthread's first frame is a Go callback and the delegate
is the SECOND Go entry, so the runtime has already attached the thread by the
time the message is sent. In `direct` the method implementation is itself the
`pthread_create` start routine: the delegate is the FIRST frame on a thread the
runtime never created, with no Go frame above it and no `objc_msgSend` at all.
`direct` is what says the entry works, not merely the send.

`swift` is the whole route with a foreign end: `t2axCallObjC` — the fixture's
own `func t2axCallObjC(_ v: any T2axObjC) -> Int`, already used by
`TestSwiftCallsAGoRealizedDelegate` — called on the foreign thread, sending the
protocol's selector to the Go object. **The fixture is unchanged.** No
declaration was added and the frozen denominator does not move.

`[LIMIT]` The Swift call is *entered* from Go on the foreign thread. What is not
measured is Swift spawning the thread itself, which would need a fixture
declaration and therefore a reviewed denominator change.

## The delegate observes its thread

`[FOUND]` The implementation returns its own kernel thread id
(`pthread_threadid_np`), not a constant. A method returning a fixed number
answers correctly from any thread, so it would return the right value whether or
not the foreign thread was ever reached — the gate could not fail. This is A2's
`@MainActor` problem one row early, and it is avoided by making the answer a
property of the thread.

The comparison is against a witness the callback did not produce: the PARENT
measures the foreign thread's id from the `pthread_t` returned by
`pthread_create`. Asking the thread for its own id and comparing it to itself
would agree no matter which thread ran.

`[PROVED]` The ids move every run — they are measured, not pinned. That is also
why none of them appears as an expected value anywhere.

## The gate

`swiftobjc/foreignthread_darwin_test.go`, `TestDelegateOnAForeignThread`.

The same-thread control runs first and must report the SENDING thread. If it
reported anything else the implementation is not observing its thread and every
comparison after it is against a meaningless number.

Each foreign case is a CONJUNCTION of three, never any two:

1. the answer is nonzero — zero is what an unknown receiver answers, so a zero
   means the implementation was never reached;
2. it equals the id the parent measured from the `pthread_t`;
3. it differs from the parent's own thread id.

Dropping (3) would pass if the call never left the parent thread. Dropping (2)
would pass on any thread at all. A wrong answer looks like the parent's id (the
call stayed home or was bounced back), a zero (the receiver was not found), or a
third id (it ran on a thread neither end named).

`[PROVED]` Green, sampled ten times rather than once, and clean under `-race`.

## The teeth, and the one that does not exist

`swiftgen/d2_foreignthread_teeth_darwin_test.go`,
`TestD2ForeignThreadMutationTeeth`, two cases, both in the manifest, both
`[PROVED]` caught by an assertion with a green null control. Neither file had a
tooth before: nothing in the manifest mutated `swiftobjc/delegate_darwin.go`.

1. **the delegate callback drops its receiver** — the receiver is what selects
   an instance's implementation out of a class its siblings share; dropping it
   leaves an unknown receiver, which answers zero.
2. **delegate calls are serialized onto a pinned worker** — the plausible
   regression, the shape the `@MainActor` row will tempt.

`[FOUND]` **Both are ROUTING teeth, and both redden the SAME-THREAD CONTROL
first.** That is a finding, not an omission. No mutation of swiftgo isolates the
thread axis, because swiftgo contains no line implementing foreign-thread entry:
the implementation runs wherever it is called from, and attaching an unknown
thread is the Go runtime's own `cgocallback` and `needm`. A tooth was looked for
on the thread axis and none exists. Mutation 2 is carried specifically to
demonstrate it — it is aimed squarely at the thread and still fires on the
control.

What gates the thread axis is therefore the conjunction itself, clauses (2) and
(3), neither of which a call that stayed home can satisfy.

## The unconditional nil labels

`swiftgen/objcdelegate.go` passed `nil` where `swiftobjc.SelectorName` takes the
parameter labels. It now passes `d.Labels`.

`[FOUND]` This changes no output and carries NO TOOTH, and neither is claimed.
The refusal above it admits only a nullary requirement, so the labels are
provably empty today and no mutation of an empty slice can redden anything.
What it removes is a trap: an unconditional `nil` derives the BASE NAME as the
selector, so when the arity refusal is widened — D2b-2 — a labeled requirement
would get a selector with no colons in it. The runtime sends any selector to any
object, so that lands as a forwarding trampoline's plausible answer rather than
as an error.

## Changed expectations

None. No checked-in expectation was deleted or adjusted.

## Release

`[PROVED]` `go build ./...` green; `go test -count=1 ./swiftgen/ ./swiftobjc/`
green.
`[PROVED]` the two new teeth run green under `-tags swiftgenmutation` (3.5s);
the full tagged suite has not been re-run end to end in this slice.
