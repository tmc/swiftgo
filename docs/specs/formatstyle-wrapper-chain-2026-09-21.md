# Why URL.FormatStyle has no receiver wrapper, measured

2026-09-21, session FCF3C337. REWRITTEN the same day: the first version of this
file argued FormatStyle was a four-link dependency chain and that parameter
lowering was its last link. That was wrong in both directions, and the
measurement that settled it is below. The refuted versions are kept in git
history at `19b62229` and `8b95a7f4` rather than erased.

## The answer

`URL.FormatStyle`'s receiver group **is** formed. Its initializer is then
refused because of its parameter types, and that is why no wrapper is built.
Parameter lowering is the FIRST link, not the last.

Measured with the generator's own `receiverInitTrace` hook
(`swiftgen/receivertrace.go:18`), installed over the default-policy
`blockerGenerator`, with a guard that fails if the hook never fires (it fired
195 times):

    URL.FormatStyle  step=param shapes refused  detail=parameter type nominal
      Foundation.URL.FormatStyle.ComponentDisplayOption; <x6 more>;
      parameter type nominal Foundation.URL.FormatStyle.HostDisplayOption

All eight parameters of the designated initializer, named individually. The
decider is `g.receiverParamShapeWhy` at `swiftgen/bind_receiver.go:645`, inside
`buildReceiverBinding`. With no valid initializer that function returns
`ok=false`, the group is filed in `g.unwrappedGroups` (`bind_receiver.go:187`),
no wrapper is emitted, `receiverBound` is false, and the ten extension-scoped
members are refused with "no receiver wrapper is built for that type".

So the order is: parameter shapes -> initializer -> wrapper -> members. Every
downstream gate is a consequence of the first one.

`URL.ParseStrategy` and both option types are refused at the same step for a
different reason, `parameter type existential`, which is not the same lever.

## Why the earlier lift measured nothing

670602E5 lifted `paramShapeOf` on the census refusal path and got accepted 96,
refused 124, gained `[]`, lost `[]`, reason histogram unchanged -- and its
vacuity guard failed, because no census row reached that call at all. The
diagnosis was right and the call site was wrong. `extensionInitializerRefusal`
(`swiftgen/refuse.go:303-306`) runs on the refusal path; the decision that
matters was already taken inside `receiverBindings`, before any row is
classified. A lift there is unreachable by construction.

That vacuity guard is the reason this is known rather than assumed. Without it
the zero would have read as "the lever is dead."

## What was wrong here before, and the cause

Three claims in this file and its companion were false, all landed and all
corrected:

1. That the two option types were "bound RECEIVERS, six methods each". They are
   not receivers; the default-policy generator builds 37 and neither is among
   them.
2. That nothing could construct them from Go. Both are emitted as owned-value
   wrappers and their seven static getters become seven Go constructors
   returning owned storage (`foundation.gen.go:20139` and siblings), all seven
   accepted under default policy.
3. That `URL.FormatStyle`'s body supplied no member to group on, so no group
   formed. The group forms; it is refused afterwards.

One cause for all three: each was reasoned from gate source or from an identity
list instead of from the emitted artifact and the generator's own trace. CLAUDE.md
already says to walk back from the emitted artifact. The instrument that answered
it in one run, `receiverInitTrace`, had existed the whole time.

## The lever, stated so it can fail

Admit an owned-value nominal as a receiver initializer parameter in
`receiverParamShapeWhy`, the way `swiftgen/refuse.go:748-762` already admits a
struct pointer for `URLResourceValues`. Predicted: `URL.FormatStyle`'s
initializer becomes valid, a wrapper is built, and the ten extension members
stop reporting "no receiver wrapper is built for that type".

Score it against `go run ./cmd/sdkcensus -only Foundation -family URL`, whose
standing numbers are 220 declarations, 96 accepted, 82 of 163 real API. Diff the
accepted identity set in both directions AND the reason histogram. Guard the run
two ways: fail if no initializer is admitted that was not admitted before
(vacuity), and fail if every group suddenly builds (over-binding).

If the wrapper builds and the ten members still do not bind, the dot gate at
`swiftinterface/swiftinterface.go:1680` is the next blocker and this record is
wrong that it is downstream only.
