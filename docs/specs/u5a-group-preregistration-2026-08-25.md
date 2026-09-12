# U5 step (a) preregistration — Group wrapper migration under s1gen

Author: path-a (7A91760B). Base: 38619a4 (verified at HEAD before writing).
Extends docs/specs/u5-generator-migration-scoping-2026-08-25.md. Code lands
only after this file is committed; sha256 of THIS FILE goes in the code
commit message.

## Falsifier

The migration is falsified if ANY of:
F1. After regenerating, `TestForEachGrowth(Oracle|Mutation)$`-style witness
    for Group — i.e. tagged `^TestGroup(Oracle|Mutation)$` — fails on the
    migrated tree while passing on base (behavior changed).
F2. The new drift gate passes despite a deliberately corrupted
    wrappers.gen.go in a scratch worktree (gate vacuous).
F3. Conservation counts move from 57/25/48 (migration must be identity-
    preserving at the manifest level).
Null control: all gates green on base 38619a4 before mutation proofs.

## Change set

1. `internal/swiftuiprobe/testdata/s1/callplans.json`: GroupInit gains
   `"wrapper": {"kind":"stack","name":"Group","descriptor":"$s7SwiftUI5GroupVMn",
   "descriptor_name":"groupDescriptor","align":"none","spacing":false}`.
2. `internal/swiftuiprobe/s1gen/main.go`: parse optional wrapper object
   (validate: name/descriptor_name identifiers, kind=="stack",
   align∈{"none"} for now, spacing bool); new flag `-wrappers-out`; render
   descriptor consts + App methods delegating to buildStack exactly as the
   current hand-written group_darwin_arm64.go:19-31 body (byte-equal
   semantics, not bytes).
3. `swiftui/generate.go`: go:generate line gains -wrappers-out
   wrappers.gen.go.
4. NEW generated `swiftui/wrappers.gen.go` (line 1 DO NOT EDIT).
5. DELETE `swiftui/group_darwin_arm64.go@0e851f3dd690` in the same commit (grep first:
   groupDescriptor referenced nowhere else).
6. `swiftui/generate_test.go`: new TestGeneratedWrappers — regenerate with
   both flags into TempDir, byte-compare wrappers.gen.go (staleness pattern
   of TestGeneratedSupported:17). Count pins untouched (57/25/48).

## Gate sequence before landing

g1. Null control on scratch copy of base: TestGroup witnesses + new gate GREEN.
g2. Red proof of drift tooth: corrupt generated file in scratch → gate RED;
    restore via precise re-copy (never git checkout --) → GREEN.
g3. Full untagged ./... + tagged Group witness run on landed tree; assert
    PASS-line counts by grep, not exit status.
