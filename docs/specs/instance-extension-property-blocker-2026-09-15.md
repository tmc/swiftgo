# The instance extension property blocker is receiver construction, not mangling

At SDK 26.5 the largest single refusal in the SDK-wide census is
`unmeasured: property; no accessor symbol is mangled or called`, carried by 543
non-static extension vars. The sentence is wrong about both halves of what it
says, and the campaign has been sizing a mangling fix that has no rows.

`TestInstanceExtensionPropertyBlocker` in package swiftgen re-derives
everything below on every run and compares it against
`swiftgen/testdata/extension-property-blocker.json`. Nothing here is quoted
from prose.

## Where the sentence comes from

`swiftinterface.Classify` writes it for *every* non-static var in the SDK
before a nominal, a module or a type has been looked at:

```go
if d.Kind == KindVar {
        if !d.IsStatic {
                d.Verdict = VerdictUnmeasured
                d.Reason = "unmeasured: property; no accessor symbol is mangled or called"
                return
        }
        ...
}
```

That is the source as it stood when this was measured. It no longer stands;
see the second update below.

`Generator.Generate` then reports that verdict, through `verdictReason`, for
any such declaration no receiver accepted — discarding whatever reason the
receiver path actually gave. So the string is a default, not a finding, and it
describes none of the 543.

## What actually refuses them

Bucketed by the first step that refused each declaration:

| rows | step |
| ---: | --- |
| 159 | no receiver group for the nominal |
| 111 | receiver group has no bindable initializer |
| 159 | every initializer of the receiver group refused |
| 2 | receiver group's metadata accessor does not resolve |
| 17 | receiver built; only a get-only description or debugDescription String getter is measured on a local extension |
| 35 | receiver built; the accessor mangler carries one module |
| 60 | receiver built; unsupported property type |

431 of 543 — four fifths — never reach `Generator.propertyBindingRefusal` at
all. A member written in an extension joins a receiver group and never creates
one (`Generator.receiverBindings`, pass two), and a group is built from the
nominal's own body members. A nominal with no admitted body member has no
group; a group whose initializers do not bind builds no receiver. The property
is refused with the receiver, and the property's own shape is never consulted.

This is also the answer to the description/debugDescription split that looked
like a contradiction. `Foundation.ext:PersonNameComponents.description` and
`Foundation.ext:Calendar.debugDescription` are the same declaration shape —
instance, get-only, `Swift.String`, resolved local extension — and they differ
only in that a receiver is built for `PersonNameComponents` and not for
`Calendar`. Staticness discriminates nothing here. (`Calendar` no longer
carries the blanket string: its parent is an emitted owned value, so it now
carries the reason [Generator.ownedValueRefusal] gives. See
docs/specs/receiver-construction-root-causes-2026-09-15.md.)

## The symbols exist

For each of the 543 the test mangles the direct getter under each nominal kind
— the interface does not say which the extended type is, and the letter is in
the symbol — and resolves it against the framework image:

| rows | result |
| ---: | --- |
| 369 | getter mangled and resolves |
| 113 | getter mangled, resolves under no nominal kind |
| 61 | getter not mangled under any nominal kind |

The mangler already names a symbol that `dlsym` answers for 369 of the
declarations the census says no symbol is mangled for. The probe is
name-sensitive: appending `Zq` to the property name takes the resolving count
from 369 to 0, which the test asserts.

The 113 that mangle but do not resolve are the ceiling on any future mangling
work, not 482 and not 369; they are the rows where the accessor is inlined,
witness-only, or under a nominal spelling this does not reconstruct. The 61
that do not mangle are refused by type encoding, upstream of the symbol.

## What is reachable

Only the 17 rows in the fifth bucket are blocked by the extension arm's own
shape gate with a receiver already in hand. Of those, four are get-only, and
of those four, three have a getter that resolves:

- `CoreML.ext:MLTensor.rank.getter` — `Swift.Int`
- `CoreML.ext:MLTensor.scalarCount.getter` — `Swift.Int`
- `CoreML.ext:MLTensor.isScalar.getter` — `Swift.Bool`

`SwiftUICore.ext:EnvironmentValues.accessibilityReduceHighlightingEffects.getter`
is the fourth get-only row and its getter resolves under no nominal kind.

Foundation contributes **zero** rows to this slice: all 71 of its blanket rows
are receiver-blocked or type-blocked. A Foundation-first, get-only widening of
the extension arm has no target.

## Consequences for the campaign

1. Do not spend a lane on accessor mangling for this population. The mangler
   is not the blocker for any of the 543.
2. The lever with rows behind it is receiver construction — 431 rows, held by
   initializer binding and by the rule that an extension never forms a group.
3. `unmeasured: property; no accessor symbol is mangled or called` should be
   re-worded or replaced by the reason the receiver path gave. As long as it
   reads as a finding, it will be sized as one again. That change belongs with
   whoever owns `swiftinterface.Classify` and
   `cmd/sdkcensus/classify.go`'s `acceptedDeclarations` pin; it moves no
   accepted count but it does move every refusal string a consumer matches on.

## Update

The counts above were re-derived after
docs/specs/receiver-construction-root-causes-2026-09-15.md found that seven of
the declarations counted here were not refused at all — their getters were
already emitted and differentially verified, and the refusal ledger's
reconciliation pass matched only one of the two blanket strings. That spec
decomposes the remaining 431 by cause.

## Update: the label was replaced, the rows did not move

The recommendation in point 3 landed.

`swiftinterface.Classify` now records `swiftinterface.UnmeasuredPropertyDefault`
for a non-static var, which says that it is the classifier's default and that
no blocker was derived, and names no mechanism at all.
`swiftgen.Generator.derivedPropertyRefusal` reports the reason the generator's
own path derived, and `Generator.nameDerivedPropertyRefusals` replaces the
default with it. Measured on the same walk, the census carries the default on
zero declarations, and the 543 rows below are the same 543 rows: the buckets,
roots and symbol counts pinned in
`swiftgen/testdata/extension-property-blocker.json` did not move, which is what
selecting the population by the derived reason rather than by the blanket
string re-established. `acceptedDeclarations` did not move either.

What they now carry, in the same order as the bucket table:

| rows | reason |
| ---: | --- |
| 431 | `member of extension X; no receiver wrapper is built for that type` |
| 35 | `property of an extension; the accessor mangler carries one module` |
| 17 | `property of a local extension; only a get-only description or debugDescription String getter is measured on one` |
| 60 | `unsupported property type T` |

Twenty more declarations elsewhere in the census carried the default and were
not in this population: module-level vars, where
`swiftgen.Generator.bindFunction` discards its own answer the same way, testing
the verdict before it reaches its `KindVar` arm. They now carry that arm's
reason, `property is not callable as a top-level function`.

The wording of the default is held by `TestPropertyDefaultAssertsNoMechanism`,
which classifies a matrix of non-static vars that disagree about every fact a
property reason could be about and requires any answer two of them share —
which is what makes it a default — to name no mechanism. Restoring the old
sentence reddens it on six words.

## Where the old sentence survives, and why that is correct

Two committed generated packages were regenerated with the label change:
`internal/cryptokit` and `example/localefacts/internal/foundation`. A third,
`internal/coreaidelegates`, still prints the old sentence in its
`internal/coreaidelegates/conformance.json` and in a comment of
`internal/coreaidelegates/coreaidelegates.gen.go`, and that is
not an oversight. `swiftgen.TestCommittedOutputIsCurrent` classes it a pinned
foreign-host package: its input `.swiftinterface` is absent from this host's
SDK, so the drift gate records an abstention for it against
`foreignDriftPackages` instead of regenerating it. Rewriting those bytes by
hand would assert a generator output no host here can reproduce. The file
will carry the new reason the first time it is regenerated on a host that has
the CoreAI interface.

The dated records under `docs/specs/`, including the payloads in
`docs/specs/evidence-2026-08-25/`, also still quote the old sentence. They are
evidence of what the tool printed on the day they were written, and
`cmd/speclint` treats that directory as the durable twin of the evidence. They
are not updated.
