# SwiftUI generated-leaves handoff, 2026-08-22

## Boundary

Generator-direct binding of the 5,495 SwiftUI framework declarations is out
of scope. This handoff concerns the handwritten `swiftui` package plus
generated leaves. The frozen 452-row census counts package-level exports and
excludes 414 exported methods; `452 + 414 = 866`. None of these counts is a
completion percentage, and there is no identity join to the 5,495 framework
declarations. Commit `9ecbeac` records the scope decision and its reversible
falsifier; commits `30f2b10` and `f079053` record the package-level and
method-inclusive census derivations.

S1 is the generated-leaves milestone: exact Swift declaration identities are
lowered into generated, validated call plans and runtime lookups, then tied to
public Supported operations. Its definition and original admitted set are in
`docs/specs/s1-generated-leaves-2026-08-19.md`.

## Current conservation and reproduction

After the spacing interval the exact state is 36 S1 calls, 18 S1 lookups, and
36 Supported operations. Commit `67aa5e8` establishes that state before this
record lands. Re-derive it rather than copying the count:

```sh
cd /Volumes/tmc/go/src/github.com/tmc/swiftgo
jq '{calls:(.calls|length), lookups:(.lookups|length)}' \
  internal/swiftuiprobe/testdata/s1/callplans.json
jq 'length' internal/swiftuiprobe/testdata/v2/operations.json
go generate ./swiftui
git diff --exit-code -- swiftui/s1_callplans.gen.go swiftui/supported.gen.go
set -o pipefail
log="$HOME/tmp/swiftgo-handoff-gates.$$.log"
go test -count=1 -timeout 90m ./swiftui \
  -run '^(TestGeneratedSupported|TestGeneratedS1CallPlans|TestS1SupportedSharingIsExact)$' \
  -v | tee "$log"
test "$(grep -Ec '^--- PASS: (TestGeneratedSupported|TestGeneratedS1CallPlans|TestS1SupportedSharingIsExact) ' "$log")" -eq 3
go test -count=1 -timeout 90m ./...
```

The count assertion is part of the gate. Go exits successfully with `[no tests
to run]` when every `-run` name is fabricated; exit status alone proves
nothing.

Run the tagged oracle only when no peer owns `internal/swiftuiprobe` or its
exclusive whole-suite lane:

```sh
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui
go test -count=1 -timeout 90m -tags swiftuioracle ./internal/swiftuiprobe
```

## Shared S1 identities

Four identities are deliberately shared by exact operation pairs: the
HorizontalAlignment leading getter and VStack initializer back
`VStackAligned` plus `VStackAlignedSpaced`; the VerticalAlignment top getter
and HStack initializer back the corresponding HStack pair.

The gate rejects a real identity left unbacked, a Supported operation naming a
fabricated identity, and any operation set differing from the exact declared
pair. `TestS1SupportedSharingIsExact` carries all three controls. It does not
prove semantic equivalence of two operations; the independent rendering and
mutation tests do that. A future shared relation still requires an explicit
entry and its own semantic oracle.

The gate does **not** derive sharing from call shape, prove that two wrappers
have equivalent semantics, or freeze the exemption-map count. It only accepts
the exact identity-to-operation sets in `sharedS1IdentityOperations`, verifies
that every named identity exists, and conserves every S1 identity. The running
exemption count therefore belongs in every tranche record even when unchanged.

## Obtaining a new S1 identity and symbol

The `identity` is the exact, human-readable Swift declaration spelling used to
join `callplans.json` with a Supported operation. It is evidence, not a mangled
name. Obtain one as follows:

1. Find the declaration in the installed SDK's `.swiftinterface` and retain
   its complete parent, generic constraints, labels, and canonical parameter
   types. Do not invent a shorter display name. The current SwiftUI interface
   is under:

   ```sh
   sdk=$(xcrun --show-sdk-path)
   interface=$(find "$sdk/System/Library/Frameworks/SwiftUI.framework/Modules/SwiftUI.swiftmodule" \
     -maxdepth 1 -name '*arm64*.swiftinterface' -print -quit)
   test -s "$interface"
   rg -n 'declaration-name-here' "$interface"
   ```

2. Write the smallest real Swift caller using that declaration and emit fresh
   caller-side IR. The caller declaration supplies both the actual symbol and
   the register/result convention; never hand-mangle either:

   ```sh
   mkdir -p "$HOME/tmp/swiftgo-s1-probe"
   xcrun swiftc -emit-ir -Onone -target arm64-apple-macos26.0 probe.swift \
     -o "$HOME/tmp/swiftgo-s1-probe/probe.ll"
   rg -n 'call swiftcc|declare swiftcc' "$HOME/tmp/swiftgo-s1-probe/probe.ll"
   ```

3. Confirm the IR symbol in the owning runtime image. `dyld_info` prints a
   leading underscore that is not stored in `callplans.json`. Require a
   non-empty export list, a known-good positive, the candidate, and a
   fabricated negative:

   ```sh
   exports="$HOME/tmp/swiftgo-s1-probe/SwiftUICore.exports"
   xcrun dyld_info -exports \
     /System/Library/Frameworks/SwiftUICore.framework/SwiftUICore >"$exports"
   test "$(wc -l <"$exports")" -gt 1000
   rg -F '_$s7SwiftUI19HorizontalAlignmentV7leadingACvgZ' "$exports"
   rg -F '_<candidate-symbol-from-IR>' "$exports"
   test "$(rg -Fc '_$s7SwiftUI99FabricatedS1Symbol' "$exports")" -eq 0
   ```

4. Add the identity and IR-derived symbol to
   `internal/swiftuiprobe/testdata/s1/callplans.json`, add the same identity to
   the operation in `testdata/v2/operations.json`, regenerate, and add separate
   symbol teeth for every getter/consumer identity. A wrong symbol fails at
   runtime symbol lookup; the tooth must require the error to contain its
   fabricated marker so an earlier failure cannot masquerade as coverage.

The conservation gate proves the two artifacts agree; it does not validate an
identity string against the SDK. A plausible wrong identity copied into both
artifacts can still pass. The retained interface line, caller IR, export match,
and semantic oracle are therefore mandatory provenance, not optional prose.
`docs/specs/swiftui-stack-alignment-evidence-2026-08-22.txt` is a complete
worked example.

## Remaining non-S1 exemptions

There are exactly nine:

| Operation | Disposition |
| --- | --- |
| `Binding` | structural runtime primitive, not an S1 leaf |
| `BoolBinding` | structural runtime primitive, not an S1 leaf |
| `ForEach` | real hole: generic collection composition predates S1 |
| `HStack` | real hole: unaligned stack-fold route predates S1 |
| `VStack` | real hole: unaligned stack-fold route predates S1 |
| `Host` | structural AppKit host operation |
| `Host.Replace` | structural AppKit host operation |
| `Host.Show` | structural AppKit host operation |
| `Host.Snapshot` | structural AppKit host operation |

Do not treat the exemption map as a default landing place. Each addition is a
new hole and needs an explicit measured reason and a tooth showing the
conservation gate sees it.

## Capability queue

Order by prerequisites and stable oracles, not vocabulary-row count:

1. `SubmitLabel.done` and `GlassEffectTransition.identity`: reuse the landed
   static-nominal metadata/VWT path and each has a measured consumer without a
   second value dependency.
2. `Axis.Set` plus `ScrollBounceBehavior`: build owned option-set/enum
   injection before its consumer.
3. `Glass.regular`: acquire the default Shape metadata and witness before the
   generic glass consumer.
4. `Transition`: protocol value plus witness, closure, owned state, and an
   observable consumer; this is deeper than a static nominal value.
5. `ToolbarItemPlacement`: toolbar-content builder closure and witness; do not
   infer it from the existing stack builder.
6. `Animation`: Optional is available, but a cross-process exact oracle is not;
   the observed value carries a process-varying reference. Design a stable
   semantic oracle before admission.

This ordering is provisional. Measure one family plus one real consumer before
code, and stop if caller IR changes the dependency.

The criterion that produced it is the durable part. ToolbarRole was selected
because its indirect-result getter had a present consumer and no Optional,
collection, builder, or second-value dependency, not because it represented
four vocabulary rows. Optional moved ahead because four measured families
shared it. PointerStyle then measured same-shape reuse at 100 seconds against
ToolbarRole's 476 seconds, but cross-shape reuse remained UNMEASURED. Alignment
was selected because it was the only remaining capability serving two measured
families; its 613-second interval extended shipping stack machinery and is
explicitly non-comparable. Non-nil spacing is the isolated direct `i64+i8`
Optional arm that closes that cross-shape question.

## Explicitly unmeasured

- `HoverEffectKind` and `NavigationSplitViewVisibilityKind` have no product
  consumer; their consumer ABI and yield are **UNMEASURED**, not zero.
- Animation's stable semantic oracle is **UNMEASURED**.
- The original first-family/second-family Optional cost comparison is
  **UNMEASURED** because SymbolRenderingMode and Font.Weight were implemented
  in an interleaved interval. PointerStyle's 100 seconds measures same-shape
  reuse across capabilities, not that missing within-capability comparison.
- Service of the 414 exported methods is **UNMEASURED**. The 866 count is only
  a method-inclusive census; the strict served/unserved join remains defined
  over the 452 package-level rows.
- The all-mechanism-gap SwiftUI framework upper bound is **UNMEASURED** because
  its switches are inputs to one another; `343 <= accepted <= 3391` is an
  envelope explicitly labelled **NOT A CEILING**.
- Empty direct-gate populations in the B3 framework measurement remain
  **UNMEASURED**, not zero.

## Operational traps

- Never hand-edit `swiftui/supported.gen.go` or
  `swiftui/s1_callplans.gen.go`. Edit the owning JSON and run
  `go generate ./swiftui`.
- Freeze BEFORE conservation before implementation. Preserve a refuted
  prediction beside the measured result; never edit a want to match output.
- By default an isolated worktree must be beside the real `../swiftui` sibling.
  A worktree under `~/tmp` is usable instead with `GOWORK=off` and an explicit
  oracle bridge. Without `GOWORK=off`, zero tests can run while `FAIL=0` looks
  clean. Without the bridge override, 58 immediate bridge failures can look
  like real fallout. Build or retain the main-tree bridge, verify its mtime,
  and run the detached worktree with:

  ```sh
  GOWORK=off \
  SWIFTUI_ORACLE_BRIDGE_PATH="$HOME/tmp/claude-tmp/swiftui-oracle-bridge/arm64-apple-macosx/release/libSwiftUIBridge.dylib" \
  go test -count=1 -timeout 90m -tags=swiftuioracle -v ./internal/swiftuiprobe/
  ```

  Guard the expected test count before reading PASS/FAIL. Environmental bridge
  failures complete at 0.00s; real oracle work does not.
- Use `-count=1 -timeout 90m`. Untagged `./...` does not execute the tagged
  probe suite.
- Do not overlap tagged probe runs with another owner's whole-suite run.
- Detect overlap in `~/tmp/swiftgo/probe-child-durations.jsonl`, which records
  every tagged child on the host. Non-nested adjacent child intervals that
  overlap are impossible in one sequential suite and prove contamination.
  Treat such a run as overlapped-and-unknown and remeasure; process inspection
  after the fact cannot prove which child owned the earlier interval.
- The retained interval artifacts are under
  `/Users/tmc/tmp/swiftgo-align-probe-F7E7/`. They are supporting evidence, not
  a substitute for the committed executable gates.
- Generated filenames are `supported.gen.go` and `s1_callplans.gen.go`; old
  underscore names are stale citations covered by the dated rename errata.
- The product wrapper vocabulary need not match an SDK member spelling. The
  compiling bridge is the referent; SDK-name grep alone is not a phantom-row
  test.
