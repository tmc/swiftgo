# Nested-extension counterfactual, 2026-08-22

## Measurement

[PROVED] A detached counterfactual lifted the nested-extension provenance
refusal while retaining generic, conformance, finality, and downstream
receiver checks. The target refusal moved for all 866 rows:

| module | before | after | accepted gained | accepted lost |
|---|---:|---:|---:|---:|
| CryptoKit | 44 | 0 | 0 | 0 |
| Foundation | 786 | 0 | 0 | 2 |
| SwiftUI | 36 | 0 | 0 | 0 |

The complete movement is the positive control: this is not a zero produced by
missing the gate. Accepted-set yield is zero.

## Refutation

[PROVED] Foundation loses
`PersonNameComponents.hashValue.getter` and
`PersonNameComponents.init()`. Their new refusals are respectively
`"property accessor is unresolved or unsupported"` and
`"initializer is ambiguous or unsupported"`.

[READ] The broad lift misfiles nested nominal declarations such as
`PersonNameComponents.FormatStyle`, `AttributedStyle`, and `ParseStrategy` as
ordinary members of the outer `PersonNameComponents` receiver. Their
initializer and property candidates contaminate the outer receiver group,
turning previously unique selections into ambiguity.

## Decision

[PROVED] A wholesale nested-extension lift is declined: 866 refusal rows move,
zero bindings are gained, and two existing bindings are lost. Any future slice
must give a nested nominal its own receiver identity rather than adding it to
the extended outer nominal's member group.

Raw artifacts remain at:

- `~/tmp/swiftgo-r5-baseline.json`
- `~/tmp/swiftgo-r5-nested-lift-detail.json`
