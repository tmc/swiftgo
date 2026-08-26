# Receiver-fabrication probe — RUN RECORD (instruments 98711CB8, 2026-08-24)

Preregistration: `~/tmp/agent-collab/swiftgo/20260824-F2923D7E-receiver-fabrication-prereg.md`
(records F2923D7E). Target claim:
`docs/specs/post-plan013-counterfactuals-2026-08-22.md:74-77` [PROVED]
"an owning receiver cannot be fabricated when the framework exposes no public
construction path."

Run log: command + HEAD per §8/A3.
- Repo HEAD at run time: `a4009fb` (main-pi-session).
- Enumeration sources: `xcrun dyld_info -exports` over
  `/System/Library/Frameworks/SwiftUI.framework/SwiftUI` (19,483 lines) and
  `/System/Library/Frameworks/Foundation.framework/Foundation` (15,512 lines);
  32,903 mangled symbols demangled with `swift-demangle`.
- Type list REGENERATED from census JSON
  (`docs/specs/receiver-dependency-counterfactuals-2026-08-22.json`,
  `no_usable_initializer.types`): 23 types total, 19 with
  `initializer_candidates == null`. **Count assertion passed (19 == 19).**
- Match predicate: demangled export contains `<module>.<nominal>.init(`.
- Artifacts: `~/tmp/instruments-scratch/receiver-sweep/{all.syms,all.demangled,p1-results.json}`.

## VERDICT: P1 REFUTED for 1 of 19 types — EARLY STOP, paging per preregistration

```
types with resolvable init-shaped exports: 1
HIT SwiftUI.SpatialEventCollection 1
    _$s7SwiftUI22SpatialEventCollectionVACycfC
```

Demangled (verified):

```
$ echo '_$s7SwiftUI22SpatialEventCollectionVACycfC' | xcrun swift-demangle
SwiftUI.SpatialEventCollection.init() -> SwiftUI.SpatialEventCollection
```

`dyld_info -exports` output IS the exported-symbol table (the `nm -gU`
equivalent for cached dylibs), so this symbol resolves and is public ABI: a
no-argument allocating initializer `SpatialEventCollection.init()`.

**The source record's premise fails for SpatialEventCollection**: a public
construction path EXISTS in the framework exports, invisible to interface
reading because the parsed `.swiftinterface` declares no initializer while
the compiled module exports one. The [PROVED] "owning receiver cannot be
fabricated" claim does not hold for this type; its rows return to the refusal
population with a named construction route (`init()`, dlsym-resolvable,
callable through the existing harness).

The other 18 types: zero init-shaped exports found — consistent with the
interface reading, now upgraded from inferred to enumerated absence FOR THE
SYMBOL SURFACE ONLY.

## Not established

- P2 (ObjC runtime selector check) NOT RUN — early-stop fired first per the
  preregistration's own rule. All 19 are Swift structs (mangle `V`/`O`),
  so ObjC construction paths were unlikely, but unlikely ≠ checked.
- Whether `init()` on SpatialEventCollection yields a USABLE owning receiver
  (constructibility ≠ semantic validity for the receiver stage). That call is
  lane-classified separately per the preregistration's escalation clause and
  was not made.
- Foundation coverage caveat: if any of the two Foundation types
  (IndexSet.RangeView) have inits in a swift overlay dylib outside
  Foundation.framework, my enumeration missed it; only the two framework
  binaries listed above were swept.

---

## ADDENDUM 2026-08-24 (instruments): P2 leg completed — no ObjC construction paths

The early-stop halted the symbol sweep before P2; P2 is now run separately
(untagged, `objc_lookUpClass` / `class_copyMethodList` over bare, module-
qualified, and dot-stripped names for all 19 types):

```
P2 DONE objc-class-hits=0 of 19
```

No ObjC class exists under any of the 19 names, so no `+new`/`init`-family
selector exists either. **P2 HOLDS.** Script:
`~/tmp/instruments-scratch/receiver-sweep/p2-objc.swift`.

Combined state: P1 refuted for SpatialEventCollection only (correction banner
`d4e8a0e`); the other 18 now hold BOTH enumerated Swift-symbol absence AND
absent ObjC construction paths — the strongest absence short of a fabrication
attempt. The preregistration's residual is fully closed.

---

## ADDENDUM 2 2026-08-24 (instruments): MY OWN P1 SWEEP USED THE WRONG SLICE — the refutation INVERTS on arm64

Caught during the escalation leg. `xcrun dyld_info -exports` defaults to ALL
architectures; its first output block was labeled `[arm64e]`, and:

```
$ xcrun dyld_info -arch arm64  -exports …/SwiftUI | grep -c SpatialEventCollectionVACycfC → 0
$ xcrun dyld_info -arch arm64e -exports …/SwiftUI | grep -c SpatialEventCollectionVACycfC → 1
```

The on-disk framework stub contains ONLY an arm64e slice
(`dyld_info -arch arm64` refuses: "does not contain specified arch(s)").
So my P1 sweep enumerated **arm64e exports**, not the arm64 surface that
swiftgo builds for and runs as.

Ground truth for arm64 is dlsym from an arm64 process, which is what the
escalation-leg test now does
(`swiftui/s2_spatial_init_probe_darwin_arm64_test.go`,
`TestArm64SliceInitSweep`):

```
ABSENT  SpatialEventCollection                _$s7SwiftUI22SpatialEventCollectionVACycfC
ABSENT  ScrollTransitionConfiguration         _$s7SwiftUI30ScrollTransitionConfigurationVACycfC
ABSENT  PrimitiveButtonStyleConfiguration     …VACycfC
ABSENT  RenameAction / ResetFocusAction / _FocusSystem / _ScrollViewProxy / PresentationSizingRoot …
```

**Consequences, stated plainly:**

1. My refutation of the banner (`d4e8a0e`) INVERTS on arm64: the
   `init()` route exists only in the arm64e slice. On the architecture this
   project targets, SpatialEventCollection has no resolvable construction
   path via this symbol. The original record's [PROVED] premise SURVIVES on
   arm64 for this type — my correction banner needs a further banner.
2. The "18 types enumerated absence" claim is ALSO weakened: it was absence
   against arm64e exports. Absence on arm64e does not prove absence on arm64;
   the arm64-slice enumeration must be redone by a method that can see the
   loaded cache's arm64 export surface (dlsym-per-candidate works for
   hand-built mangles, as demonstrated, but nested-type mangles are
   unverified).
3. Instrument lesson, same family as every finding this tab has produced:
   **an enumeration tool's default view is a claim about architecture, and I
   did not check which slice it read.** The demangle verified fine — content
   was right, provenance was wrong.

Per the preregistration's own falsifier ("p1-results.json or demangle
disagreeing voids the banner"): p1-results.json now disagrees with reality on
arm64, so the banner voids exactly as designed. This addendum is the page.

---

## ADDENDUM 3 2026-08-24 (instruments): proper arm64 re-enumeration — 18/18 absence CONFIRMED, SpatialEventCollection sole export

Method that closes the f5d3175 re-opened claim: generated candidates (no
hand-typed length arithmetic), three kind suffixes (V/O/C), flat and
one-level-nested shapes, dlsym'd from the live arm64 process inside a Run()
context, underscore-free linker names.

```
SUMMARY present=1 of 19 types (any kind)
PRESENT SwiftUI.SpatialEventCollection  $s7SwiftUI22SpatialEventCollectionVACycfC
(all others ABSENT)
```

The arm64 runtime's visible export surface agrees exactly with the arm64e
stub enumeration: SpatialEventCollection is the only one of the 19 with an
exported allocating initializer; the other 18 have none in either slice.
Combined with P2 (no ObjC paths), the 18 hold strongest-form absence on both
surfaces. Probe committed as e87dde7 + follow-ons in the instruments clone.
