# docs/specs — what is current and what is a snapshot

Written 2026-08-18 at `97149c1`, because 133 files with no ordering had become
unreadable and several of them stated things that are no longer true.

Nothing here was deleted. A dated record is evidence of what was measured on a
day on a host, and this project's rules say a deleted expectation is a
refutation — so a claim that stopped being true was CORRECTED IN PLACE with the
date it was withdrawn, and the file that carried it kept.

Every correction below also preserved its file's LINE COUNT, because the
roadmap and several records cite these documents by line range. Changing a
document's length would silently break citations elsewhere without failing
anything.

## The governing document

`generic-interop-roadmap-2026-08-14.md` defines completion, the milestone IDs
(B, D, T, C, A, G, S, F, R), the cut lines, and the non-negotiable boundaries.
When anything else disagrees with it, it wins.

`completion.md` is its SUPERSEDED predecessor. It defined completion as a small
generator plus 23 SwiftUI operations — the premise the roadmap argues against —
and every count in it is a 2026-08-13 snapshot.

## The twelve enduring documents, and their status today

| File | Status |
| --- | --- |
| `spec.md` | Current for the ABI and evidence rules. Two non-goals WITHDRAWN 2026-08-18: SwiftUI, and Swift concurrency. |
| `abi-shapes.md` | Current as a catalogue. Its five open questions are ANSWERED — by B2, T2a, B4, B3b/B3c and B3d/B3e — and each now says which slice answered it. |
| `lowering.md` | Current. |
| `ownership.md` | Current. |
| `stdlib-types.md` | Current. |
| `compatibility.md` | Current. Its one implementation gap — an automated runtime compatibility matrix — is still real and is R1's, which is externally blocked. |
| `reachability.md` | The rule is current; its fourteen-pattern count is a 2026-08-13 snapshot against a fixture that is now 680 declarations. |
| `dispatch.md` | SUPERSEDED as a plan, current as a reference. It said the dispatch subsystem "has not been built". D1 built witness/thunk/static-metatype dispatch; D2a built the Objective-C selector route, D2b-1 generated one, and D2b-2 added the block route beside it. |
| `generics.md` | SUPERSEDED. It said the gate "skips every generic declaration". T1a/T1b/T1c, T2a/T2b and T3 landed. |
| `callbacks.md` | Three rows corrected. Native Swift closures were "refused until reverse trampolines land" — C1a through C2c landed them. Async completion was "out of scope" — A1 landed it. Objective-C blocks were "refused" — D2b-2 fabricates one. |
| `concurrency.md` | SUPERSEDED as a position. Async was "out of scope for a first release"; A1 landed. The measurements below its banner are what that attempt started from. Actors (A2) are still open. |
| `completion.md` | SUPERSEDED. See above. |

## The dated records

One file per slice, each named with its date. A record states what was
measured, on which host, with the commands that produce it, and what it
does NOT claim. Its code citations pin the commit they measured, so they
stay checkable as the tree moves under them. TestSpecRecordPartition gates it.

Two groups deserve a note:

- **The 44 `swiftui-*` records (2026-08-07 to 2026-08-10)** predate the roadmap
  and belong to the narrow 23-operation scope it replaced. Their SCOPE is
  superseded; their MEASUREMENTS are not, and S1-S6 will be built on them.
- **The `completion-*` and `final-audit-*` records** are audits of that same
  narrow scope. Read them as history, not as a definition of done.

The project constraint that outranks all of this: **do not publish or tag the
narrow 23-operation state as swiftgo complete.**
