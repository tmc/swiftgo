# The NSError construction lever is closed

`swiftgen/testdata/receiver-param-shapes.json` records 330 instance extension
properties whose receiver could not be built because every initializer of their
nominal was refused at parameter lowering, and `foundationNeeds` names what
those initializers wanted. `nominal Foundation.NSError` is the entry worth
singling out: it is the one Foundation type in that map whose rows want it and
nothing else, so producing an `NSError` would close a cluster rather than one
column of a multi-argument initializer.

This spec reports what it would take. The answer is that it cannot be done from
where this generator stands, and the reason is not a shape this tree could
widen.

## The 21 rows, re-derived

`TestNSErrorConstructionLeverRows` walks the SDK itself, installs
`receiverInitTrace` on the pass that does the refusing, and keys every row on
identity — module, extended nominal, property name, declaration index — never
on a refusal string. It does not read the census pin. It finds:

    147 frameworks, 3983 refused instance extension vars,
    51850 traced initializers (17359 admitted), 330 blocked at parameter shape
    rows wanting Foundation.NSError: 21
      Foundation.CocoaError 14, Foundation.URLError 7

which agrees with the pin's 21 and reaches it by a second route. All 21 are
also rows with an initializer whose *every* refused parameter is an `NSError`,
so the clustering claim holds: these rows are not waiting on a second argument.

The nominals are the two Swift structs that wrap an `NSError`:

    public struct CocoaError : Foundation._BridgedStoredNSError {
      public let _nsError: Foundation.NSError
      public init(_nsError error: Foundation.NSError)
    }

`URLError`, `POSIXError` and `MachError` are declared the same way. The 14 and
the 7 are properties like `CocoaError.url`, `CocoaError.underlyingErrors` and
`URLError.failingURL` — the whole useful surface of both error types.

## NSError is not declared in any swiftinterface

Every receiver this generator builds is built by calling an initializer it read
out of a `.swiftinterface`. `NSError` is an Objective-C class. The Foundation
overlay *extends* it — `extension Foundation.NSError : Swift.Error` — and 18
declarations across the SDK take a parameter spelled `NSError`, but no textual
interface declares the nominal or any initializer of it.
`NSError(domain:code:userInfo:)` exists only in the Objective-C header.

`TestNSErrorIsNotDeclaredInAnySwiftinterface` measures this over all 147
framework interfaces, 50780 declarations:

    declarations OF the NSError nominal: 0
    initializers of NSError: 0
    positive control CocoaError: 1 nominal declaration, 1 initializer

The control is the point. A scan that matched nothing would prove the negative
for free, so the same predicate is pointed at `CocoaError` — the Swift struct
in the same file, whose initializer is the one taking the `NSError` — and must
find it.

This is the same wall `docs/specs` already records for clang nominals from the
other side. `$sSo8NSErrorC` demangles to `__C.NSError`: the class mangles in
the clang module, and `__C.` is spelled in no SDK swiftinterface. The earlier
finding concluded the blocker there was lowering rather than mangling. For
`NSError` it is neither — there is no declaration to lower or to mangle.

## A value would not have been enough either

Even granting a source of `NSError` values, the parameter itself is refused
twice over. Across the 756 `NSError` parameter observations on those 21 rows,
the wider top-level parameter path — which lowers far more than the receiver
path — refuses all 756, and classifies none of them as a resilient struct.
This is why `NSError` appears in the census's `foundationNeeds` but in neither
`wideUnlockTypes` nor `argConstructibility`: it is not in the band those
counterfactuals measure. Admitting the shape and producing the value are two
separate missing pieces, and the lever needs both.

## Module scope is not the cause, and the refusal names no mechanism

`docs/specs`'s cross-module band found that `Foundation.URL` and `Foundation.Data`
appear as blocking parameters because `paramShapeOf` refuses a nominal defined
outside the module being generated: from RealityFoundation's run the URL
receiver this tree builds does not exist. That explanation does not apply here.
The 21 rows are Foundation rows wanting `Foundation.NSError` from Foundation's
own run, and the finding above says why more sharply than module scope can:
there is no declaration in any module.

`TestNSErrorRefusalIsDerivedNotDefaulted` asks what actually produced the
refusal, because this campaign's largest refusal — 576 rows — turned out to be
a classifier default naming a mechanism that refused nothing. Probing
Foundation's own generator, modulo the spelling each message interpolates:

    Foundation.CocoaError    wide="lowered: struct"                        receiver="parameter type nominal <T>"
    Foundation.URL           wide="lowered: struct"                        receiver="parameter type nominal <T>"
    Foundation.NSError       wide="type \"<T>\" has no measured Go lowering"  receiver="parameter type nominal <T>"
    Foundation.NoSuchTypeZZ  wide="type \"<T>\" has no measured Go lowering"  receiver="parameter type nominal <T>"
    Swift.Int                wide="lowered: scalar"                        receiver="lowered"

Two things follow.

The wide path's refusal is **derived but not diagnostic**. It is sensitive to
declaredness — a declared struct in the same module draws "lowered: struct" —
and to nothing finer: `NSError` draws the identical fall-through as a spelling
of a type that does not exist. That is a true answer rather than a false
default, which is the 576-row failure's shape, but it names no mechanism. The
only thing it can be cited for is "undeclared", which is what was measured
directly above.

The receiver path's refusal **examined nothing at all**. `receiverParamType` is
a closed table of scalar spellings plus `String`; it consults no declaration.
It refuses `Foundation.URL` — a type this tree builds a receiver for and can
construct from a path — with the same answer it gives `NSError`. Comparing the
raw strings makes these two look different, because each message interpolates
its own type name; the first reading of this probe made exactly that mistake.

## Does the 21 survive as a lever in any form? No

It does not, and this is stronger than the declaration finding.

Producing an `NSError` was never sufficient. The parameter would still be
refused, because the receiver parameter path admits scalars and `String` and
refuses every nominal — including nominals it can construct. `Foundation.URL`
is the proof: the tree builds a URL receiver, and an initializer taking a
`Foundation.URL` parameter is refused on the receiver path just the same.

So the 21 rows need two independent things that do not exist: a nominal
parameter lowering on the receiver path, and a source of `NSError` values. The
first is the band the cross-module work and the resilient-struct counterfactual
measure, and `NSError` is excluded from both — no receiver is built for it
anywhere, because no declaration of it exists to build one from. The second has
no path at all short of Objective-C runtime construction.

## Verdict

Closed, and closed twice over. 21 rows, correctly counted and correctly
clustered, and unreachable: the type has no declaration and no initializer in
this generator's input, and the parameter has no lowering on the receiver path
even for nominals this tree can construct. Nothing short of a nominal parameter
lowering PLUS Objective-C runtime construction moves these rows, and the second
is a different project from reading Swift textual interfaces.

## What these numbers have not passed through

21 is a count of rows blocked at parameter shape. It is not a count of rows
that would bind. It accounts for none of the mangling module, the symbol probe,
`initResult`, constructor naming, or each property's own binding. A reach at
one step is not a binding, and this campaign has confused the two before.

## Calibration

Both tests were broken deliberately in an isolated copy and each arm observed
red:

  - the negative assertion, pointed at `CocoaError`: reports the nominal and
    initializer it finds and fails;
  - the positive control, pointed at a name that does not exist: fails with
    "its finding nothing for NSError says nothing";
  - the row count and the single-argument claim, retargeted at
    `Foundation.Locale`: 28 rows, 0 of them single-argument — which is the
    `Date.FormatStyle` shape the lever was chosen against;
  - the vacuity guard, retargeted at a spelling no parameter has: fails rather
    than passing on an empty walk;
  - the wide-path and resilient-struct arms, retargeted at
    `CreateML.MLCheckpoint`: 4590 parameters, all lowered by the wide path and
    all classified as resilient structs, and both arms fail;
  - the derivedness arm, pointed at two undeclared spellings, and the
    same-as-nonexistent arm, pointed at a declared struct: both fail;
  - the receiver-table arm, pointed at a scalar, fails;
  - the probe's vacuity control, with the scalar dropped from the probe: fails
    rather than passing on a generator that lowers nothing.

One arm did NOT fire when it should have and was rewritten: the first version
compared the two paths' raw reason strings, which interpolate the type's own
name, so `NSError` and a nonexistent spelling read as different answers when
they are the same answer. It now normalises the spelling out before comparing.
