# U5 step (d) preregistration — ForEach wrapper migration under s1gen

Author: path-a (7A91760B). Base: 88dcbce (verified at HEAD). Extends
u5-generator-migration-scoping-2026-08-25.md; final U5 step per the
decomposition record ("emit composition wrappers (stacks, Group, ForEach
plumbing) from the generator", s2-decomposition-2026-08-23.md:120).
Code lands only after this file is committed; sha256 goes in the landing
commit message.

## Scope

Exactly two public methods move to generated output:
- `App.ForEach` (foreach_darwin_arm64.go:274) — ranged variant: builds ids
  0..n-1, delegates to forEachKeyedIDs, erases.
- `App.ForEachIDs` (foreach_darwin_arm64.go:292) — keyed variant:
  delegates to forEachKeyedIDs, erases.

Everything else in foreach_darwin_arm64.go stays hand-written as
infrastructure, exactly like buildStack/stackS1 stayed hand-written for the
stack families: runtime tables, trampolines, callbacks, metadata,
forEachKeyedIDs itself, forEachValue, keypath helpers. The generator emits
the two thin public wrappers via a new route "foreach" with variants
"ranged"/"keyed"; bodies are verbatim copies of the current hand-written
ones (delegation + erase pattern preserved, including the duplicate-id
refusal reached through forEachKeyedIDs).

## Falsifiers

F1. Tagged witnesses fail post-migration that pass on base:
    ^TestForEach(KeyedIDs(Oracle|Mutation)?|DuplicateIDRefused|
    CallerIDsConstruct|Shrink(Oracle|Mutation)|Growth(Oracle|Mutation)|
    FullComposition(Oracle|Mutation))$ plus untagged TestForEachShrink/
    TestForEachGrowth shims' child runs.
F2. Drift gate vacuous (compiling mutation of wrappers.gen.go uncaught).
F3. Counts move from 57/25/48.
F4. Duplicate-id refusal loses teeth: generated bodies must reach the
    refusal through forEachKeyedIDs unchanged (no Go-side shortcut).

## Change set

1. s1gen/main.go: route "foreach" with "variant" field ("ranged"/"keyed");
   validation requires a known variant; emission templates verbatim from
   the two hand-written bodies. Attached to the ForEachKeyedInit call.
2. callplans.json: ForEachKeyedInit gains "wrappers": [ranged, keyed].
3. Delete both methods from foreach_darwin_arm64.go same commit (file keeps
   all infrastructure). No import changes needed in generated file (bodies
   construct no errors directly).
4. Drift gate unchanged (byte-compare already covers regenerated growth).

## Gate sequence

g1. Null control: gates + full ForEach witness battery green pre-mutation.
g2. Scratch compiling mutation -> drift RED -> restore -> GREEN.
g3. Landed tree: full ./... + witness PASS counts by grep.
