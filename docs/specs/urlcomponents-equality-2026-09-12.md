# URLComponents equality

This slice admits only `Foundation.URLComponents.==:lhs=Foundation.URLComponents#false:rhs=Foundation.URLComponents#false->Swift.Bool`. It adds one core-family declaration and no supporting-type declarations. Existing URL equality remains admitted. Other operators, nominal types, optional operands, foreign modules, consumed/inout arguments, async/throwing operations, frozen/generic parents, and non-Bool results remain outside this policy.

The native Swift compiler emits `$s10Foundation13URLComponentsV2eeoiySbAC_ACtFZ` with `(@in_guaranteed URLComponents, @in_guaranteed URLComponents, @thin URLComponents.Type) -> Bool`. An optimized Swift wrapper tail-branches to that symbol without argument adjustment. The generated plan therefore passes two borrowed resilient-value addresses in x0/x1 and returns Bool in x0. There is no physical metatype argument, indirect result, or new storage representation.

The existing generated static shape owns neither operand. The exported operation is `Handle.URLComponentsEquals`; both operands must belong to that handle and remain open. Nil, zero, closed, and foreign values fail before the native call. The generated fixture includes a runnable example.

`TestFoundationURLComponentsEquality` compiles a native SIL probe, checks the exact convention, and executes native comparisons. Equal values compare true; changed paths compare false. Percent-encoded versus decoded path/query spellings, percent-escape letter case, absent versus empty query, and absent versus empty fragment compare false on the qualified SDK. These are measured Foundation semantics, not a normalization implemented by Go.

The generated package runs the native differential plus explicit semantic cases. Each operand pair is compared 256 times; the right operand remains readable after closing the left. A warmed autorelease-pool loop measures live malloc blocks around 256 borrowed comparisons, and both operands remain readable afterward. Both operand positions reject nil, zero, closed and foreign handles; a closed library fails. Sixteen structural refusal controls check the exact admission boundary.

Three generated-code mutants return constant true, return constant false, or normalize `%62` to `b` before comparing strings. Each must fail a named semantic assertion, not merely fail to compile. The earlier normalized-spelling mutant initially duplicated the generated strings import; that failed build was rejected as evidence and corrected before final qualification.

Evidence is retained under `/Users/tmc/tmp/urlcomponents-equality-evidence`: `probe.swift`, `probe.sil`, <code>probe&#46;s</code>, and `qualified.log`. The targeted gate also reruns existing `TestFoundationURLEquality`. Shared generated artifacts, census ratchets and publication are owned by the coordinator and are not changed here.

Integration also exercises the default zero-argument constructor. The first full Foundation generation exposed a stray comma in equality sample arguments; empty argument lists are now emitted without a separator, and the default generated native differential runs alongside the selected failable String fixture.
