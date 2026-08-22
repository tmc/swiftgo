# Plan 012: Migrate swiftui's remaining raw Invoke sites onto call plans

> **Executor instructions**: Follow step by step; run every verification; on a
> STOP condition, stop and report. Update `plans/README.md` when done.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- swiftui/`
> Mismatch with the excerpts = STOP.

## Status

- **Priority**: P3
- **Effort**: M
- **Risk**: MED
- **Depends on**: plans/001-verification-baseline.md AND
  plans/004-swiftui-registry-locking.md (same files; land those first)
- **Category**: tech-debt
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

> **PREMISE REFUTED 2026-08-21.** The paragraph below describes the 22 raw
> `Invoke` sites as the unfinished remainder of the S1 call-plan migration. They
> are not. They are a **different category** that the plan mistook for leftovers,
> and **zero** of them can be converted under this plan's own constraints.
>
> Measured, not argued: the 22 sites reach **14 distinct symbols**; the generated
> call plans admit **23**. The intersection is **EMPTY**. Method and null control
> in "What was actually found" below. The S1 migration already absorbed
> everything inside the admitted set — which is precisely why these 22 are what
> remains.
>
> Step 2's central instruction ("add the symbol to the generator's manifest;
> regenerate") would have taken the admitted denominator from 23 to as many as
> 45 and **silently falsified a PROVED claim in an immutable dated record**
> (`docs/specs/s1-generated-leaves-2026-08-19.md:11` — "The admitted set is 23
> Swift call identities and 11 runtime type/protocol lookups"). Every test would
> have stayed green throughout, because `swiftui/generate_test.go:103` checks
> manifest↔generated consistency, not the recorded claim. Nothing in the repo
> would have gone red.
>
> **Executed outcome: option (b) — convert only genuinely admitted sites. That
> set is empty, so NO CONVERSIONS WERE MADE.** Zero is the finding, not a
> failure to execute; manufacturing conversions to make this plan look done
> would corrupt the denominator the plan exists to protect.

The swiftui package is half-migrated onto typed call plans. 18 call sites go
through `executeS1` — which validates a `swiftcall.Plan`, enforces
`RequireMacOS`, and names its identity in errors — while 22 sites still call
`swiftcall.Invoke` with hand-assembled argument slices. The unplanned sites
are concentrated in exactly the most lifetime-sensitive subsystems: two-way
`Binding` (8 sites), the AppKit `Host` (5), `ForEach` (3). Where a wrong
register is most expensive, the refuse-if-incomplete guarantee doesn't apply.
This is also the swiftgen-vs-swiftui duplication the roadmap's §4
architecture exists to eliminate: the same ABI's argument placement expressed
in two notations. Finishing the migration puts one notation everywhere and
adds a tripwire against regression.

## Current state

- The plan path — `swiftui/s1_call_darwin_arm64.go:14-40`:

  ```go
  type s1CallSpec struct {
      Identity     string
      MinimumMacOS string
      Descriptor   string
      Hidden       []string
      Plan         swiftcall.Plan
  }

  func (a *App) executeS1(spec s1CallSpec, self, result uintptr, args []swiftcall.Arg, values map[string]uintptr) (swiftcall.Result, error) {
      if err := swiftcall.RequireMacOS(spec.MinimumMacOS); err != nil { ... }
      fn, err := a.rt.Symbol(spec.Plan.Symbol)
      ...
      r, err := spec.Plan.Execute(fn, self, result, args, hidden...)
  ```

- The generated specs: `swiftui/s1_callplans_gen.go` (24 `s1CallSpec` values)
  produced by the generator driven from `swiftui/generate.go` (read it to
  find the manifest/input that selects which symbols get specs — extend that
  input, do not hand-write specs into the _gen file).
- Raw `swiftcall.Invoke` counts by file (measured at planning):
  `binding_darwin_arm64.go` 8, `host_darwin_arm64.go` 5,
  `foreach_darwin_arm64.go` 3, `swiftui_darwin_arm64.go` 3,
  `vstack_copy_darwin_arm64.go` 2, `button_darwin_arm64.go` 1. Total 22.
- Example of a raw site — `swiftui/binding_darwin_arm64.go:180-186`
  (Binding.init(get:set:) with two trampoline/context pairs and a metatype):

  ```go
  _, err = swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
      swiftcall.Int(bindingGetTrampolineAddr), swiftcall.Int(getCtx),
      swiftcall.Int(bindingSetTrampolineAddr), swiftcall.Int(setCtx),
      swiftcall.Int(intMeta),
  })
  ```

- Precedent for hidden/runtime values: `executeS1`'s `values map[string]uintptr`
  resolves the spec's `Hidden` names at call time — trampoline addresses and
  contexts can ride the same mechanism or stay as ordinary args; choose per
  site to keep behavior identical.

## What was actually found (2026-08-21)

### Method, with its null control

```
# admitted call symbols, from the generated file
grep -o '^const s1Symbol[A-Za-z0-9]* = "[^"]*"' swiftui/s1_callplans_gen.go \
  | sed 's/.*= "\(.*\)"/\1/' | sort -u        -> 23 symbols
# NULL CONTROL: an extraction bug would yield an empty set and a vacuous
# "no overlap". Assert a known-admitted symbol is present before believing it:
grep -qx '\$s7SwiftUI4TextV8verbatimACSS_tcfC' <that list>   -> OK
comm -12 <(the 14 raw-site symbols) <(the 23 admitted)       -> EMPTY
```

The first attempt at this DID produce a vacuous zero: the extraction pattern
matched nothing, so "0 admitted symbols" intersected with anything gives 0. The
null control is the only reason that was caught. Anyone re-running this must
keep it.

### The 22 sites, by category — all DELIBERATELY UNPLANNED

None is convertible under this plan. Reasons are structural, not effort.

**A. Swift runtime intrinsics — 7 sites.** Not SwiftUI API at all; these are
`swift_*` runtime entry points. They have no SwiftUI identity, no
`minimum_macos` in the SwiftUI sense, and giving them one would misdescribe
them even in a fresh channel.
| site | symbol |
|---|---|
| `binding_darwin_arm64.go:423` | `swift_getGenericMetadata` |
| `binding_darwin_arm64.go:443` | `swift_allocObject` |
| `host_darwin_arm64.go:336` | `swift_getGenericMetadata` |
| `foreach_darwin_arm64.go:433` | `swift_allocObject` |
| `foreach_darwin_arm64.go:457` | `swift_getKeyPath` |
| `swiftui_darwin_arm64.go:416` | `swift_getGenericMetadata` |
| `button_darwin_arm64.go:189` | `swift_allocObject` |

**B. AppKit class dispatch — 4 sites.** `NSHostingView` is an `NSView`
subclass. Two are class inits; two go through the `…xvsTj` method-dispatch
thunk. Class dispatch is a different ABI shape from the value-type calls the
S1 plans describe.
| site | symbol |
|---|---|
| `host_darwin_arm64.go:265` | `$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfc` |
| `host_darwin_arm64.go:291` | `$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfC` |
| `host_darwin_arm64.go:314` | `$s7SwiftUI13NSHostingViewC04rootD0xvsTj` |
| `host_darwin_arm64.go:353` | `$s7SwiftUI13NSHostingViewC04rootD0xvsTj` |

**C. SwiftUI value calls outside the admitted set — 11 sites.** Genuinely
SwiftUI, genuinely plan-shaped, but NOT admitted — so converting any of them
requires enlarging the frozen denominator, which is the blocker above.
| site | symbol |
|---|---|
| `binding_darwin_arm64.go:205,273` | `$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC` |
| `binding_darwin_arm64.go:303,346` | `$s7SwiftUI7BindingV12wrappedValuexvg` |
| `binding_darwin_arm64.go:324,369` | `$s7SwiftUI7BindingV12wrappedValuexvs` |
| `foreach_darwin_arm64.go:414` | `$s7SwiftUI7ForEachV…2id7content…cfC` |
| `swiftui_darwin_arm64.go:326` | `…HorizontalAlignmentV6centerACvgZ` **or** `…VerticalAlignmentV6centerACvgZ` |
| `swiftui_darwin_arm64.go:341` | `…VStackV9alignment…cfC` **or** `…HStackV9alignment…cfC` |
| `vstack_copy_darwin_arm64.go:179,195` | HorizontalAlignment.center / VStack.init — **file out of scope, see below** |

### Two structural notes for whoever picks this up

1. **Two sites are symbol-POLYMORPHIC.** `swiftui_darwin_arm64.go:326` and
   `:341` sit inside `func (a *App) stack(name, descriptor, center, initializer
   string, …)` (`:278`), which is called for **both** VStack
   (`swiftui_darwin_arm64.go:272`) and HStack (`hstack_darwin_arm64.go:28`).
   The symbol is a parameter. So 22 sites reach 24 symbol-uses / 14 distinct
   symbols, and `executeS1`, which takes one fixed `spec.Plan.Symbol`, cannot
   express such a site without either splitting `stack()` in two or passing the
   spec in as an argument. Neither is a notation-only change, which this plan
   says it is (Scope: "Behavior changes of any kind" are out).
2. **`vstack_copy_darwin_arm64.go` is OUT OF SCOPE ENTIRELY** (ruling,
   2026-08-21). Its 2 sites are :179 and :195, and :195 is the exact `Invoke`
   that the `vstackCopies` comment cites BY LINE. Editing the file shifts those
   citations, which is the line-drift hazard that has already bitten the
   roadmap, that comment itself, and plan 008's targets. Two sites are not
   worth re-deriving those offsets a second time.

### OWNER-PENDING: a second generator channel (option (a))

Recommended to the owner; **not implemented, and above the executor's
authority.** Add a channel for non-S1 calls — e.g.
`internal/swiftuiprobe/testdata/runtime/callplans.json` → a separate
`runtime_callplans_gen.go` with its own identity list — leaving the S1
denominator frozen at 23/11 while still giving these calls `Plan.Validate`
and `RequireMacOS`.

Precedent: `swiftui/generate.go` ALREADY runs two independent channels (`v2gen`
over `v2/operations.json`, and `s1gen` over `s1/callplans.json`), so a third is
an established shape, not a new mechanism.

If it is taken up, the executor's opinion is that categories A and B above want
SEPARATE channels rather than one catch-all: runtime intrinsics are stable ABI
entry points with fixed signatures and no macOS-version story, whereas AppKit
class dispatch has a thunk/vtable shape. Filing them together under one
"SwiftUI call" identity would repeat, in a new artifact, the category error
this plan was stopped for.

## Commands you will need

| Purpose | Command | Expected |
|---------|---------|----------|
| Regenerate specs | see `swiftui/generate.go` (likely `go generate ./swiftui/` — confirm) | `s1_callplans_gen.go` updated |
| Build | `go build ./swiftui/` | exit 0 |
| Default tests | `go test -count=1 -race -timeout 30m ./swiftui/` | ok |
| Oracle suite | `go test -count=1 -tags swiftuioracle -timeout 60m ./swiftui/` | ok |
| Counter example | `go test -count=1 -tags swiftuioracle ./example/swiftuicounter` | ok |

## Scope

**In scope**:
- `swiftui/generate.go` + its manifest input (extend the selected symbol set)
- `swiftui/s1_callplans_gen.go` (via regeneration only)
- The six files with raw Invoke sites (call-site conversion only)
- A new tripwire test, e.g. `swiftui/no_raw_invoke_test.go`

**Out of scope**:
- `swiftcall` — if a site cannot be expressed as a `Plan`, that is a STOP,
  not a license to extend Plan here.
- `swiftgen` — the swiftui generator (`generate.go`) is the in-package one.
- Behavior changes of any kind: same symbols, same argument values, same
  ownership; this is a notation migration.

## Git workflow

Current branch; stage and stop — no commits/pushes unless instructed.
Convert ONE FILE PER LOGICAL UNIT so each stage is independently green.

## Steps

### Step 1: Inventory and order

`grep -n 'swiftcall.Invoke' swiftui/*.go | grep -v _test` — confirm the 22.
Convert in ascending risk order: `vstack_copy` (2) → `swiftui` (3) →
`button` (1) → `foreach` (3) → `host` (5) → `binding` (8). After EACH file:
full verify battery (commands table).

### Step 2: Per-site conversion

For each site: identify the symbol, argument kinds, self/result registers
from the existing `Invoke` call; add the symbol to the generator's manifest;
regenerate; replace the site with `executeS1(spec, self, result, args, values)`.
Where an argument is a runtime-only pointer (trampoline addr, context,
metadata), pass it exactly as the existing call does — through args or the
`Hidden`/values mechanism — choosing whichever preserves byte-identical
register assignment per the spec's `Plan`. When in doubt about placement,
print both plans: the generated `Plan` fields must describe the same
placement the manual `[]swiftcall.Arg` produced.

**Verify per file**: build + default + `-race`; after `host` and `binding`
also run the oracle suite and the counter example.

### Step 3: Tripwire — NOT IMPLEMENTED; DEFECT RECORDED

> **DEFECT 2026-08-21: the tripwire as specified goes red on a legitimate call.**
>
> The rule below ("fails if `swiftcall.Invoke` appears outside
> `s1_call_darwin_arm64.go`") is already violated by a correct site:
> `swiftui/button_export_darwin_arm64.go:54`, inside `recordThread`, calls
> `swiftcall.Invoke(pthreadSelfAddr, 0, 0, nil)` to read the calling thread's
> identity for plan 004's thread witness.
>
> That site is STRUCTURALLY UNCONVERTIBLE, and not for want of trying:
> `pthread_self` is a libSystem C function resolved through `purego.Dlsym`, not
> a Swift symbol; `executeS1` resolves symbols via `a.rt.Symbol` and there is no
> `*App` receiver in `recordThread`; and `RequireMacOS` is meaningless for libc.
> It is disclosed here rather than quietly exempted — it was introduced by
> plan 004, by this plan's own executor.
>
> **Do not implement the tripwire until the exemption shape is settled.**
> Recommended narrowest fix, NOT implemented: an explicit allowlist of exactly
> one `file:function` pair — `button_export_darwin_arm64.go` / `recordThread` —
> carried in the test with the reason inline, plus a comment at the call site
> pointing back at it. Specifically NOT recommended: broadening the pattern
> (e.g. exempting all of `button_export_*.go`, or only matching
> `swiftcall.Invoke(` preceded by an `a.rt.Symbol` lookup). A broadened pattern
> silently permits the next unconverted site, which is the whole thing the
> tripwire exists to prevent. An allowlist that must be edited — and justified —
> to add an entry is the point.
>
> Also note: a tripwire whose exemption list is longer than its violation list is
> not a tripwire. With 22 unplanned sites recorded above as deliberate, this test
> cannot be written meaningfully until the owner rules on the second-channel
> question; otherwise it needs 23 exemptions on day one.

Add `swiftui/no_raw_invoke_test.go`: reads the package's non-test sources
(`os.ReadDir` + filter) and fails if `swiftcall.Invoke` appears outside
`s1_call_darwin_arm64.go`. This is the regression tooth.

**Verify**: `go test -count=1 -run 'RawInvoke' ./swiftui/` → pass; then
temporarily add a dummy `swiftcall.Invoke` reference in a scratch file to see
it fail; remove it.

## Test plan

- The existing oracle + mutation suites are the semantic net — they must be
  green after every file (this is why plan 001 must land first: those suites
  must be RUNNING, not skipping).
- New: the Step 3 tripwire.

## Done criteria

- [ ] ~~`grep -rn 'swiftcall.Invoke' … → 0`~~ → **UNREACHABLE under option (b).**
      The intersection of raw-site symbols with the admitted set is empty, so no
      site is convertible without enlarging a frozen denominator. Count remains
      23 (the plan's 22, plus `recordThread`). Reaching 0 requires the
      OWNER-PENDING second channel.
- [x] `s1_callplans_gen.go` NOT hand-edited — and not regenerated either:
      untouched, along with `internal/swiftuiprobe/testdata/s1/callplans.json`.
      Verified via `git status`.
- [x] No code changed, therefore no gate can regress. `go build ./...` exit 0
      and `go vet ./swiftui/` exit 0. Full suites not re-run for this plan
      because the tree is byte-identical to the post-004 state they were last
      run against — a re-run would measure nothing, so no green is claimed from
      one. (An earlier note here recorded `go build ./...` as broken by
      `scratch/accprobe`; that was another agent's in-flight work, deleted
      2026-08-21 19:45, and the reading predated the fix. Corrected rather than
      removed.)
- [ ] ~~Tripwire test present and green~~ → **HELD.** Would go red on
      `button_export_darwin_arm64.go:54`; exemption shape proposed, not
      implemented. See Step 3.
- [x] `plans/README.md` updated
- [x] The 22 sites recorded as deliberately unplanned, with category and reason
- [x] Option (a) written up as OWNER-PENDING with its precedent

## STOP conditions

- A site's placement cannot be expressed by `swiftcall.Plan` (e.g. a
  convention Plan has no field for) — STOP and report which site and which
  missing capability; extending Plan is a swiftcall design change above this
  plan's authority.
- Any oracle test goes red after a conversion — revert THAT file's
  conversion, report the site and the diff between manual args and generated
  plan; do not debug forward across more files.
- The generator manifest cannot express one of the symbols (e.g. it needs a
  descriptor/hidden form `generate.go` doesn't support) — report rather than
  hand-writing into the _gen file.

## Maintenance notes

- After this lands, a reviewer's rule for swiftui is simple: new Swift calls
  go through a generated spec; `swiftcall.Invoke` in a diff is a red flag the
  tripwire enforces.
- The Binding conversions interact with plan 004's locking (same functions):
  rebase carefully if 004 landed while this was in flight.
- This plan deliberately does NOT unify swiftui's generator with swiftgen's
  planner — that is part of the deferred planner-extraction work (see
  plans/README.md deferred section).
