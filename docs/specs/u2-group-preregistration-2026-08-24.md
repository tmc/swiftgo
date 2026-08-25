# Preregistration — S2 U2, Group passthrough (2026-08-24)

Worktree: `/Users/tmc/tmp/swiftgo-fleet6-patha` at merge `0580fc3`
(56 calls / 25 lookups / 46 operations, re-derived by jq). Written BEFORE any
code change. Scope source: `docs/specs/s2-decomposition-2026-08-23.md`
§3-U2 and §4-U2 (including the collapse kill-criterion).

## Candidate

Identity (convention per landed V/H/Z identities):
`SwiftUI.Group.init<Content where Content: SwiftUI.View>(content: () -> Content)`

Interface: SwiftUICore.swiftinterface line 2704 — `@inlinable nonisolated
public init(@SwiftUICore.ViewBuilder content: () -> Content)` in the
`Group : View where Content : View` extension; `@frozen public struct
Group<Content>` at line 2675 with the single stored property `content`.

## Measured evidence before this file

Caller IR (`~/tmp/swiftgo-s1-probe/probe-group.swift` → `.ll`,
swiftc -Onone arm64-apple-macos26.0):
- line 62: `call swiftcc void
  @"$s7SwiftUI5GroupVA2A4ViewRzlE7contentACyxGxyXE_tcfC"
  (ptr noalias sret(%swift.opaque) %0, ptr <closure thunk>, ptr %1,
  ptr @"$s7SwiftUI7AnyViewVN", ptr @"$s7SwiftUI7AnyViewVAA0D0AAWP")`
- Lowering: indirect result (Group<AnyView> wraps one word but is returned
  indirectly here); content closure function + context; AnyView metadata +
  View witness hidden pair. NO alignment, NO spacing arguments.

Exports (SwiftUICore trie, 46111 lines): init symbol → 1 hit;
Group generic descriptor `_$s7SwiftUI5GroupVMn` → 1 hit; fabricated negative
→ 0 hits.

## Predictions

| Item | Prediction |
|------|-----------|
| Delta | calls 56→**57** (+GroupInit); lookups 25→**25 (+0)** (descriptor-const precedent, same reasoning as U1); operations 46→**47** (+Group op) |
| Plan shape | self none, indirect_result TRUE, args = int reg0 (closure fn) + int reg1 (closure ctx), hidden content-metadata reg2 + content-witness reg3, result none. VStack minus alignment+spacing. No schema change. |
| Wrapper | `App.Group(children ...*View)` via `buildStack` with an alignment callback returning ZERO words and nil spacing (both now expressible after U1's multiword widening). |
| Sharing | none needed; GroupInit backs only the new operation. |
| Bridge | sibling repo already has no SUIGroup entry — additive `SUIGroup(children, count)` pattern-identical to SUIVStack will be added (landed promptly per A1). |

## Oracle + mutation (per §4-U2)

- Collapse probe FIRST (kill criterion): if a Go-built Group of N texts
  renders identical to fewer children / blank in a way indicating collapse,
  record the negative and drop Group from M0 rather than faking passthrough.
- Oracle `TestGroupPassthroughOracle`: Group-wrapped two texts render
  IDENTICAL to bare two texts rendered without the group (passthrough);
  control: differs from single-child render.
- Mutation `TestGroupPassthroughMutation` (CONTENT class): wrong arm builds a
  ONE-text Group against the bridge's two-text fixture → equality must FAIL.
  Red proven on neutered-style scratch BEFORE landing, null control in same
  lane session; marker uniqueness grepped before landing.

## Refusal criteria

- Init/descriptor symbol absent from exports → refused. (Not triggered.)
- IR lowering not expressible in schema → refused. (Not triggered: plain
  registers + existing hidden pattern.)

sha256 of this file at registration:
b961403a3612fd3acbd525a046f53a44ad6cbdd3d1589296c8789974752ab27a
