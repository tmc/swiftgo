# Two of the four omitting sites were the same bug, and worth 28 rows

2026-09-21, session FCF3C337. Every number here was derived on this host on the
day it was written.

`docs/specs/formatstyle-mangler-typekinds-2026-09-21.md` fixed `TypeKinds` on
the `swiftmangle.Func` literal in `methodBinding` and named four other call
sites that also omit it -- `asyncmember.go:63`, `bind.go:516`,
`hasher.go:103`, `objcselector.go:142` -- as a population, explicitly not
vouched for. This record turns that population into a per-entry verdict.

## The population was not four, and the reason is a derivation

The resemblance was never the argument. `methodBinding` DISPATCHES to two of
them by returning their result:

    bind_receiver.go:834   return g.hashIntoMethodBinding(d, gr, typeName, goName)
    bind_receiver.go:870   return g.asyncMethodBinding(d, gr, typeName, goName, ...)

Same `typeName`, same `*receiverGroup`, and both returns are taken BEFORE the
literal that was fixed is reached. So they are not siblings of the fixed call;
they are two early exits out of it. Whatever nested receiver `methodBinding`
can see, those two see as well. That is a derivation from the call graph, not
an inference from shape.

The other two are exempt, per entry and for different reasons:

- `bind.go:516` passes no `Nominal` at all -- a top-level existential
  producer. `manglingTypeKinds` splits `nominal` on `.` to add each enclosing
  prefix, so on an empty nominal that half of the helper is a no-op by
  construction, not by policy.
- `objcselector.go:142` passes `Nominal: class, NominalKind: swiftmangle.Class`.
  An Objective-C class is never nested.

Both retain exposure to the helper's OTHER half -- kinds for PARAMETER and
RESULT spellings, which `typeKinds(spellings)` supplies. That is a different
mechanism and no run here has shown it to lose a row. It is named as open, not
cleared, and deliberately not fixed on a guess.

## The fix is not inert, unlike the one it follows

The `methodBinding` fix was measured inert at HEAD: three gates refuse the
URL.FormatStyle rows before the mangler is reached. The `hash(into:)` site is
not behind those gates, and lifting it binds rows immediately.

Measured by dumping every accepted receiver METHOD symbol across all 147
framework interfaces in the SDK -- `module, type, goName, symbol`, sorted --
with and without the two added arguments, and diffing:

| arm | receiver method rows |
| --- | --- |
| without | 146 |
| with | 174 |

The diff is **pure append**: 28 added lines, no changed line and no removed
line. So the 146 that already bound kept their exact mangled symbols. That
check is the one that matters here and it is not the acceptance count: `s.kinds`
(`swiftmangle/symbol.go:1066-1069`) is consulted BEFORE `foreignNominals`, so a
new kinds entry could in principle rewrite a symbol on an already-accepted row,
and a status delta cannot see that. A byte diff can.

All 28 are `hash(into:)` on a NESTED type, across 9 frameworks:

    15 Foundation, 3 CoreGraphics, 2 Speech, 2 RealityFoundation,
     2 MatterSupport, 1 SwiftData, 1 StoreKit, 1 PhotosUI, 1 CoreVideo

for example `Foundation.Locale.Collation`, `Foundation.URL.Template.VariableName`,
`StoreKit.Product.SubscriptionPeriod`,
`RealityFoundation.ParticleEmitterComponent.ParticleEmitter.ImageSequence`.

They are Probe-validated by construction rather than by assertion: the call is
guarded by `if err != nil || g.Probe(symbol) != nil`, so each of the 28 symbols
resolved against the live framework image before it was emitted. Previously the
`err != nil` arm of that same guard is what silently dropped them -- the
refusal was real and was never reported, because a guard that returns
`false` names nothing.

The async site gained **zero**. That is a measurement, not an omission: the fix
is correct there for the same derived reason, and the SDK currently presents no
nested async receiver that clears the earlier gates. It is inert like the
`methodBinding` fix and is landed on the same grounds.

## What it does NOT buy

`TestURLFamilyCensus` moves 96 -> 97 accepted, 124 -> 123 refused, and the one
gained identity is named:
`Foundation.URL.Template.VariableName.hash:into=Swift.Hasher#true`.

Real API stays at **82 of 163**. `hash(into:)` is conformance boilerplate, so
the headline URL number does not move and this is not progress on the URL
real-API slice. `swiftgen/testdata/url-family.json` was re-pinned from the
record the test itself emits, and re-running produced a pass rather than a
second failure layer -- checked, because CLAUDE.md records that repinning an
aborting gate has three times exposed another red underneath.

## The tooth

`TestReceiverPathSuppliesTypeKinds`
(`swiftgen/receiverpath_typekinds_test.go`) parses the three files with
`go/ast` and fails if any `swiftmangle.Func` literal in `methodBinding`,
`hashIntoMethodBinding` or `asyncMethodBinding` omits `TypeKinds`. It is a
shape test because a behavioural one cannot reach the `methodBinding` case
while three gates refuse it first.

Calibrated red five ways, each checked to redden ONLY its own subtest:

1. remove `TypeKinds` from `bind_receiver.go` -> methodBinding reds, other two pass
2. remove it from `hasher.go` -> hashIntoMethodBinding reds alone
3. remove it from `asyncmember.go` -> asyncMethodBinding reds alone
4. rename `hashIntoMethodBinding` (and its caller, so the package still
   builds) -> "cannot guard what it cannot find"
5. spell the literal's type through an alias so it is no longer syntactically
   `swiftmangle.Func` -> "no swiftmangle.Func literal found"

4 and 5 are the vacuity guards. The first attempt at 4 renamed only the
declaration, so the package did not build and the test never ran -- which
printed nothing and could have been read as a pass. Redone with the caller
renamed too.

## The falsifier

If a framework's `hash(into:)` on a nested type is bound here and the symbol
does not resolve at run time, the Probe guard is not doing what this record
says it is. And if any of the 146 pre-existing rows changes its symbol under a
later edit to `manglingTypeKinds`, the append-only property above is broken;
re-run the dump and diff, do not read the acceptance count.
