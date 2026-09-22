# The fifth FormatStyle gate is a missing TypeKinds argument

2026-09-21, session FCF3C337, measured at HEAD `8198d466`. Every number here
was produced on the day it was written, in isolated worktrees; none is carried.

`formatstyle-three-gates-2026-09-21.md` ends by naming a fifth gate --
`swiftmangle.MangleFunc` refusing all eight `URL.FormatStyle` builder methods
with `receiver: type "Foundation.URL" needs a nominal kind` -- and calls it a
nested-type mangling gap. That framing was too pessimistic. The mangler already
mangles three levels of nesting correctly. It was never given the table it
documents as required.

## What the mangler asks for, and who supplies it

`swiftmangle.Func.TypeKinds` (`swiftmangle/function.go:562-564`) says it: "is
nested. TypeKinds must give the kind of each enclosing type." The lookup is
`s.kinds[t.String()]` (`swiftmangle/symbol.go:1066`), and `appendNominalDecl`
below it already writes a nested type's enclosing declaration as an entity of
its own, with a worked three-level example in its doc comment.

`swiftgen` has a helper for exactly this: `manglingTypeKinds`
(`swiftgen/bind.go:556`) "adds the kinds of nominal and each of its enclosing
types to the kinds named by spellings".

Every `swiftmangle.Func`/`Property`/`Initializer` literal in `swiftgen` was
scanned with `go/ast`, not grep: 18 sites, 14 supply `TypeKinds`, 4 do not.
`methodBinding`'s call (`swiftgen/bind_receiver.go:903` at HEAD) was one of the
four, and the only one of them on the receiver path -- its siblings at `:624`,
`:660`, `:1313` and `:1321` in the same file all supply it.

## The one-line change, and what it is worth

    Throws:    d.IsThrows,
    TypeKinds: g.manglingTypeKinds(gr.manglingModule, typeName,
        append(append([]string{}, swiftParamTypes(d.Params)...), swiftResult)),

Note the arguments: the UNQUALIFIED `typeName` plus `gr.manglingModule`, the
shape the four working siblings use. `manglingTypeKinds` prefixes the module to
each prefix of the nominal, so handing it an already-qualified
`Foundation.URL.FormatStyle` duplicates the module and silently omits the
enclosing `Foundation.URL`. Session 670602E5 measured that failure mode
independently and reported the same cause.

**Necessary, measured.** In `~/tmp/wt-g3-FCF3C337` under the joint arm (parser
dot gate lifted, the two option spellings admitted as parameters, and
`Foundation.URL.FormatStyle` admitted as a method result), `URL.FormatStyle`
refusals went from 10 to 2 and all eight builders were accepted. The two that
remain are `parseStrategy.getter` and `format`, both refused for "extension has
conformance", a different mechanism.

**Inert at HEAD, measured on the emitted artifact rather than on a count.**
A new `s.kinds` entry takes priority over `foreignNominals` at
`swiftmangle/symbol.go:1066-1069`, so a disagreeing entry could silently change
a symbol on an already-accepted row -- a change no acceptance count can see. So
every accepted receiver method and property symbol was dumped in both arms and
diffed: 316 rows, byte-identical, none gained, none lost. Foundation census
767 -> 767; URL family 96 -> 96, 82 of 163 real API.

That is the honest summary: this change decides nothing today. It removes the
last gate standing behind the three that are still closed.

## The symbols are real, and two derivations agree

The eight symbols this produces were derived twice, independently, and session
670602E5 passed all eight through `Generator.Probe` against live Foundation
exports. Both derivations are byte-identical:

    $s10Foundation3URLV11FormatStyleV6schemeyA2E22ComponentDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV4useryA2E22ComponentDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV8passwordyA2E22ComponentDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV4hostyA2E17HostDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV4portyA2E22ComponentDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV4pathyA2E22ComponentDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV5queryyA2E22ComponentDisplayOptionVF
    $s10Foundation3URLV11FormatStyleV8fragmentyA2E22ComponentDisplayOptionVF

Agreement between two derivations can describe a shared instrument rather than
the world; the Probe run against the SDK's own exports is what makes these more
than that.

## Why this is committed on a branch, not on main

LANDED 2026-09-21 as `1ba5baa7` on `claude/FCF3C337-methodbinding-typekinds`,
with a go/ast tooth calibrated red three ways. Not on main: that tree carries
69 insertions of another lane's uncommitted work in this file, and `-o`
confines by file, not by hunk. Merge the branch once the file is clean; the
full swiftgen suite is identical on both sides of the change.

## The other three omitting sites are NOT cleared by this

CORRECTED: two of the four were the SAME bug. `methodBinding` dispatches to
`hashIntoMethodBinding` and `asyncMethodBinding` by returning their result,
handing each the same `typeName`, so they are early exits out of this call and
not siblings of it. Both are now fixed; the hasher arm binds 28 nested-type
`hash(into:)` rows across 9 frameworks. `bind.go:516` and `objcselector.go:142`
are exempt per entry. See `receiverpath-typekinds-2026-09-21.md`.

## The falsifier

If the parameter and result lowerings land and the eight builders still do not
appear in `accepted_identities` with this argument supplied, there is a sixth
gate and this record is wrong. Score with
`go run ./cmd/sdkcensus -only Foundation -family URL`, diff identities in both
directions, diff the reason histogram, and keep the vacuity guard that caught
the previous claim: check the mangler's error count for these rows goes to zero
before reading anything into an unchanged acceptance number.

## The falsifier fired positively: the four-way arm is +10, +9 real API

Added the same day. The falsifier above asks what happens when the parameter
and result lowerings land with this argument supplied. Scored with
`go run ./cmd/sdkcensus -only Foundation -family URL` in `~/tmp/wt-g3-FCF3C337`:

| arm | declarations | accepted | refused | real API |
| --- | --- | --- | --- | --- |
| baseline | 220 | 96 | 124 | 82 of 163 (50.31%) |
| dot + params + result + TypeKinds | 220 | 106 | 114 | 91 of 163 (55.83%) |

The +10 decomposes exactly and was not inferred from the total: the parameter
arm alone measured 98, gaining `init` and `hashValue.getter`, and the eight
builder methods are the remaining 8. Real API moves 9 rather than 10 because
`hashValue.getter` is boilerplate.

**All four are required.** Drop any one and the eight are refused. That is what
makes the peer session 670602E5's independent "zero delta" runs consistent with
this rather than contradicting it: the TypeKinds patch alone is inert, because
`methodBinding` returns at `:853-854` on the result gate and never reaches the
mangler at all. Reaching the mangler is a precondition for the argument to
decide anything.

### This sizes the work; it does not do the work

Three of the four arms are env-gated measurement scaffolding, not changes
anyone could ship: the parser dot gate lift, two hardcoded option spellings
admitted as parameters, and a result lift keyed on one exact type spelling.
Only the TypeKinds argument is a real fix.

So the honest reading is: **9 real-API URL rows are worth an option-enum
parameter lowering plus an owned-value method result lowering.** That is a
size, measured, replacing an estimate. It is not a claim that the rows are
reachable today.

The sample path is the unresolved part and it is not cosmetic. An unscoped
version of the parameter lift panicked the sample path on `*LocaleComponents`
-- the over-binding guard firing as designed. Owned-value construction from Go
is fallible (`lib.URLFormatStyleComponentDisplayOptionAlways()` returns
`(*T, error)`) and the sample grammar has no room for an error. A shippable
lowering needs a sample representation for an owned-value parameter, not only
an admission. Until that exists these 9 rows are sized, not reachable.

## Declared relationship

Appended 2026-09-22. The parent record poses this gate as open; a reader who
starts there has no way to reach this one, because citations point backward
only. `cmd/specfollow` inverts the declaration below into a forward link in the
parent. The relationship is `follows-up-on`, not `supersedes`: this record
answers one question the parent left open and settles nothing else about it.
The parent's own WITHDRAWN banner, dated the same day, retires the individual
claim that was wrong.

<!-- relationship:begin -->
follows-up-on: docs/specs/formatstyle-three-gates-2026-09-21.md
question: is the fifth gate a nested-type mangling gap, or a TypeKinds table the caller never supplied?
<!-- relationship:end -->
