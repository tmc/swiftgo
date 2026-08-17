# E1: extension members and the mangling module

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on a named host; `[READ]`; `[INFERRED]`.

Host DEV: macOS 26.6.1, Swift 6.3.3, arm64, no CoreAI. Landed as `cbf9863`
(parse), `8386fd0` (mangle), `74ddfee` (bind), each verified to build alone.

## What landed

`[PROVED]` Both release commands pass on the tree shipped:

    go test -count=1 ./...                                      exit 0
    go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
                                          ok ... 1170.420s      exit 0

The mangling module is now an explicit input rather than the module the
interface was parsed as. The rule implemented:

> An extension member carries an extension-context component **iff** the
> extension's mangling module differs from the extended type's module, **or**
> the extended type is a protocol. `@_originallyDefinedIn` changes the former.

`[PROVED]` `TestManglingModuleAgainstCompiler` gates all four concrete-type
cases and three protocol cases against the compiler, asserting predicted
*presence* as well as predicted absence. That direction matters: a
negative-only gate passes on a mangler that never emits a marker at all, and
would have admitted this document's own withdrawn rule.

`[PROVED]` `TestMangleCoreAILoadFunction` reproduces two real shipped symbols
byte for byte, including their word substitutions:

    $s13CoreAIRuntime7AIModelV12loadFunction5namedAA09InferenceE0VSgSS_tKF
    $s13CoreAIRuntime7AIModelV17loadFunctionState5namedAA09InferenceeF0VSgSS_tKF

## Ledger

`[PROVED]` total 542 → 558, accepted 207 → 220, refused 335 → 338. **No
identity removed**; the 16 additions are the new fixture declarations. Two
verdict flips, both `G1mHolder`, refused → accepted.

## Mutation teeth

`[PROVED]` Seven teeth, all RED, each with a null control first and the live
tree verified untouched afterward. One was re-run independently rather than
accepted from its own report — `manglingOverride` stubbed to return no
override, the exact "mangling module taken from the parsed file" defect:

    --- FAIL: TestE1OverrideOnNonExtensionSubjects
        E1xMovedStruct:  mangling module = "swiftfixture", want E1xMoved
        v / init / e1xMovedTwice / e1xMovedFree: same

Struct, stored property, initializer, method and a free function — the
non-extension coverage `8737DC77` argued for, which a gate confined to the
extension path would have missed on ~944 of the SDK's 2,160 blocks.

## What did NOT land

`[PROVED]` **Five extension members bind; ten remain refused.** The survivors
are the pre-existing `T1cxBox` and `Swiftwitness*` rows, blocked by generic
receivers and conformance parents — different defects, outside this slice. E1
did not unblock them and no claim is made that it did.

`[PROVED]` **The CoreAI gate covers 2 of the 7 known `loadFunction` symbols.**
The five omitted are the long overloads where `IntermediateLogger` spells `J0`,
`K0`, `L0`, `M0` — the substitution index is a function of everything preceding
it in that specific symbol, so these are the ones a concatenating mangler gets
wrong. `[READ]` `8737DC77` predicted exactly this partial-credit boundary
before the stage ran. The oracle arrived while Mangle was already executing;
closing this is the first task of the next slice.

`[PROVED]` **`T1cxBox count = 0, want 3` is not shown resolved.** The survey
made it the leading candidate for the dotted-spelling bug and the parser fix
landed, but the three `T1cxBox` extension rows are still refused, so the
hypothesis is neither confirmed nor refuted here. It remains open.

`[INFERRED]` **No CoreAI declaration has been bound end to end.** E1 mangles
CoreAI symbols correctly in a unit test against strings read from the tbd. It
has not parsed a CoreAI interface, and no CoreAI function has been called.

## Changed expectations

None. Sixteen ledger additions, two verdict flips within existing identities,
zero removals.

## Withdrawn claims

1. "`@_originallyDefinedIn` removes the extension-context component" — true of
   CoreAI, false generally; see `6cabbbb`. Would have emitted a nonexistent
   symbol for 26,830 SwiftUICore entry points.
2. "Async symbols are 4 pointer-only and 4 direct-only" — a filter artifact on
   both instruments; every async declaration is paired. See `c0a4b12`.
3. "11 versus 9 collisions are two valid units" — 11 is correct, 9 was a greedy
   capture collapsing three `compile` overloads. See `9e061d5`.
