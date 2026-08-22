# Metatype-self sole-refusal measurement, 2026-08-22

This record preserves a measured deferral of metatype-self admission. It does
not refute the admission and it does not license a generator change.

## Result

Against the unmodified generator at `9a30039`, the current metatype-self
refusal population and the declarations accepted by lifting only that gate
were:

| Module | Population | Sole gains |
| --- | ---: | ---: |
| CryptoKit | 1 | 0 |
| Foundation | 84 | 6 |
| SwiftUI | 183 | 2 |
| **Total** | **268** | **8** |

The eight gains were all non-generic struct static functions. Foundation's
six were three `Locale` body members and resolved extensions of
`InflectionRule`, `Locale`, and `URL`. SwiftUI's two were one
`AccessibilitySystemRotor` body member and a resolved extension of
`SurroundingsEffect`. The counterfactual reconstructed and probed each real
static-member symbol; it did not classify a declaration as accepted merely by
changing its verdict. Protocol-scoped statics and generic signatures were not
admitted.

The complete census output is in
`metatype-self-sole-2026-08-22.json`. It records the toolchain, interface and
library paths, current accepted populations, and gained identities.

## Dependency chain

C0198C3E separately measured 866 metatype-self rows only after an upstream
getter-kind lift: 847 struct statics and 19 protocol-scoped statics. The
protocol rows require witness dispatch and are outside this admission. The
866, 268, and 8 counts are not three estimates of one population:

- 866 is the population after lifting the getter-kind gate.
- 268 is the refusal population with the current generator.
- 8 is the accepted-index delta when only metatype-self is lifted.

The 598-row difference between the first two populations is evidence of a gate
dependency: many static getters are refused first as
`not a function; only functions are bound` and therefore cannot reach the
metatype-self reason in the current run. Metatype-self is not necessarily a
small capability; its current sole set is small because another gate is in
front of it.

## Decision

Do not implement metatype-self admission from the eight-gain sole set. Defer
it while the not-a-function rung is measured and, if licensed, implemented.
After that rung lands, re-run this counterfactual before deciding whether
metatype-self is worth implementing. Retiring the rung from today's eight
would treat a dependency-limited measurement as a final yield.
