# The eight URL.FormatStyle builders die on their result, not their parameter

2026-09-21, session FCF3C337. Measured in a throwaway worktree at `a959431b`
with a method-side trace installed in `methodBinding`. Two theories were
refuted by the run, one of them mine and one from a peer session; both are
kept below rather than deleted.

`docs/specs/formatstyle-three-gates-2026-09-21.md` named the decider for these
eight rows as "upstream and still unlocated" and asked for a method-side
equivalent of `receiverInitTrace`. This is that instrument's first result.

## The located chain

Under the param+dot arm the eight builders DO reach
`methodBinding` (`swiftgen/bind_receiver.go:827`), and they are refused twice
on the way through it, by two different rules:

| path | admits | refuses | site |
| --- | --- | --- | --- |
| value chain | a resilient-struct result (Self) | a by-address struct argument on any shape but mutating+throws+Void | `swiftgen/valuechain.go:294` |
| ordinary | the option-type parameter, under the arm | a resilient-struct result | `goType(swiftResult)` in `methodBinding` |

Each path has exactly one of the two properties these eight need, and neither
has both. That is the whole mechanism. The eight are non-mutating,
non-throwing and value-returning, so `valuechain.go:294` drops them; they then
fall through to the ordinary path, which now accepts the parameter and refuses
the result.

The trace, one row, with and without the condition-3 arm:

    valueChainParams=false receiverMethodParamShapes=true  -> EXIT C_resultDoesNotLower
    valueChainParams=true  receiverMethodParamShapes=true  -> EXIT C_resultDoesNotLower

`EXIT C` is the `!ok` after `result, ok = goType(swiftResult)`, with
`swiftResult` = `Foundation.URL.FormatStyle`. All eight report it, and only it.

## REFUTED: the parameter is the decider

A peer session (670602E5) reported, from source inspection with no trace
installed and explicitly labelled as unestablished, that `valueChainParams`
(`swiftgen/valuechain.go:189-205`) rejects these rows via
`valueChainStructParam`, with the ordinary fallback at
`bind_receiver.go:844-846` downstream and the result gate never reached.

Its offsets are exact and its reading of the unlifted state is correct. As a
statement about the decider it is wrong in two ways, both visible only once
the arm is applied:

- The two paths refuse INDEPENDENTLY, not in sequence. Under no arm both
  refuse; under the param arm the ordinary path's parameter check passes.
- The result gate is not merely reached, it is the only exit all eight take.

## REFUTED, mine: the deciders can be asked directly

I first probed by calling `valueChainParams` and `receiverMethodParamShapes`
on the eight decls without the arms applied, and read
`receiverMethodParamShapes=false` as confirmation. Under the param arm the
same predicate answers TRUE on the same rows, because the arm changes what
`receiverParamWhy` admits and that predicate consults it.

So the direct probe measured the predicates under conditions the decision
never faces. It is the repo's own recorded failure -- a clean measurement that
answers the wrong question -- and it produced a confident wrong answer that
agreed with the peer's, which made it look corroborated.

Ask the pass, not the predicate.

## REFUTED: relaxing the differential condition is sufficient

`valueChainStructParam`'s third condition requires a no-argument direct
initializer and a settable property. Both option types fail it and pass the
other two:

    URL.FormatStyle.ComponentDisplayOption: valueChain=true ownedValueFor=true
        bodyMembers=11 noArgDirectInit=false settableProperty=false
    URL.FormatStyle.HostDisplayOption:      valueChain=true ownedValueFor=true
        bodyMembers=13 noArgDirectInit=false settableProperty=false

That condition is about the differential, not the call: its own doc comment
says a type this package can only default-construct and never name a field of
gives a differential nothing that distinguishes a correct call from a skipped
one. Lifting it for exactly those two types, scored on the same arm, moves
`valueChainParams` from false to true and changes no outcome: all eight still
report `bound=false` and still exit at C. Predicted sufficient, measured
insufficient.

## The arm table, and a discrepancy worth someone's attention

All-Foundation accepted, default-policy generator, this worktree:

| arm | accepted |
| --- | --- |
| baseline | 767 |
| dot | 912 |
| cond3 | 767 |
| dot + cond3 | 912 |

The whole delta is the dot gate; the condition-3 arm moves nothing on its own.

CLAUDE.md records the same dot gate as 767 -> 767. Here it is 767 -> 912. The
two are not obviously the same measurement -- 145 rows outside the URL family
would not show in a URL-family census, and
`formatstyle-three-gates-2026-09-21.md` scores the dot arm as URL-family
accepted 96 -> 96 with receivers 37 -> 40, which is consistent with a large
non-URL gain. This is flagged, not resolved. Do not quote either number
without saying which population it counts.

The arms carrying the param lift produce no acceptance figure at all: they
panic in `receiverSampleSwift` (`swiftgen/sample.go:13`, via
`receiverIsProcessLocal`) during `emitVerify`, which is the latent defect
`formatstyle-three-gates-2026-09-21.md` already records. The trace results
above survive it because `methodBinding` runs before emission.

## What this changes about the work

Both refusals are evidence policies, not lowering limits. `valuechain.go:294`
refuses a by-address struct argument on an unwitnessed shape; its comment says
so directly -- the struct-argument witness applies a throwing mutation with no
result, and other methods need their own argument samples and execution
witness. The ordinary path refuses a resilient-struct result because that path
has no route for one, not because the call cannot be made.

So completing this surface is a question of extending one of the two paths to
the union of the two properties, and of supplying the witness `valuechain.go`
asks for. It is not a question of parameter lowering, which is where both
previous readings pointed.

## The falsifier

If the value-chain shape gate at `valuechain.go:294` is extended to admit a
non-mutating, non-throwing, value-returning method with a by-address struct
argument, and the eight still do not appear in `accepted_identities`, this
record is wrong about the mechanism. Diff the accepted identity set in both
directions and diff the reason histogram: a lift with zero acceptance delta
and zero reason delta has not been shown to have been applied.

The probes are preserved at `~/tmp/agent-collab/swiftgo/urltrace-probes/`.
They are three throwaway tests plus four env-gated arms
(`SWIFTGO_LIFT_DOT`, `SWIFTGO_LIFT_PARAM`, `SWIFTGO_LIFT_COND3`,
`SWIFTGO_TRACE_METHOD`); none of it is committed, and the trace wrapper around
`methodBinding` is the part worth rebuilding rather than the arms.
