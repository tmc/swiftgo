# Initializer kind sole counterfactual, 2026-08-22

This record measures the initializer half of the refusal
`not a function; only functions are bound` against `f079fb3`. It licenses no
admission change.

## Prediction

Before the counterfactual ran, the parsed declarations established a zero
sole-gain prediction. Every targeted initializer had no resolved receiver and
none had `VerdictDirect`. Lifting the kind check alone must therefore reach the
existing verdict check and refuse every row by its named secondary blocker.

## Measurement

The baseline was generated normally. The counterfactual selected only refused
`KindInit` declarations carrying the exact reason above, changed only their
kind to `KindFunc`, regenerated the complete declaration set, and diffed
accepted indices and symbols.

| Module | Declarations | Accepted | Refused | Target initializers | Sole gains | Lost | Changed symbols |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| CryptoKit | 522 | 59 | 463 | 35 | 0 | 0 | 0 |
| Foundation | 6,784 | 235 | 6,549 | 456 | 0 | 0 | 0 |
| SwiftUI | 5,495 | 343 | 5,152 | 600 | 0 | 0 | 0 |
| **Total** | **12,801** | **637** | **12,164** | **1,091** | **0** | **0** | **0** |

Every target moved off the original reason. The next-blocker conservation is:

| Module | Named secondary blocker | Rows |
| --- | --- | ---: |
| CryptoKit | Nested extension | 30 |
| CryptoKit | Extension has conformance | 4 |
| CryptoKit | Enclosing scope unread | 1 |
| Foundation | Nested extension | 163 |
| Foundation | Extension has conformance | 107 |
| Foundation | Foreign extension target | 52 |
| Foundation | Scope unread: emitted into client | 49 |
| Foundation | Extension target missing or ambiguous | 36 |
| Foundation | Scope unread: unsupported shape | 27 |
| Foundation | Scope unread: inlinable | 14 |
| Foundation | Extension has where clause | 4 |
| Foundation | Extension target is not public | 4 |
| SwiftUI | Scope unread: emitted into client | 243 |
| SwiftUI | Extension has conformance | 114 |
| SwiftUI | Extension has where clause | 102 |
| SwiftUI | Extension target missing or ambiguous | 68 |
| SwiftUI | Scope unread: unsupported shape | 38 |
| SwiftUI | Foreign extension target | 20 |
| SwiftUI | Scope unread: actor isolated | 8 |
| SwiftUI | Scope unread: inlinable | 5 |
| SwiftUI | Nested extension | 2 |

The rows sum exactly to 35, 456, and 600. There is no same-reason residue.

## Controls

The counterfactual had a non-vacuous population in every module. A synthetic
direct declaration returning `Swift.Int` was refused while marked `KindInit`
and accepted after the same kind lift. A second synthetic declaration retained
an unsupported-shape verdict and stayed refused after the lift. These controls
prove both movement and isolation; the measured zero is not a counter stuck at
zero.

Each framework probe also required a known export before generation and a
fabricated symbol to remain unresolved. The positive controls were
`SymmetricKey.bitCount`, `URL.init(fileURLWithPath:)`, and
`HorizontalAlignment.center` for CryptoKit, Foundation, and SwiftUI
respectively.

Commands:

```text
go test -count=1 -timeout 90m ./swiftgen \
  -run 'TestInitializer(Census|KindCounterfactualMoves)$' -v
```

The per-declaration scratch artifact is
`~/tmp/swiftgo-initializer-census-f079fb3.json`.

## Decision

The standalone initializer-kind lift is declined: 1,091 real rows move to
named secondary blockers and zero become bindings. This does not say that
initializers have no yield. It says they are a dependency channel, principally
behind extension provenance and linkage/generic gates, and must be admitted as
part of a narrower compound slice whose receiver identity, initializer symbol,
parameter lowering, and call result are all verified.

The earlier 1,183 initializer population in the getter record was measured at
`ae2c3ed`. The 1,091 here is the current-tree population at `f079fb3`, after
Plan 013 and the K5/K6 nested receiver admissions; the two denominators are not
interchangeable.

---

## Correction after deep nested receiver parsing — 2026-08-22

K7 corrected receiver paths such as
`P256.Signing.PrivateKey` that the parser had collapsed to the outer extension
target `P256`. This changes the population seen through the initializer-kind
gate without changing the result of its counterfactual.

| Module | Target initializers at `f079fb3` | Target initializers after K7 parsing | Sole gains | Lost | Changed symbols |
| --- | ---: | ---: | ---: | ---: | ---: |
| CryptoKit | 35 | 7 | 0 | 0 | 0 |
| Foundation | 456 | 448 | 0 | 0 | 0 |
| SwiftUI | 600 | 600 | 0 | 0 | 0 |
| **Total** | **1,091** | **1,055** | **0** | **0** | **0** |

The 36-row subtraction is element-wise, not inferred from the new totals:
28 CryptoKit and 8 Foundation initializers now carry their complete nested
receiver identity and reach a more specific downstream refusal before this
counterfactual selects its population. The corresponding `nested extension`
secondary-blocker counts move from 30 to 2 and from 163 to 155. Every other
secondary-blocker count is unchanged; SwiftUI moves no row.

The standing command above now runs the committed harness with these corrected
populations. The original table remains the measurement at `f079fb3`; it is
not comparable to the post-K7 table without this parser dependency.
