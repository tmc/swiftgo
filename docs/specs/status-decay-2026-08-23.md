# Status decay: counts that were true when written — 2026-08-23

## The mechanism

A document records a status figure (call count, milestone state) that is true
at the commit it names. Work then lands underneath it. Nothing fails: no test
reads the document, so nothing goes red. The document decays silently, and the
next reader cannot distinguish "stale" from "wrong". Call this **status decay**.

The trigger is always the same shape: a number with no anchor and no reader.
The failure is never that someone lied; it is that truth has a half-life and
nothing was watching it.

## Two instances today

1. Four milestone statuses on the trajectory page were wrong this morning:
   work had landed after they were written and nothing re-derived them.

2. `docs/specs/swiftui-leaves-handoff-2026-08-22.md:21` recorded **36 S1 calls,
   18 lookups, 36 Supported operations** at commit `67aa5e8`. By 2026-08-23
   (HEAD `83f5ac6`) the same jq derivation returns **47 / 24 / 40**, moved by
   commits `602423d`, `637a289`, and `83f5ac6` touching
   `internal/swiftuiprobe/testdata/s1/` and
   `internal/swiftuiprobe/testdata/v2/operations.json`. No test failed; the
   spec simply aged.

Note also the adjacent hazard this file itself avoids by appending: a banner
inserted at the *top* of a spec shifts every `file:line` citation below it,
and again nothing goes red.

## The rule

**Milestone status is re-derived from commit hashes, never read from a
roadmap.** Concretely:

- Every recorded figure carries the commit hash it was derived at. A bare
  number with no anchor is what created both instances above.
- A reader who needs current state runs the derivation command against HEAD;
  the roadmap is a pointer to the method, not a source of truth.
- Corrections append at the END of an immutable doc; in-place edits and
  top-inserted banners both silently invalidate citations.

## Falsifier

This record claims no test or gate currently reads these documents. If a CI
step, generator check, or test exists that fails when a spec's derived counts
diverge from HEAD, then status decay already has a detector here and the rule
above overstates the gap. Check: `grep -rn 'docs/specs' --include='*.go' .`
and any `go generate` drift gates before relying on this writeup.
