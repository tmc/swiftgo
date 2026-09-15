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
