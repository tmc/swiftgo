# What is left in the URL family, measured

2026-09-21, session FCF3C337. Every number here was re-derived at HEAD on the
day it was written; none is carried from a previous record.

The question this answers is "what would finishing the URL family mean", asked
against `go run ./cmd/sdkcensus -only Foundation -family URL`.

## The standing numbers

    URL family: 220 declarations | 96 accepted | 124 refused
      real API: 82 accepted of 163, excluding 57 boilerplate

`TestURLFamilyCensus` re-derives these live and they match
`swiftgen/testdata/url-family.json` exactly. AMENDED: the denominator read 169
of 51 boilerplate when this was written; `a95030c3` widened that axis by six
rows no Go caller can call, so it is 163 of 57 and the rate is 50.31%. The 82
accepted did not move -- none of the six was ever bound. 96 is default policy.

## The extension-shape lever is worth two rows, and neither is API

`TestURLFamilyCensus` carries a live counterfactual, not a prediction: it lifts
the shape clause on exactly the URL-family rows that carry it and re-runs the
generator. It has a vacuity guard (`lifted == 0` is fatal) and an over-binding
guard (`binds == lifted` is fatal), so a zero from it is a measurement.

    extension-shape group: 41 declarations
    extension-shape group: 2 of 41 rows bind once the clause is lifted

The two that bind are
`Foundation.ext:URL.Template.Value.init(stringLiteral: Swift.String)` and
`Foundation.ext:URL.init(fileReferenceLiteralResourceName: Swift.String)` --
both literal-initializer conformance boilerplate. So the largest single
refusal group in the family is worth zero real API, and that is now measured
rather than argued.

## The remaining surface is one type, and one mechanism

The second blockers the counterfactual names are concentrated, not scattered:

| rows | second blocker |
| --- | --- |
| 10 | `member of extension URL.FormatStyle; no receiver wrapper is built for that type` |
| 7 | the same, for `URL.ParseStrategy` |
| 7 | `unmeasured: String parameter`, all on `URL.ParseStrategy` component setters |

Adding the first-blocker histogram's 28 FormatStyle/ParseStrategy rows, very
nearly the whole remaining addressable URL surface is those two nested types.

CORRECTED: `swiftgen/refuse.go:277` was named here as "the decider". Measured
four ways, it is the middle of three gates in series and is the live reason for
these rows in no arm at HEAD; see `formatstyle-three-gates-2026-09-21.md`.

## This is not the lever CLAUDE.md measured dead

CLAUDE.md records FormatStyle/ParseStrategy as measured worth zero: accepted
767 -> 767, gained `[]`, lost `[]`. That measurement lifted the parser gate at
`swiftinterface/swiftinterface.go:1680`, which refuses any extension nominal
containing a dot. The rows then fell through to a *different* gate three
levels downstream -- `receiverBound` in `swiftgen/bind.go:644` finding no
receiver binding for the type. Both records are correct and they are not about
the same clause. That earlier entry's own closing sentence anticipated this:
"Neither result says the modern path API is unreachable. Each says the thing
that was assumed to stand in front of it does not."

## What URL.FormatStyle's dependencies are, and what is still open

This is the part that makes it a slice rather than a wish, and it was checked
rather than assumed.

`URL.FormatStyle` is declared `public struct FormatStyle` with its own body,
inside `extension Foundation.URL`, and it has a public, non-throwing,
non-failable designated initializer:

    public init(scheme: ComponentDisplayOption = .always,
                user: ComponentDisplayOption = .never, ...)

All eight of its parameters are `URL.FormatStyle.ComponentDisplayOption` or
`URL.FormatStyle.HostDisplayOption`. CORRECTED THREE TIMES; see
`docs/specs/formatstyle-wrapper-chain-2026-09-21.md`. This section read the
option types' 11 accepted identities as proof the init was unblocked, then
called them "bound RECEIVERS, six methods each", then said nothing could
construct them. Measured: they are not `receiverBindings` receivers (the
default-policy generator builds 37 and neither is among them), but they ARE
emitted as owned-value wrappers, and the seven static getters become seven Go
constructors returning owned storage. A caller can hold one. Whether it can be
passed is the open question, and `paramShapeOf` is where that is decided.
Reading the emitted Go, not the gate, is what settled all three.

Defaulted parameters are NOT the blocker, measured after this was written:
`Param.Default` stores them and the generator emits explicit arguments
(reported by 670602E5, not independently re-run here). Lowering is next.

## ParseStrategy is not the same slice

Its seven `unmeasured: String parameter` rows take
`URL.ParseStrategy.ComponentParseStrategy<Swift.String>`, a generic nested
type. That is a materially harder shape than FormatStyle's plain option enums
and should not be folded into the same estimate.

## The falsifier

If a receiver wrapper for `URL.FormatStyle` is built and the accepted count
does not move, or moves without those ten rows appearing in
`accepted_identities`, this record is wrong about the mechanism. Per CLAUDE.md,
diff the accepted identity set in both directions and diff the reason
histogram: a lift with zero acceptance delta and zero reason delta has not been
shown to have been applied.
