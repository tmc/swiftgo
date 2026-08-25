# s1ZeroSizeLeaf restoration preregistration — runtime zero-size measurement

Author: path-a (7A91760B). Base: f3dd066 (verified at HEAD). Assigned by
analyzer 8A8CFC97; mechanism prototyped by adversary B7E6CA9B outside the
repo and handed over with answers incorporated below. This is a
RESTORATION of the assertion deleted by 080ea06, not a new feature.
Code lands only after this file is committed; sha256 goes in the landing
commit message.

## Premise under repair

080ea06 replaced Circle/EmptyView's lookup-only routes with generated S1
call plans and deleted s1ZeroSizeLeaf — the only runtime assertion that
Circle/Rectangle/EmptyView have layout size 0. The adversary's Family-A pin
gate (predicate: self:none AND not-indirect AND result:none) licenses that
predicate on 'result:none implies zero-size'. Two landed artifacts rest on
this now-unmeasured premise.

## Deliverable

One tagged test `TestS1ZeroSizeLeaf` (original name restored;
darwin && arm64 && swiftuioracle), file
swiftui/s1_zero_size_leaf_darwin_arm64_test.go:
- Resolve identities via rt.TypeByMangledName using repo-canonical callplans
  lookup consts (adversary handoff item 1 — no re-typed literals):
  members s1TypeCircle, s1TypeRectangle, s1TypeEmptyView → assert
  VWT().Size == 0; controls s1TypeText == 32, s1TypeAnyView == 8,
  s1TypeSpacer == 9 (near-miss control per adversary recommendation:
  catches any future "size<16 means inert" shortcut), s1TypeDivider ==
  <pin observed measured value at implementation time, documented as
  measured-not-assumed>.
- VWT().Size directly (adversary slight preference; Layout() converges —
  swiftruntime.go:581 reads vwt.Size).
- Runs under onMain + Run like sibling leaf tests.

## Falsifiers

F1. THE FINDING CLAUSE: if any member identity measures != 0 at runtime,
    the test lands RED or does not land — the disagreement is itself the
    result and must be reported, not adjusted away. A deleted expectation
    that refutes is a refutation.
F2. Controls vacuous: mutation proof — corrupt one member expectation in a
    scratch worktree (e.g. expect AnyView==0) and confirm RED fires through
    the control assertions, not merely a compile error; restore precisely.
F3. Counts move from 57/25/48 (test-only slice; no manifest touch).

## Gate sequence

g1. Null control: TestS1ZeroSizeLeaf green on base before mutation proofs.
g2. Scratch compiling mutation -> RED -> precise restore -> GREEN.
g3. Landed tree: full ./... + tagged witness PASS counts by grep.
Ancestor check (merge-base --is-ancestor) run on shared main-pi-session
before any closure report.
