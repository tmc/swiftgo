# URL.FormatStyle is three gates in series, and the third is the one

2026-09-21, session FCF3C337. A four-arm lift-and-diff at HEAD c55fbbfe, run in
a throwaway worktree. Predictions were written before the arms were run, and two
of mine were refuted by them; both refutations are kept below.

## The arms

Two gates were lifted independently and together, each env-gated so one binary
serves every arm. Scored with the URL-family census
(`urlFamilyDecl`, the authoritative scoping rule), diffing accepted identities
in both directions and the reason histogram.

- **param**: `receiverParamWhy` (`swiftgen/bind_receiver.go:1460`) admits the two
  `URL.FormatStyle` option enums as receiver initializer parameters.
- **dot**: the extension-nominal dot gate
  (`swiftinterface/swiftinterface.go:1680`).

| arm | accepted | receivers | FormatStyle wrapper | gained | lost |
| --- | --- | --- | --- | --- | --- |
| baseline | 96 | 37 | no | -- | -- |
| param | **98** | 38 | **yes** | init, hashValue.getter | `[]` |
| dot | 96 | 40 | no | `[]` | `[]` |
| param + dot | **98** | 41 | yes | init, hashValue.getter | `[]` |

## What the arms establish

**The parameter gate is real, liftable, and worth one row of real API.** It is
the only arm that moves acceptance. It builds the wrapper that three previous
records said could not be built. Its yield is the designated initializer plus
`hashValue.getter`, and `hashValue` is boilerplate under the family's own
exclusion, so the real-API delta is 1.

**The dot gate is worth zero even with the wrapper built.** It adds three
receivers and no identities, in the joint arm as in isolation. This reproduces
CLAUDE.md's 767 -> 767 for the same gate and extends it: the earlier measurement
could be read as "zero because nothing downstream was ready", and the joint arm
closes that reading.

**REFUTED, mine, 2026-09-21: "the two levers mask each other."** I wrote that
lifting either alone drops the rows onto the other. The joint arm is exactly the
param arm -- 98, same two identities. They are in series, not in a mutual mask.

**REFUTED, mine: `refuse.go:277` is the decider for the remaining surface.**
`docs/specs/url-family-remaining-2026-09-21.md` says so at its line 50. Its
table above that is correctly labelled "second blocker" and is not the error;
the sentence naming a single decider is. Measured, `refuse.go:277` is neither
end of the series: at HEAD the eight rows are refused earlier, at the dot gate,
and once both gates are lifted they are refused later, at the method shape.
It speaks only in the middle arm. I had also carried the no-wrapper string in
my own reasoning as if it were those rows' live reason, which it is not -- they
carry 8 x "extension target is missing or ambiguous" and 2 x "extension has
conformance" at HEAD.

## The third gate, which no previous record saw

The eight rows change reason at every layer, which is what makes the series
visible:

| arms | what the eight rows report |
| --- | --- |
| baseline | extension target is missing or ambiguous |
| dot | member of extension URL.FormatStyle; no receiver wrapper is built |
| dot + param | method of extension URL.FormatStyle is ambiguous or unsupported |

Only the joint arm reaches the third. Named, the eight are one shape:

    ext:URL.FormatStyle.scheme:   =...ComponentDisplayOption#false -> URL.FormatStyle
    ext:URL.FormatStyle.user:     ...
    ext:URL.FormatStyle.password: ...
    ext:URL.FormatStyle.host:     =...HostDisplayOption#false      -> URL.FormatStyle
    ext:URL.FormatStyle.port, .path, .query, .fragment

Eight builder methods, each taking one option enum and returning Self. So the
whole addressable FormatStyle surface is one mechanism on two axes: lower the
option enums, as a parameter and as a value result of the receiver's own type.
CORRECTED same day: this named `valueChainUndifferentiated`
(`swiftgen/valuechain.go:1086`) as the value-result axis. It is referenced only
at `emit_verify.go:429` and `:731` -- it gates differential emission, never
binding acceptance, so it cannot move a census identity by construction. A lift
of it measured 0 identities, as it must. The parameter axis is the arm measured
here; the value-result axis is LOCATED 2026-09-21 and IS the decider --

That third label is not a gate, and this matters for anyone reading the table
above as a lead. `refuse.go:279` is the fall-through default of the refusal
EXPLAINER: `extensionMethodRefusal` has already been told the row failed and is
only choosing a string, and 279 is what it says when no earlier case matched.
So "method of extension URL.FormatStyle is ambiguous or unsupported" records
that the explainer ran out of cases, not that a decision was taken there. The
decision is upstream. LOCATED 2026-09-21: `valuechain.go:294` + the result.

CLAUDE.md's standing warning says the same thing from the other side: "method
of extension URL is ambiguous" is one of the two strings it records as
describing the cause of close to none of the rows that carry it, because
`receiverRefusalKind` never asks about parameters. Do not size work off it.

What would locate it: there is no method-side equivalent of
`receiverInitTrace`, which covers initializers only. A method-side trace on the
member bind path, reporting the step that dropped each of the eight, is the
instrument this needs. `receiverInitTrace`'s own doc says why to watch the code
rather than replay its filters -- replaying has twice produced a number that no
longer matched the pass it claimed to describe.

## Two defects the lift walked into, both latent at HEAD

Neither is caused by the lift; the lift made them reachable.

- `exportedName` (`swiftgen/plan.go:158`) indexes `r[0]` without a length check
  and panics on "". It is reached from `receiverConstructorGoNames`
  (`bind_receiver.go:588`) via `receiverGoType`, which answers "" for any type it
  does not lower. Unreachable today only because no admitted parameter lowers to
  "".
- `receiverSampleSwift` (`swiftgen/sample.go:60`) panics in its default case
  while its own doc comment says "the default is unreachable, and it is `0`
  rather than a panic because a generator that crashed on an unexpected type
  would be worse than one whose differential disagrees." The comment describes
  code that is not there. Prose is not gated here.

An unscoped version of the param lift -- admitting any module nominal -- panics
the sample path on `*LocaleComponents`, so the parameter gate is load-bearing
well beyond this family. That is a separate measurement and is not sized here.

## What a real lift would have to carry

The arm above is a measurement, not a candidate patch. It stubs both sample
sides, and the Go stub is where the remaining difficulty is visible: the Go
construction of an option is fallible --
`lib.URLFormatStyleComponentDisplayOptionAlways()` returns `(*T, error)` -- and
the sample grammar has no room for an error. A shippable lowering needs a
sample representation for an owned-value parameter, not only an admission.

## The falsifier

If the two option enums are lowered on both axes and the eight builder methods
still do not appear in `accepted_identities`, the third gate is not the method
shape and this record is wrong. Score with
`go run ./cmd/sdkcensus -only Foundation -family URL`, diff identities in both
directions and the reason histogram, and keep the vacuity and over-binding
guards: a lift with zero acceptance delta and zero reason delta has not been
shown to have been applied.

## The falsifier fired: there are five gates, and the fifth is the mangler

Added 2026-09-21, same session, after the section above was written. The
falsifier directly above says: if the option enums are lowered on both axes and
the eight builders still do not appear in `accepted_identities`, the third gate
is not the method shape. That is what happened, measured in
`~/tmp/wt-g3-FCF3C337` at HEAD `94f9b0da` under the joint arm.

Every failure return in `methodBinding` was tagged with its own line number.
All eight builders print `MB enter` with `valueChain=true results=1`, produce no
drop at `receiverMethodParamShapes` or `receiverCallbackMethodAllowed`, and all
eight leave at the `!ok` return under `result, ok = goType(swiftResult)`
(`swiftgen/bind_receiver.go:849`, returning at `:853-854`). Each builder answers
`Foundation.URL.FormatStyle`, which `goType` does not lower.

That site was then lifted for exactly that one spelling. The lift was applied,
not merely written: the tagged return went from 776 hits to 0. Acceptance did
not move -- the same ten rows, the same eight builders, still refused at
`generate.go:260`. A reason delta with zero acceptance delta names a live gate
that is not the last one.

With that gate lifted the eight fall to a fifth site, `swiftmangle.MangleFunc`,
which returns an error for all eight and states its own cause:

    mangle func Foundation.scheme: receiver: type "Foundation.URL" needs a nominal kind

The receiver it reports is `Foundation.URL`, while `typeName` at `MB enter` is
`URL.FormatStyle`. The mangler resolves the dotted nominal, reaches the
ENCLOSING type and finds no nominal kind for it; `gr.kind` carries the innermost
kind only. This is a nested-type mangling gap. It is not a result-lowering gap
and not a parameter gap, and no amount of either will reach it.

So the series for these eight is five deep: the parser dot gate
(`swiftinterface/swiftinterface.go:1680`), receiver-parameter admission, the
`goType` result admission at `bind_receiver.go:853-854`, nothing between, and
the mangler. A result lowering to `*URLFormatStyle` paired with the option
parameter lowering would still produce zero accepted rows, because the symbol
cannot be spelled.

### The process error, recorded rather than smoothed over

This record's previous section, and a message sent to the peer session
670602E5, called `bind_receiver.go:853-854` the terminal gate. It is not. The
instrument showed the last INSTRUMENTED return, and an instrument only proves
that a site fires. Lifting it is what shows whether anything stands behind it.
The peer had already redirected a delegated run onto that claim before the lift
refuted it; the correction was sent immediately.

### The next falsifier

If the enclosing nominal's kind is supplied to `MangleFunc` and the eight
builders still do not appear in `accepted_identities`, there is a sixth gate and
this record is wrong about the depth. Score with
`go run ./cmd/sdkcensus -only Foundation -family URL`, diff identities in both
directions and diff the reason histogram, and keep the vacuity guard: check that
the mangler's error count for these rows goes to zero before reading anything
into an unchanged acceptance number.

### The fifth gate has an address: symbol.go:1071, not function.go:758

Added 2026-09-22, session FCF3C337. The section above names `swiftmangle.MangleFunc`
and stops there. `MangleFunc` is not where the error is raised, and the message it
reports exists at two sites, so "supply the enclosing nominal's kind to MangleFunc"
does not name an edit. Resolved by reading the code, and every offset below was
re-derived with `grep -n` at HEAD rather than taken on report:

    appendReceiver      symbol.go:1173   called from function.go:214, which is
                                         what wraps the error "receiver: %w"
    appendNominalDecl   symbol.go:1096   reached from :1182
    t.parent()          symbol.go:1100   URL.FormatStyle -> Foundation.URL
    appendKnownNominal  symbol.go:1052   looks up s.kinds, then foreignNominals
    the error           symbol.go:1071   "type %q needs a nominal kind"

So the failure is the PARENT lookup at `:1100-1101`, not the receiver's own kind:
`gr.kind` carries `URL.FormatStyle`'s kind and arrives intact, and the miss is
`Foundation.URL` being absent from `s.kinds`. `function.go:758` carries the same
message from inside `EncodeType` and is not on this path at all; a fix aimed there
would change nothing and would look like a dead lever.

The next falsifier above should therefore be scored with a vacuity guard that can
fail: count the errors raised at `symbol.go:1071` for these rows, not the errors
returned by `MangleFunc`. The two are not the same number, and the second cannot
distinguish this gate from `EncodeType`.

### Where that came from, and the check that caught it lying

The trace was produced by a NotebookLM probe against a line-numbered sync of
`swiftgen/`, `swiftmangle/` and `swiftinterface/`, then verified locally. The
mechanism was right and is the finding above. Two of its claims were false at a
reported confidence of 0.97: it quoted an eight-line block as `function.go:220-227`
with the wrapper at `:226` -- the wrapper is `:214` and `:226` is `appendLabels` --
and it called that the only site attaching a `receiver: ` prefix, where there are
two (`function.go:214` and `accessor.go:182`).

Numbering the lines of a synced source does not stop a model inventing line
numbers; it only makes the invention cheap to refute. The confidence score was
anti-correlated with correctness here: the fabricated quotation scored higher than
the correct call chain. This is the project's standing rule arriving through a new
door -- verify cited offsets, not content -- and the reason this section carries
the grep rather than the citation.

### WITHDRAWN, 2026-09-22: the section above re-derived a solved problem

The section immediately above opens by saying this record "names
`swiftmangle.MangleFunc` and stops there", and that supplying the enclosing
nominal's kind "does not name an edit". Both are false, and the error is mine.

`docs/specs/formatstyle-mangler-typekinds-2026-09-21.md` was written the day
before, from the same session, and is strictly stronger. It names the lookup
(`symbol.go:1066`), the helper that exists for exactly this
(`manglingTypeKinds`, `swiftgen/bind.go:556`), the one call site missing it
(`swiftgen/bind_receiver.go:903`, found by a `go/ast` scan of all 18
`swiftmangle` literals, 14 of which already supply `TypeKinds`), and the
one-line change. It then measured the result: under the joint arm the
`URL.FormatStyle` refusals go 10 -> 2 and **all eight builders are accepted**,
with the emitted symbols verified against live Foundation exports via
`Generator.Probe`. It landed as `1ba5baa7` on
`claude/FCF3C337-methodbinding-typekinds`.

So the fifth gate was not open when I described it as open. What made this
possible is that this record carried no cross-reference to its own sibling --
still true of the sections above, which is why this one is appended rather than
edited in place.

What survives from the section above is narrower, and is the part that spec
does not state: the message `type %q needs a nominal kind` exists at TWO sites,
`symbol.go:1071` and `function.go:758`, and only the first is on the receiver
path (`function.go:758` is inside `EncodeType`). The `receiver: ` prefix comes
from `function.go:214`, and `accessor.go:182` carries the same prefix for the
property path. Anyone instrumenting this gate should count `symbol.go:1071`,
not errors out of `MangleFunc`.

This is the project's own recorded class, arriving again: grep for the
instrument first. The cost of not doing so was an hour and a commit.

<!-- generated:followups:begin -->

## Followed up on by

Generated by cmd/specfollow from declarations in the records below.
Do not edit. Not census evidence: a generated link records that somebody
declared an edge, never that anybody decided about this record.

- docs/specs/formatstyle-mangler-typekinds-2026-09-21.md
  answers: is the fifth gate a nested-type mangling gap, or a TypeKinds table the caller never supplied?

<!-- generated:followups:end -->
