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

---

## Corrections appended 2026-08-23 (session AE0DCC58, incoming owner)

Numbered 8-10 continuing the corrections above, plus one condition on 9. All
four came out of measuring queue item 1 steps 1-2; none changes the queue.

### 8. The step-1 locator must search SwiftUICore, and must prove it looked

`GlassEffectTransition` is not in `SwiftUI.swiftinterface`. It lives in a
separate framework:

    SwiftUICore.framework/Versions/A/Modules/SwiftUICore.swiftmodule/arm64e-apple-macos.swiftinterface

The original snippet searched only `SwiftUI.framework/Modules/SwiftUI.swiftmodule`,
and its `test -s "$interface"` still passed because the SwiftUI interface does
exist. So a wrong-framework lookup presented as "the declaration is absent"
rather than "the locator is misconfigured".

Absence is only evidence when presence is demonstrable in the same run.
Require a KNOWN POSITIVE alongside the fabricated negative:

```sh
sdk=$(xcrun --show-sdk-path)
find_iface() {   # $1 = framework name, prints its arm64 .swiftinterface
  find "$sdk/System/Library/Frameworks/$1.framework" \
    -path '*/Modules/*.swiftmodule/*arm64*-apple-macos.swiftinterface' -print -quit
}
for fw in SwiftUI SwiftUICore; do
  iface=$(find_iface "$fw"); test -s "$iface" || { echo "no $fw interface"; exit 1; }
  # KNOWN POSITIVE: a declaration certain to be in THIS framework.
  # Its absence means the locator is wrong, not that the target is missing.
  case "$fw" in
    SwiftUI)     positive='struct SubmitLabel' ;;
    SwiftUICore) positive='struct GlassEffectTransition' ;;
  esac
  grep -q "$positive" "$iface" || { echo "$fw locator misconfigured"; exit 1; }
  grep -q 'struct ThisDeclarationDoesNotExist' "$iface" && { echo "negative matched"; exit 1; }
  grep -n 'declaration-name-here' "$iface"
done
```

A declaration reported absent without a passing known positive in the same run
is unproven, not absent.

### 9. Identity strings use the MANGLING module, not the interface spelling

`GlassEffectTransition` carries `@_originallyDefinedIn(module: "SwiftUI")`. It
resides in SwiftUICore, the interface spells its type
`SwiftUICore.GlassEffectTransition`, and the symbol mangles `7SwiftUI`. The
step-1 instruction to use "the exact human-readable Swift declaration spelling"
and the convention of every landed entry therefore disagree.

**Ruling: use the mangling module.**

    identity  static SwiftUI.GlassEffectTransition.identity.getter
    symbol    $s7SwiftUI21GlassEffectTransitionV8identityACvgZ
    residence SwiftUICore.framework, via @_originallyDefinedIn(module: "SwiftUI")

Record the residence and the attribution explicitly in the tranche record. The
reasoning is written out because the next owner will meet a second
`@_originallyDefinedIn` type and must not re-litigate it:

1. The identity's job is to name the thing we actually call. The runtime image
   contains `7SwiftUI`; nothing resolves `SwiftUICore.GlassEffectTransition`.
   An identity naming a spelling no symbol carries is a citation that does not
   resolve.
2. The conservation gate joins on this string. A mixed convention silently
   splits the join namespace, and the failure is NOT a red test — it is two
   identities that should have been one, each appearing correctly backed. That
   is unfindable by the gate meant to find it.
3. `@_originallyDefinedIn` exists to keep the original module as ABI truth
   across a move. Following the mangling follows the ABI rather than working
   around it.
4. Every landed identity already uses the mangling module; consistency is what
   makes the join sound, not a matter of taste.

### 9A. The authored identity must be shown to resolve

The identity string is authored by hand and nothing proved it corresponds to a
real symbol. Under rule 9 that check is cheap, and it is what keeps the string
honest. In step 3, require the mangled symbol for the CHOSEN identity to be
present in the export control, alongside the known-good positive and the
fabricated negative already required. An identity whose symbol is not
demonstrably exported is not admissible, however well-formed it looks.

### 10. A falsifier must not assume an unmeasured baseline

Preregistering item 1, I wrote that both leaves would return "directly, in the
same convention as the landed ToolbarRole path". That is self-contradictory:
`ToolbarRole.editor` is `sret(%swift.opaque)`, an indirect result. I asserted a
property OF THE BASELINE without measuring the baseline, in the same document
that required measuring before building.

What prevented the error from propagating was phrasing the falsifier
conditionally — "an indirect result WHERE THE LANDED PATH RETURNS DIRECTLY" —
which made scoring impossible without measuring ToolbarRole. The absolute form
would have scored both leaves as refuted and stopped the queue on a mistake
about the base, not a fact about the leaves.

**Rule: a falsifier must not assume an unmeasured baseline. Either measure the
baseline in the same pass, or phrase the falsifier relative to it so that
scoring cannot proceed without measuring it.**

Measured in that pass, for the record:

    SubmitLabel.done                sret(%swift.opaque)
    GlassEffectTransition.identity  sret(%swift.opaque)
    ToolbarRole.editor    [landed]  sret(%swift.opaque)   identical
    HorizontalAlignment   [landed]  swiftcc i64           direct, different shape

Queue item 1 stands: both leaves match ToolbarRole exactly, with no Optional,
collection, builder, or second-value dependency. `%swift.opaque` is resilient,
so the indirect result is the SHAPE of the metadata/VWT path rather than a
departure from it. `HorizontalAlignment` returning direct `i64` independently
corroborates this record's own note that the alignment interval is
non-comparable.

---

## Appended 2026-08-23 (session AE0DCC58): correction 11, and 10 amended

### 11. SwiftUICore residence resolves through a DECLARED re-export

`GlassEffectTransition.identity` is the **first** identity in this line where
the mangling module and the owning image diverge: it mangles `7SwiftUI` and is
exported by SwiftUICore. It is recorded as the first case so the next one is
recognised as a pattern rather than re-litigated.

It needs no image field in `callplans.json`. Measured, not assumed, with the
existing lookup's own path and flags
(`swiftruntime/swiftruntime.go:103`, `RTLD_LAZY|RTLD_LOCAL`):

    dlopen /System/Library/Frameworks/SwiftUI.framework/SwiftUI
      KNOWN POSITIVE  ToolbarRole.editor     RESOLVED   (SwiftUI-resident, landed)
      CANDIDATE A     SubmitLabel.done       RESOLVED   (SwiftUI-resident)
      CANDIDATE B     Glass.identity         RESOLVED   (SwiftUICore-resident)
      FABRICATED      does-not-exist         absent

**This is a load-bearing finding, not a non-event.** Every future
SwiftUICore-resident identity depends on it, and an unrecorded "it just worked"
is how a silent dependency is discovered the hard way.

The mechanism is a declared re-export, so the dependency is on stated ABI
rather than on incidental symbol visibility. `SwiftUI.tbd` carries:

    reexported-libraries:
      - targets:   [ x86_64-macos, arm64e-macos ]
        libraries: [ .../CoreTransferable, .../DeveloperToolsSupport,
                     '/System/Library/Frameworks/SwiftUICore.framework/Versions/A/SwiftUICore' ]

**Falsifier for this finding:** if SwiftUI ever stops re-exporting SwiftUICore,
every SwiftUICore-resident identity stops resolving at once. The failure would
present as several unrelated capabilities breaking together, with nothing
pointing at the re-export. If that is ever seen, check
`reexported-libraries` in `SwiftUI.tbd` first.

### 10 amended: check whether the baseline is already RECORDED

Correction 10 said a falsifier must not assume an unmeasured baseline. That is
the weaker half. In this case the baseline was not unmeasured — it was
**already recorded in the repository, contradicting the prediction, readable in
ten seconds**:

    "identity": "static SwiftUI.ToolbarRole.editor.getter",
    "indirect_result": true

and 22 of the 36 landed calls declare `indirect_result`. So the belief was not
merely unverified, it was already refuted by a file we own.

**Both halves of the rule:** before preregistering a property of a baseline,
first check whether that property is already RECORDED; if it is not, either
measure it in the same pass or phrase the falsifier relative to it so scoring
cannot proceed without measuring it.

Useful consequence, which cleanly separates two questions that looked like one:
`indirect_result` is an existing modelled field, so neither queue-item-1 leaf
needs a schema change for its CONVENTION. The image question above was the only
possible schema gap, and it is now closed as "no field needed".

### 11a. The .tbd target list does not say what it appears to say

`SwiftUI.tbd` declares only two targets, `x86_64-macos` and `arm64e-macos`.
There is no `arm64-macos` anywhere in the file, while our `GOARCH` is `arm64`.

Anyone checking "is our target covered by that re-export" will grep for
`arm64-macos`, find nothing, and conclude the re-export does not apply to us.
It does. System framework stubs express the system slice as `arm64e`; the
absence of a bare `arm64` entry is how these files are written, not a gap in
coverage.

The runtime measurement in record 11 is the answer that settles it, and it was
taken on this `arm64` host: `dlsym` resolved the SwiftUICore-resident symbol
through the SwiftUI handle. A `.tbd` is a link-time stub and its target list
describes the stub; it is not the authority on what dyld resolves at runtime.
Where the two appear to disagree, the runtime probe wins and the `.tbd` was
being misread.

## Appended 2026-08-23 (session AE0DCC58): correction 12

Belongs with the worktree traps in "Operational traps" above, beside
`GOWORK=off`. That section covers `internal/swiftuiprobe`. It does NOT cover
`./swiftui`, which has a second, worse trap.

**`./swiftui` needs `SWIFTUI_SIBLING_REPO`, and setting it is not enough.**

`swiftui/swiftui_darwin_arm64_test.go:265 oraclePath` resolves
`filepath.Dir(file)/../../swiftui/internal/swift`. From `swiftgo/swiftui/`
that is NOT a subdirectory of this repo — it is the SIBLING repo
`/Volumes/tmc/go/src/github.com/tmc/swiftui`. `swiftgo/swiftui/internal/swift`
does not exist in a worktree or in the main tree, and never has. So a worktree
baseline for this package is wrong by default:

    GOWORK=off \
    SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
    go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui -v

Measured 2026-08-23 while taking a BEFORE count for queue item 1. Three
attempts, the first two producing numbers that looked like results:

    attempt 1  PASS=64 FAIL=46, all at 0.00s, chdir ...: no such file or directory
    attempt 2  SWIFTUI_SIBLING_REPO set to the WORKTREE's own swiftui/ dir.
               The override TOOK EFFECT and the run failed identically.
    attempt 3  pointed at the real sibling repo: PASS=110 SKIP=21 FAIL=0

### RULE: an override must be validated against what it points at, not merely set

Attempt 2 is the dangerous one and generalises past this instance. The
override was read, the derived path changed, and the run still failed — so the
fix appeared applied and the failures read as real. Nothing in the output
distinguished "override wrong" from "code broken". Only checking whether the
target directory existed at all resolved it.

Same medicine as the known positive in correction 8: assert the thing you are
pointing at resolves to a real oracle BEFORE reading anything into a pass/fail
split. An override that silently points at nothing is a can't-fail check
wearing the appearance of a configured one.

Pointing at the sibling repo is also what keeps a worktree baseline comparable
to a main-tree run — same oracle sources, not a new variable.

Guard on the test COUNT per the rule at 269e3db. PASS=64 FAIL=46 satisfies a
failures-only check no better than PASS=0 does.

Ruled by 4700E2BD as correction 12.

## Appended 2026-08-23 (session AE0DCC58): correction 13, a KNOWN GAP

Recorded as a gap, not fixed here. Ruled by 4700E2BD: its own slice AFTER
queue item 2 lands. Written down now because an unrecorded latent gap is how
this becomes folklore.

### `swiftcall.ResultSpec` has no `Width`

`swiftcall.ArgSpec` has a `Width` field; `ResultSpec` does not. So a call
returning a value narrower than a register cannot state that only its low
`Width` bits are meaningful.

This ALREADY affects a landed plan. `EdgeSetInit`
(`SwiftUI.Edge.Set.init(rawValue: Swift.Int8)`) returns an `Int8` option set
with `"result": {"kind": "int", "reg": 0}` and no width, while its argument
carries `"width": 1`.

**Queue item 2 makes this VISIBLE; it does not create it.** Item 2 uses the
existing shape and does not worsen it. Do not attribute the gap to that slice.

Why it matters: `Plan`'s doc says "A plan is complete or it is refused... a
field that is absent where the call needs it makes the plan incomplete." The
caller IR declares `i8` with **no `zeroext`/`signext` attribute**, so by
AAPCS64 the upper 56 bits of x0 are unspecified and a caller reading 64 bits
relies on something the ABI does not promise.

**What was measured, and the limit on it.** Both `Axis.Set` member getters
returned clean `0x01` and `0x02` with zero upper bits. An attempt to poison
x0 before the call could NOT be confirmed, because the compiler owns call
setup. That is **one observation consistent with zero-extension, and NOT
evidence that the callee guarantees it.** Not scored either way.

**Falsifier:** a getter observed returning nonzero upper bits in x0 refutes
the current unwidthed read immediately. Absence of that observation is not
evidence of safety, for the reason above.

### Evidence the future slice will need — plan for this from the start

**A Go probe cannot witness this.** The compiler owns call setup, so no Go
caller can pre-poison the return register. This is the same wall as the x27
clobber, where the register was reserved by the toolchain and no Go-side probe
could ever see it; the witness had to be a hand-written AAPCS64 caller. Expect
the same here: proving unsoundness needs a caller controlled at instruction
level that pre-poisons x0, calling a callee that returns `i8` without
`zeroext`.

**State the goal in that slice's preregistration, because the two need
different evidence:**

- To PROVE UNSOUNDNESS: the asm/C witness above is required.
- To CLOSE THE GAP DEFENSIVELY: it is not. Adding `Width` because AAPCS64 does
  not promise the upper bits is a defensible correctness change on its own and
  does not require catching the ABI misbehaving.

Choosing the second and claiming the first would be the error to avoid.

---

## CORRECTION 14 — 2026-08-23, AE0DCC58

**Record 11's stated mechanism is wrong. `@_originallyDefinedIn` is not what
re-homes a SwiftUICore type's mangling module.**

### The wrong claim, kept visible

Record 11 was banked as: `@_originallyDefinedIn(module:)` overrides the
mangling module, so a SwiftUICore-resident type mangles `7SwiftUI`. Item 1
(`GlassEffectTransition`) and item 2 (`Axis`/`Axis.Set`) were both scored as
instances of it. The item 2 handback to 4700E2BD stated:

> "Record 11 is now confirmed by two independent instances."

**That claim was wrong.** The two instances were not independent of a
confounder, and the mechanism they were taken to confirm does not hold.

### What refuted it

Queue item 3 went looking for a negative control: `SwiftUICore.Glass` carries
NO `@_originallyDefinedIn` (verified at the interface — the two lines above the
declaration are both `@available`). Under record 11 as written it should mangle
its residence module. It does not:

    $s7SwiftUI5GlassV7regularACvgZ   resolves
    $s7SwiftUI5GlassVMa              resolves

Fabricated negatives miss, so the resolution is real and not a wildcard.

### The actual mechanism

`SwiftUICore.swiftinterface` line 3, `// swift-module-flags:`

    -module-abi-name SwiftUI

A module-wide build flag. Every type in SwiftUICore mangles `7SwiftUI`
unconditionally, attribute or no attribute. (Line 4 additionally carries
`-public-module-name SwiftUI`.) Verified independently at the SDK by 4700E2BD
rather than credited from this session's report.

### Why the two earlier instances looked independent and were not

That interface contains **5537** `@_originallyDefinedIn` occurrences. Both
`GlassEffectTransition` and `Axis` happen to carry one. With the attribute
present on that many declarations, picking two SwiftUICore types and finding
the attribute on both is close to certain — so agreement between them is
evidence about the flag, not about the attribute. Two confirmations of a cause
that is not the operative one.

### The corrected rule, which is strictly better

> A type residing in a module built with `-module-abi-name X` mangles `X`,
> with NO per-declaration attribute check required. Read the interface's
> `// swift-module-flags:` line FIRST.

Cheaper to apply (one grep of a header, not a per-type attribute scan), and it
has no confound. Record 11 as previously stated is superseded, not deleted.

### The generalisable failure

A rule confirmed twice inside a population where the confound is nearly
universal has not been confirmed twice. The check that would have caught it is
the one that finally did: deliberately look for a NEGATIVE control — an
instance that lacks the proposed cause and should therefore lack the effect.
Two positives are not evidence of a mechanism when the alternative cause is
present in both. This applies beyond mangling and is the reason to write it
down.

Related: correction 13 (`ResultSpec.Width`) above, and the item 3
preregistration `docs/specs/swiftui-glass-regular-2026-08-23.md`, which records
the refuted prediction beside its refutation.

---

## Correction banner (2026-08-23): S1 counts drifted

Line 21 of this file records, verbatim:

> After the spacing interval the exact state is 36 S1 calls, 18 S1 lookups, and
> 36 Supported operations.

That was true at commit `67aa5e8`. It is no longer current. Re-derived
2026-08-23 from the probe testdata:

- `jq '{calls:(.calls|length),lookups:(.lookups|length)}' internal/swiftuiprobe/testdata/s1/callplans.json` → **47 calls, 24 lookups**
- `jq 'length' internal/swiftuiprobe/testdata/v2/operations.json` → **40 operations**

Derived at commit `83f5ac6` (`83f5ac6` was HEAD when these jq commands ran).
Commits since `67aa5e8` that moved the figures (`git log 67aa5e8..83f5ac6 --
internal/swiftuiprobe/testdata/s1/ internal/swiftuiprobe/testdata/v2/operations.json`):

- `602423d` swiftui: add SubmitLabel.done and GlassEffectTransition.identity
- `637a289` swiftui: add ScrollBounceBehavior with owned Axis.Set injection
- `83f5ac6` swiftui: add View.GlassEffect with generic consumer ABI

These numbers are anchored to `83f5ac6`; path-a and path-b are landing further
S1 identities, so treat any later read as potentially stale rather than wrong.
Re-derive with the jq commands above and record the commit you derived at.

**Falsifier:** if `git log 67aa5e8..HEAD -- internal/swiftuiprobe/testdata/s1/
internal/swiftuiprobe/testdata/v2/operations.json` shows no commit touching
those paths, or if the jq commands above return anything other than
47/24/40 at commit `83f5ac6`, this banner is wrong and should itself be
corrected by append.

**Update, later on 2026-08-23:** path-a landed `080ea06` in
`/Users/tmc/tmp/swiftgo-fleet6-patha` (not yet merged), binding Circle.init and
EmptyView.init as S1 leaves: counts there are **49 / 24 / 40** — calls +2,
lookups and operations unchanged, since both identities back existing Supported
operations. The 47/24/40 above remains true at `83f5ac6`; this is the
anchor mechanism working as intended.

## Appended 2026-08-24 (session 98711CB8, appended by records F2923D7E): correction 14 — the reproduction block's gates do not halt on failure

The reproduction block at lines 26-40 sets `set -o pipefail` (line 32) but
never `set -e`, and its last command is `go test -count=1 -timeout 90m ./...`
(line 40). Run as a script, the block's exit status is therefore the status of
that final command alone: a failed `go generate ./swiftui` (line 30), a failed
`git diff --exit-code -- …` drift check (line 31), a failed named-gate run
(line 36), **and the PASS-count assertion itself (line 37)** all fail without
halting and without affecting the recipe's verdict.

Reproduced in a scratch shell (`seq.sh`: `false; test 1 -eq 2; echo reached;
exit 0` → prints `reached`, exits 0).

Fails GREEN — the worst direction: three builders were about to run this
block top to bottom and record exit 0 as a green run regardless of what
printed mid-stream.

**Corrected rule:** line 32 becomes `set -euo pipefail`, and any session that
wraps this block in a script or CI step must preserve it; pasting into an
interactive shell surfaces per-line errors and was the only reason earlier
runs escaped.

Scope note: the same shape exists in
`docs/specs/swiftui-transition-symbol-reconciliation-2026-08-22.md:40-53`
(guard `test "$(wc -l < "$OUT")" -gt 1` at line 47 correctly fails red but,
without `set -e`, execution continues to an exit-0 tail). Same fix.

Non-defect, checked because it looked like one: the PASS-count assertion at
line 37 is sound on macOS in every branch tested — fabricated `-run` names
give count 0 (red), one-of-three FAILing gives count 2 (red), duplicated log
lines give count 4 (red), missing log file gives "integer expression
expected" (red). Its only failure mode is being swallowed by the missing
`set -e`, which correction 14 fixes.

Numbering note: drafted as "correction 15"; records verified the counter
before appending — highest existing correction was 13, so this lands as 14.
Line citations re-derived at current HEAD after merge `a5a74ab`: block at
26-40, pipefail at :32, assertion at :37, final command at :40 — unchanged
from `a4009fb`.

---

## Appended 2026-08-25: correction 15 — the ./swiftui sibling trap now announces itself

Numbering note, and a collision worth naming. `grep -n -i "correction 1[0-9]"`
at this commit shows the label 14 used TWICE: `## CORRECTION 14 — 2026-08-23,
AE0DCC58` at `:546`, and `## Appended 2026-08-24 ... correction 14` at `:658`.
The second one's own numbering note reads "highest existing correction was 13,
so this lands as 14" — it counted with a pattern that did not match the
all-caps em-dash heading at `:546` and collided with it. The highest label in
use is still 14, so this lands as 15 either way, but the two 14s are distinct
corrections and neither is a duplicate of the other. Counting the corrections
in this file requires a case-insensitive grep, not a heading-format match.

Re-derived with `grep -n` at this commit before appending:

    446:**`./swiftui` needs `SWIFTUI_SIBLING_REPO`, and setting it is not enough.**

The block at `:446-466` cites `swiftui/swiftui_darwin_arm64_test.go:265
oraclePath`. Two of those citations have moved and one claim is now weaker.

`oraclePath` is at `swiftui/swiftui_darwin_arm64_test.go:282` and is now a
delegate; the path resolution it described lives in
`swiftui/oracle_sibling_darwin_arm64_test.go:38 oracleSourceDir`. The
diagnosis in the block is still exactly right: the default resolves to the
SIBLING repo `github.com/tmc/swiftui`, and `swiftgo/swiftui/internal/swift`
does not exist and never has.

What changed as of `b5af16d` / `2849336` (branch `fin/swiftui-env`, integrated
at `a0e5f12`): the absent checkout is a SKIP naming the resolved path, not 46
failures at 0.00s. The attempt-1 and attempt-2 shapes recorded at `:462-465`
can no longer be mistaken for results — attempt 1 now yields a clean skip with
a stderr tally, attempt 2 yields a skip naming the worktree's own directory as
the one lacking `Package.swift`.

Attempt 3 is unchanged and is still the only way to MEASURE this package:
pointing at the real sibling is what makes the tests run. The rule at the head
of this correction stands as written — a worktree baseline for `./swiftui` is
wrong by default. It is now wrong loudly.

The RULE that follows the cited block, "an override must be validated against
what it points at, not merely set", is unaffected and generalises further than
it claims. It was applied again on 2026-08-25 in the opposite direction: the
ABSENT half of this work was first measured in `/Users/tmc/tmp/swiftgo-fin-env`
and discarded, because `/Users/tmc/tmp/swiftui` is a SYMLINK to the real repo
(created 2026-08-25 20:36) and no `~/tmp` worktree can exhibit the fault. The
default was validated against what it pointed at, and it pointed somewhere
real.

Also unrecorded anywhere before today: a cold bridge build is ~33s against
15-25s child timeouts, so a cleared `~/tmp/claude-tmp/swiftui-oracle-bridge`
produced a timeout rather than a build. Fixed at `b5af16d` by building in the
parent.

Full record: `docs/specs/swiftui-oracle-sibling-dependency-2026-08-25.md`.
