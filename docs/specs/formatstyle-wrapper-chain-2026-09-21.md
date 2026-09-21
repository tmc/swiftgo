# Why URL.FormatStyle has no receiver wrapper, measured

2026-09-21, session FCF3C337, at HEAD `9966371e` in a throwaway worktree.
Supersedes the mechanism paragraph of
`docs/specs/url-family-remaining-2026-09-21.md`, which is corrected in place.

## Two dead levers that were masking each other

CLAUDE.md records the FormatStyle/ParseStrategy group as measured worth zero:
lifting the parser gate at `swiftinterface/swiftinterface.go:1680` -- the clause
`strings.Contains(d.ExtensionNominal, ".")` -- moved accepted 767 -> 767, gained
`[]`, lost `[]`.

670602E5 measured the complementary lift on 2026-09-21: forcing `receiverBound`
(`swiftgen/bind.go:644`) true for `URL.FormatStyle` in the default-policy
`blockerGenerator` accepted zero new identities and moved ten member reasons to
`extension target is missing or ambiguous` -- which is emitted at
`swiftinterface/swiftinterface.go:1681`, under that same dot clause.

That lift was **applied**, not inactive: CLAUDE.md's criterion is that a lift
with zero acceptance delta *and* zero reason delta has not been shown to have
been applied, and this one moved ten reasons. So for the ten extension-scoped
members the two gates are a conjunction, each masking the other, and no
measurement before this one had lifted both.

## But the wrapper is not blocked by either gate

Lifting both would still not build the wrapper, because `receiverBindings`
(`swiftgen/bind_receiver.go`) forms a group only from declarations written in
the type's **own body**, and `URL.FormatStyle`'s body has no bindable member.
Measured, all nine of them:

    2  init
    4  conformance boilerplate: ==, encode, hash, hashValue
    3  nested type declarations: Component, ComponentDisplayOption,
       HostDisplayOption

Its actual API -- the ten builder methods and `format()` -- is entirely
extension-scoped. So the body supplies no member to group on, and the extension
supplies members the dot gate refuses. Neither gate is the reason the wrapper is
absent; the shape of the declaration is.

## Nesting is not the blocker, from a second direction

`URL.Template.VariableName` is a dot-nested type and it **is** one of the 37
receivers the default-policy generator builds. 670602E5 concluded kind-not-nesting
from the parameter side (`receiverParamType`, `swiftgen/bind_member.go:24-75`,
admits scalars, String and Optionals and has no option-enum lowering). This is
the same conclusion reached from the receiver side, and the two are independent.

## The floor is under all of it

The FormatStyle initializer's eight parameters are all
`ComponentDisplayOption` or `HostDisplayOption`. Neither is a receiver: the 37
receivers include neither, and the six URL-family ones are `URL`,
`URLComponents`, `URLError.Code`, `URLQueryItem`, `URLResourceValues` and
`URL.Template.VariableName`. What the pinned baseline accepts for those two
types is 11 **static property getters** (`.always`, `.never`,
`.omitIfHTTPFamily`, `.description`, `.hashValue`) plus one static factory --
no instance member and no initializer.

CORRECTED 2026-09-21, same day, by reading the emitted artifact instead of the
gate: an earlier version of this section concluded "there is no Go value a
caller could construct to pass," and that is false. Not being a
`receiverBindings` receiver is not the same as having no Go representation. Both
option types are emitted as owned-value wrappers -- `Close`, `Size`,
`StorageBytes`, `Description`, `HashValue` -- and the seven static getters above
are emitted as seven Go constructors that allocate a `ManagedValue`, call the
accessor through the indirect-result register, and return owned storage
(`URLFormatStyleComponentDisplayOptionAlways` and its six siblings). All seven
are accepted under default policy, not only in the shipped opt-in config.

So the value exists and a caller can hold one. What is unmeasured is whether it
can be PASSED: `paramShapeOf` and `receiverParamType`
(`swiftgen/bind_member.go:24-75`) admit scalars, String and Optionals and have
no lowering for these, which is 670602E5's original kind finding. A precedent
for admitting a struct pointer as a parameter already exists at
`swiftgen/refuse.go:748-762`, which is how `URLResourceValues` is passed today.
That is the next measurement, and it is a lever rather than a chain.

## The falsifier

If the option types are given a constructible Go representation and
`URL.FormatStyle` still accepts nothing, this record is wrong about the
ordering. Score it the way CLAUDE.md requires: diff the accepted identity set in
both directions and diff the reason histogram, against
`go run ./cmd/sdkcensus -only Foundation -family URL`, whose standing numbers
are 220 declarations, 96 accepted, 82 of 163 real API.
