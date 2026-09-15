# The literal default argument gap

Measured 2026-09-15 against macOS SDK 26.5, on the 147 arm64e framework
swiftinterfaces under `$(xcrun --show-sdk-path)/System/Library/Frameworks`.
The gate is `swiftgen/literaldefault_census_darwin_test.go:145` and the
numbers are pinned in `swiftgen/testdata/literal-default-census.json`.

## The defect

`defaultArgumentRefusal` at `swiftgen/defaultargument.go:132` builds one
sentence per defaulted parameter. The sentence has two halves. The second
half, the local variable `reachable`, varies by `defaultKind`: it is
overridden for `defaultUnknown` and for `defaultStaticMember` and left at its
initial value for everything else. The FIRST half does not vary at all. It is
in the shared `fmt.Sprintf` and it says the default-argument generator is a
local symbol that dlsym does not resolve, so there is nothing in a shipped
framework to call.

For a `defaultLiteral` — `swiftgen/defaultargument.go:80`, "a literal the
caller can write without calling" anything — that half names a mechanism that
did not decide the case. Nothing has to resolve to pass `60.0`. The caller
writes `60.0`. The varying half is wrong for a literal too: it says the
re-emitted generator body forwards to one exported symbol, and a literal's
forwards to nothing.

This is the same shape as the campaign's largest refusal: a reason naming a
blocker with no bearing on the row it is attached to.

`TestLiteralDefaultRefusalIsKindIndependent` at
`swiftgen/literaldefault_census_darwin_test.go:303` proves the first half is
kind-independent without pinning any of its wording. It splits each of the
four kinds' sentences at the last `"; "`, substitutes back the two inputs that
legitimately vary — the expression text and the kind name — and requires the
four heads to be equal. A rewording moves all four together and the test stays
green; a fix for literals alone reddens it. Verified by mutation: emitting a
separate sentence for `defaultLiteral` in the production function turned it
red.

## What it costs, and what it does not

Nothing that this tree emits reads `swiftinterface.Param.Default` at
`swiftinterface/swiftinterface.go:197`. Its only readers are `classifyDefault`
at `swiftgen/defaultargument.go:99` and `defaultArgumentRefusal`, and every
caller of those two is a test.
`TestLiteralDefaultHasNoProductionReader` at
`swiftgen/literaldefault_census_darwin_test.go:371` holds that fact, scanning
every non-test Go file `go list` reports.

So the defect refuses no binding, and emitting literal defaults would bind no
declaration that is not bound today. It purely changes the SHAPE of calls that
already work: Swift permits `URLRequest(url: u)` and the generated Go requires
all three arguments. Any number below is a count of call shapes, not of
reachable declarations.

## The size

Keyed on declaration identity — module, kind, enclosing type, name, labelled
parameter types — and never on a refusal string.

| | count |
|---|---|
| distinct declarations with >= 1 defaulted parameter | 3949 |
| every defaulted parameter a literal | 1823 |
| at least one literal and at least one other kind | 1067 |
| no literal | 1059 |

Defaulted PARAMETERS, which is the denominator those buckets are cut from:
5528 literal, 1760 static member, 456 call, 506 unknown.

Foundation, the module parity is measured against: 119 all-literal, 72 mixed,
190 no-literal.

## The URL family

30 Foundation declarations in the URL family carry a default. 23 carry at
least one literal; the other 7 are all `directoryHint: .inferFromPath`, a
static member, which a literal lever cannot touch at all.

Of the 23, the verdict this tree reaches for the declaration bounds what a
wrapper could attach to — a wrapper is Go code over a binding, so a
declaration that is not bound gains nothing. Read with a zero handle, so it is
an upper bound:

- `direct`, all-literal: `URL.init(for:in:appropriateFor:create:)`,
  `URL.init(resolvingAliasFileAt:options:)`,
  `URL.bookmarkData(options:includingResourceValuesForKeys:relativeTo:)`,
  `URL.path(percentEncoded:)`
- `direct`, mixed: `URL.init(filePath:directoryHint:relativeTo:)`,
  `URLRequest.init(url:cachePolicy:timeoutInterval:)`
- `failable-initializer`: `URL.init(dataRepresentation:relativeTo:isAbsolute:)`,
  `URL.init(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)`
- `async` (9): the `URLSession` `data`/`download`/`upload`/`bytes` family
- `unmeasured` (5): `URL.fragment/host/password/query/user(percentEncoded:)`
- `unsupported-shape` (1): `URLCache.init(memoryCapacity:diskCapacity:directory:)`

The case that prompted this, `URLRequest.init(url:cachePolicy:timeoutInterval:)`,
is MIXED, and that is the limit of the lever. `timeoutInterval = 60.0` is a
literal; `cachePolicy = .useProtocolCachePolicy` is a static member. Emitting
only the literal default yields `URLRequest(url:cachePolicy:)`, not the
published `URLRequest(url:)`. Reaching the published spelling for this
initializer needs the static-member route as well, which is a separate
question with a separate blocker — `swiftgen/defaultargument.go:132` records
it: a leading dot elides the type, and a static property's getter and an enum
case's descriptor are different symbols.

Across Foundation the same split holds: 4 of the 8 `direct` URL-family rows
with a literal are purely literal, and no purely-literal `direct` row is an
initializer of `URLRequest`.

## Known limits of the number

- The population is the 147 arm64e macOS framework interfaces. Private
  frameworks, other architectures and non-framework modules are outside it.
- `classifyDefault` calls `0...1` a literal, because it starts with a digit.
  14 defaulted parameters spell a range that way. They are counted as literal
  above and a Go wrapper could not write them as one.
- Declaration identity collapses 3 pairs that differ only in whether the
  enclosing type is module-qualified. The effect on the totals is 3 rows.
- Verdicts are read with a zero handle. No symbol probe has had a say, so
  `direct` is a ceiling and not a binding.
