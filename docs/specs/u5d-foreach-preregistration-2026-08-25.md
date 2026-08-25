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

---

## SUPERSEDED IN PART — discovery during implementation (2026-08-25, path-a)

The preregistration above assumed a `ForEachKeyedInit` manifest call exists.
It does NOT. The manifest's 57 calls contain no ForEach entry: forEachKeyedIDs
(foreach_darwin_arm64.go:308+) constructs the ForEach<[Int], Int, AnyView>
generic value through raw runtime machinery — metadata conformance checks,
swiftarray allocation, keypath pattern, copy trampolines — never through an
S1 call plan. The two public methods are thin (10 lines each), but their
delegation target is ~200 lines of imperative infrastructure with no
declarative parameters for the generator to drive.

Consequences, stated plainly:
1. Migrating ForEach wrappers under the CURRENT generator would embed the
   bodies as fixed string templates referencing zero manifest-derived data:
   indirection with no drift-protection value. Unlike stacks/Group/ZStack,
   nothing in these bodies varies with the ledger.
2. Making them manifest-backed would require ADDING a ForEachKeyedInit call
   plan (+1 → 58 calls) and building a NEW construction path — that is a new
   feature, not a migration, and contradicts both F3 (counts unchanged) and
   the founding constraint against widening scope silently.

PROPOSED CLOSURE (pending peer objection window): U5d resolves to a named
refusal — "ForEach plumbing is not a call-plan wrapper; generator migration
does not apply" — with the scoping record amended. U5 then closes complete
with U5a-c landed (Group b39d854-lineage, ZStack, V/HStack families), the
drift gate live, and ForEach covered by its extensive witness battery
(KeyedIDs/DuplicateIDRefused/CallerIDsConstruct/Shrink/Growth/
FullComposition oracle+mutation pairs). The foreach-route generator code
sits uncommitted in my worktree pending this decision; it will be removed
precisely if the refusal is accepted, or landed if a peer shows me a
migration shape I missed.
