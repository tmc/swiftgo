# U5 step (b) preregistration — ZStack wrapper migration under s1gen

Author: path-a (7A91760B). Base: 9ae81d4 (verified at HEAD). Extends
u5-generator-migration-scoping-2026-08-25.md; follows the U5a pattern.
Code lands only after this file is committed; sha256 goes in the landing
commit message.

## Falsifiers

F1. Tagged witnesses `^TestZStackComposition(Oracle|Mutation)$` fail on the
    migrated tree while passing on base (behavior changed).
F2. Drift gate vacuous: compiling mutation of wrappers.gen.go not caught.
F3. Counts move from 57/25/48.
F4. Wrong-descriptor arm loses teeth: the refusal test needs a descriptor-
    parameterized construction path (`zstackWith`, used at
    zstack_darwin_arm64_test.go:62/:87); if the generated output drops it,
    the fabricated-descriptor refusal can no longer be exercised. The
    migration must PRESERVE that surface, not delete it.

## Design delta vs U5a (wrapperSpec extension)

- align gains value "getter" with fields `align_getter` (must name an
  existing manifest lookup — validated) and `align_words` (1 or 2).
  Generator renders the multiword alignment callback:
  executeS1(s1<Getter>, 0, 0, nil, nil), returning R1..Rn per align_words.
- `helper` field (optional): emits an unexported descriptor-parameterized
  method `<helper>(descriptor string, children []*View)` alongside the
  variadic public method; the public method delegates to it with the
  wrapper descriptor const. This is the single-source-of-truth replacement
  for zstackWith (zstack_darwin_arm64.go:26), which the refusal test
  requires.

## Change set

1. callplans.json: ZStackInit gains `"wrapper": {"kind":"stack",
   "name":"ZStack", "descriptor":"$s7SwiftUI6ZStackVMn",
   "descriptor_name":"zstackDescriptor", "align":"getter",
   "align_getter":"AlignmentCenter", "align_words":2, "spacing":false,
   "helper":"zstackWith"}`.
2. s1gen/main.go: extend validation + renderWrappers for getter alignment
   and helper emission.
3. DELETE swiftui/zstack_darwin_arm64.go same commit (zstackDescriptor +
   both methods now generated; test file untouched — it references only
   generated symbols).
4. No gate changes needed beyond U5a's byte-compare (regenerated file grows).

## Gate sequence

g1. Null control: untagged gates + tagged ZStack witnesses green pre-mutation.
g2. Red proof in scratch worktree (compiling mutation → drift RED → restore).
g3. Full ./... + witnesses on landed tree, PASS counts asserted by grep.
