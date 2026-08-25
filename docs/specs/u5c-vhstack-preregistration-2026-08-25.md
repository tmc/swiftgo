# U5 step (c) preregistration — V/HStack wrapper families under s1gen

Author: path-a (7A91760B). Base: bc06feb (verified at HEAD). Extends
u5-generator-migration-scoping-2026-08-25.md; follows the U5a/U5b pattern.
Code lands only after this file is committed; sha256 goes in the landing
commit message.

## Scope

Six public methods + four consts:
VStack/VStackAligned/VStackAlignedSpaced (swiftui_darwin_arm64.go:277/:283/
:293, consts :263/:265), HStack/HStackAligned/HStackAlignedSpaced
(hstack_darwin_arm64.go:33/:39/:49, consts :18-21). The Go enum types
(VerticalAlignment/HorizontalAlignment) and their constants stay
hand-written — they are shared API vocabulary with docs, not per-container
boilerplate. Spacer is a leaf constructor with layout assertions, not a
composition wrapper: OUT of U5c scope. vstack_copy_* files are copy-
trampoline infrastructure: out of scope.

## Falsifiers

F1. Tagged witnesses fail post-migration that pass on base:
    ^TestHStackOracle$|^TestHStackMutation$,
    ^TestStackAlignmentOracle$|^TestStackSpacing(Oracle|Mutation)$,
    plus untagged TestHStack and any VStack-dependent suites.
F2. Drift gate vacuous (compiling mutation of wrappers.gen.go uncaught).
F3. Counts move from 57/25/48.
F4. Refusal arms lose teeth: unsupported-alignment default branches must
    keep erroring ("swiftui: unsupported %s alignment %d"); pre-S1 base
    route (a.stack with raw mangled center-getter symbol via rt.Symbol)
    must remain byte-equal in behavior to stackS1-based aligned variants.

## Design delta vs U5b

wrapperSpec gains:
- "route": "buildStack" (default; U5a/U5b shape unchanged) | "stack" |
  "stackS1".
- route "stack" (pre-S1): align_symbol_name+align_symbol (mangled getter
  const), initializer_symbol_name (s1Symbol* var); body delegates to
  a.stack(name, <descriptor>, <alignSymbol>, <initializerSymbol>, children).
- route "stackS1": align_call + init_call (s1CallSpec var names),
  spacing bool, enum_type+enum_case+axis for the switch dispatch; body
  delegates to a.stackS1(..., nil-or-&spacing, children).
- "wrappers": []wrapperSpec array alternative to singular "wrapper"
  (HStackInit backs three methods).
- fmt import appears in generated header when any emitted method needs it
  (unconditional emission of the import is acceptable if gofmt-clean).

Emission per family (H shown; V mirrors):
- HStack: route stack, descriptor hstackDescriptor,
  align verticalAlignmentCenter, init s1SymbolHStackInit.
- HStackAligned: stackS1 nil spacing, enum VerticalAlignmentTop,
  specs s1VerticalAlignmentTop + s1HStackInit.
- HStackAlignedSpaced: same with &spacing.
Consts emitted: hstackDescriptor only (alignment center symbols stay in
their current hand-written homes — vstackDescriptor/horizontalAlignment
Center currently live beside other VStack code and move WITH the method
emission only if orphaned; verified below).

## Change set

1. callplans.json: "wrappers" arrays on HStackInit and VStackInit.
2. s1gen/main.go: routes, array field, emission bodies.
3. Delete hand-written methods from hstack_darwin_arm64.go (file shrinks to
   Spacer + enums) and swiftui_darwin_arm64.go VStack block; delete consts
   ONLY where now-orphaned (grep before each deletion).
4. wrappers.gen.go regenerates; drift gate unchanged.

## Gate sequence

g1. Null control: gates + all six-family witnesses green pre-mutation.
g2. Scratch compiling mutation -> drift RED -> restore -> GREEN.
g3. Landed tree: full ./... + tagged witness PASS counts by grep.
