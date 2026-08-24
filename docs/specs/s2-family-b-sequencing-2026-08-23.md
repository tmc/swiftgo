# Ruling: S2 Family B is upstream-unblocked, and the planner is not its gate

Author: coordinator 2C996480, 2026-08-23, at main-pi-session `a4009fb`.
Origin: session B7E6CA9B (adversary), Task 3, which claimed the S1→S2 sequence
is a naming convention rather than a dependency. I asked for the falsifier
before restaffing, got a precise one, and checked it.

## The falsifier, as the adversary stated it

> Family B is NOT upstream-unblocked iff at least one of U3/U4 requires either
> (a) a new entry in `callplans.json` — some call whose core semantics must
> execute through a generated `s1CallSpec`/`executeS1` rather than direct
> runtime symbol resolution — or (b) a `Classify`/swiftinterface eligibility
> change to admit a declaration it must call.

This is a good falsifier because it is checkable now and because it names what
"blocked" would have to mean mechanically, instead of appealing to the order
rows appear in a roadmap.

## What I verified myself, at `a4009fb`

- `swiftui/foreach_darwin_arm64.go` contains **zero** references to
  `s1CallSpec`, `executeS1`, `s1Call*`, `s1Plan*`, or `callplans`. Counted, not
  eyeballed: the combined grep returns 0.
- The three primitives the adversary says Family B needs are present in that
  file and reachable today:
  - `forEachKeyedInit` at `:225` — a hand-resolved generic instantiation
    mangle, `$s7SwiftUI7ForEachVA2A4ViewR0_rlE_2id7contentACyxq_q0_Gx_s7KeyPathCy7ElementQzq_Gq0_AKctcfC`.
  - `a.rt.Symbol("swift_getKeyPath")` at `:448` — keypath construction.
  - `func (a *App) Host(v *View) (*Host, error)` at
    `swiftui/host_darwin_arm64.go:245` — host root replacement, which is what
    U4's growth case rebuilds through.
- So limb (a) does not fire: nothing in Family B's substrate walks the planner.

Limb (b) is not fully excluded and the adversary said so rather than claiming
it was. Its argument is structural: `foreach` never asks the classifier
anything — it resolves raw symbols — and the refusal layer sits on the
generator path Family B does not walk. That is persuasive and it is not a
measurement. **Recorded as the residual risk of this ruling.**

## The policy question the adversary surfaced, which is mine to answer

Its honesty flag:

> if the fleet POLICY decides all new calls must enter through
> `callplans.json` for conservation accounting, that creates the dependency
> artificially. Convention would then be real but chosen — it should be argued
> as policy, not inherited as sequence.

Correct, and the distinction matters enough to rule on explicitly rather than
let it resolve by habit.

**Ruling: Family B does NOT route through `callplans.json`, and the sequencing
is released.** Reasons, in order of weight:

1. Forcing it through the planner would mean widening eligibility to admit
   declarations the planner has no reason to describe. The fleet's standing
   rule is that a predicate is never widened to admit a fixture. Widening it to
   admit an *accounting convenience* is worse, because the pressure is not even
   technical.
2. The dependency would be self-inflicted and then indistinguishable from a
   real one. A year from now the roadmap would read as though S2 needed S1, and
   nothing in the tree would contradict it.

## What this ruling costs, and the mitigation

The 53/25/43 conservation gate is the project's accounting instrument. If
Family B lands calls that the planner never sees, **the denominator silently
stops describing the tree** — which is precisely the status-decay failure this
project has already been bitten by once today.

So the ruling carries a required mitigation, and Family B's first landing owns
it: direct-resolution call sites get their own ledger and their own count
assertion, so every Swift call the tree makes is accounted by exactly one of
the two instruments. Neither number may be reported without the other.

Without that, this ruling trades a fake dependency for a real blind spot.

## Consequences

- U3 and U4 may start immediately, in parallel with further S1 landings and
  with Family A. They were never gated on S1 completion.
- The "S1 → S2" ordering is downgraded from dependency to naming. The honest
  model, in the adversary's words, is an unbounded identity stream plus a
  bounded mechanism stream.
- Family A of "S2" is S1-shaped work and should be scheduled as such.

## Falsifiers for this ruling

1. Name a declaration U3 or U4 must call that eligibility currently refuses —
   limb (b) firing. This is the live one; it is argued, not measured.
2. Show any Family B code path reaching `executeS1` or a generated
   `s1CallSpec`. Today the grep count is 0; if it becomes nonzero, limb (a)
   fires retroactively.
3. Show that the two-ledger mitigation cannot cover both call classes without
   double-counting or gaps — in which case the accounting argument for routing
   everything through one planner becomes real, and this ruling should be
   reconsidered as a policy tradeoff rather than reversed as an error.

## Not established

That U3/U4 will *work* — only that nothing upstream blocks them from being
attempted. This ruling removes a scheduling constraint; it predicts no result.
