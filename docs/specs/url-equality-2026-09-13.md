# Foundation.URL equality: borrowed resilient operands

Measured on 2026-09-13 against the MacOSX26.5 SDK, based on swiftgo b379dee.

## Bound declaration and Go surface

This slice admits exactly
`Foundation.URL.==:lhs=Foundation.URL#false:rhs=Foundation.URL#false->Swift.Bool`.
The Go entry point is `(*Handle).URLEquals(lhs, rhs *URL) (bool, error)`.
It calls Swift's equality symbol; Go pointer equality remains pointer identity.
No other operator or Equatable conformance is admitted by this change.

`swiftgen/equality.go` supplies the admission policy and independent constructor
samples. The existing resilient `shapeStruct` carries each nonoptional operand
as its owned storage address. Nil, zero, closed and foreign-handle operands are
rejected by the existing wrapper checks before the native call. Plain argument
shape already existed at b379dee; the initializer-only Optional route does not
need to infer optionality from the shared Go spelling `*URL`.

The actual route is `bindStaticMethod` to `bindFunction`, not the static getter
binder. After naming, the old verification profile required initializer
arguments to match readable integer properties. URL has no such profile.
Equality supplies two independent receiver constructor samples instead of
pretending that URL's private representation consists of integer fields.

## Compiler convention

`TestFoundationURLEquality` compiles an independent Swift caller with
`swiftc -emit-sil -O -enable-library-evolution` before executing the generated
binding. It requires this exact declaration:

```
$s10Foundation3URLV2eeoiySbAC_ACtFZ :
  $@convention(method) (@in_guaranteed URL, @in_guaranteed URL, @thin URL.Type) -> Bool
```

The operands travel as addresses in x0 and x1. The thin metatype has no runtime
argument. The call uses no self register, metadata acquisition or indirect
result buffer. Each operand is borrowed, so the call neither copies nor
destroys its payload. The wrapper retains ownership after comparison.

The plan's expected enum contrast did not reproduce for an actual census enum:
`URL.DirectoryHint.==` also takes two `@in_guaranteed` operands and a thin
metatype. An imported loadable ComparisonResult caller does take direct
operands, but that is not a witness for these resilient census enums. The
implementation still excludes enums: matching SIL is not constructor,
marshalling or semantic qualification for another nominal.

## Verification and falsification

Run the native gate and the complete mangler suite:

```
TMPDIR=$HOME/tmp go test ./swiftgen -run '^TestFoundationURLEquality$' -count=1 -v
TMPDIR=$HOME/tmp go test ./swiftmangle -count=1
```

The native gate runs both generated `TestDifferential` and
`TestEqualitySemantics`; it checks their named PASS records and rejects skips.
The direct semantic cases cover one object compared with itself, independently
constructed equal values, distinct values, and both operand orders for a
relative URL versus its absolute spelling. Ten invalid-handle calls cover
nil, zero, closed and foreign values on either side, another closed-value
call, and a closed library. Thirteen admission negatives retain boundaries
around operator spelling, optional and foreign operands, ownership, inout,
enums, other nominals/modules, throwing, frozen, generic and async shapes.

An independent Swift program first confirms that relative `b` based on
`http://a/` and absolute `http://a/b` have equal absoluteString values but are
unequal URLs. A disposable generated implementation that compares only
absoluteString must fail the semantic gate on that pair. The failure must
name the equality mismatch; a compilation failure or crash does not qualify.

Failable sample constructors compare successful values and report a nil
operand when construction fails. They never pass nil through the native
operator. The binding's nil-rejection checks are exercised separately.

## Census and integration boundary

Fresh Foundation census: 6736 declaration rows, 669 accepted, 6067 refused.
Against b379dee this is one newly accepted declaration, URL equality. The
unspellable-name refusal count changes from 116 to 115; no refusal text is
rewritten. Census admission does not count runtime execution.

```
TMPDIR=$HOME/tmp go run ./cmd/sdkcensus -only Foundation -detail "$HOME/tmp/url-equality-census.jsonl"
```

Root integration owns regenerated packages, ledger ratchets and the complete
swiftgen/SDK-census gates. This record documents the isolated source slice and
its native witnesses, not completion of those integration gates or the wider
operator roadmap.
