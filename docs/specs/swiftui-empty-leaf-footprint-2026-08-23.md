# Empty-leaf footprint evidence for Circle.init/EmptyView.init — 2026-08-23

Author: path-a session (7A91760B). Concerns commit `080ea06` (landed on
main-pi-session as `cdcb6c2`), "swiftui: bind Circle.init and EmptyView.init
as S1 leaves", written at baseline 47 calls / 24 lookups / 40 operations.
Trigger: adversary review ruled the commit PARTIALLY CONFIRMED — the deleted
`s1ZeroSizeLeaf` size assertion was dead weight for construction, but the
zero-size premise it had guarded moved into the plan encoding
(self:none/result:none) as an authoring-time assumption with no recorded
measurement. This record separates what was measured from what was assumed.

## What was actually measured for Circle and EmptyView (fresh, at commit time)

1. **Caller IR** (`~/tmp/swiftgo-s1-probe/probe-patha.ll`, emitted with
   `xcrun swiftc -emit-ir -Onone -target arm64-apple-macos26.0`; probe source
   `probe-patha.swift` declares one function per candidate and calls each
   initializer):
   - line 37: `call swiftcc void @"$s7SwiftUI6CircleVACycfC"()`
   - line 53: `call swiftcc void @"$s7SwiftUI9EmptyViewVACycfC"()`
   Both are zero-argument, zero-result direct swiftcc calls: no sret, no self,
   no argument registers. The `declare` lines (41 and 57 respectively) confirm
   the same signature out-of-line.

2. **Export presence** (`xcrun dyld_info -exports
   /System/Library/Frameworks/SwiftUICore.framework/SwiftUICore`, 46111 lines):
   - `_$s7SwiftUI6CircleVACycfC` → 1 hit; `_$s7SwiftUI9EmptyViewVACycfC` → 1 hit
   - positive control `_$s7SwiftUI9RectangleVACycfC` → 1 hit
   - fabricated negative `_$s7SwiftUI99FabricatedS1Symbol` → 0 hits
   Note recorded then and repeated here: these symbols live in SwiftUICore's
   export trie only; SwiftUI.framework's own exports (19483 lines) contain
   even the Rectangle control zero times. Resolution is by SwiftUICore
   re-export under the SwiftUI mangled module name.

3. **Interface reading** (SwiftUICore.swiftmodule/arm64e-apple-macos.swiftinterface):
   line 10342 `@frozen public struct Circle : SwiftUICore.Shape` with
   `@inlinable public init() {}`; line 13838 `@frozen public struct EmptyView :
   SwiftUICore.View` with `@inlinable public init() {}`. Frozen + no stored
   properties in either declaration body.

## What was NOT measured for Circle and EmptyView — stated plainly

The commit message's phrase "on the measured Rectangle.init() footprint"
means the PLAN-SHAPE precedent was inherited from RectangleInit, whose
lowering was measured by earlier work and was not re-measured for this
commit. The fresh measurements above cover symbol identity and calling
convention; they do NOT include a runtime layout measurement of the
constructed values.

Specifically: the claim that a constructed Circle or EmptyView occupies
zero bytes was licensed at commit time only by (a) the pre-existing
`s1ZeroSizeLeaf` assertion (`typ.Layout().Size != 0` refusal), which had
passed green in earlier tagged runs but which that same commit deleted, and
(b) the frozen-empty-struct interface reading in item 3. No fresh runtime
`Layout().Size` observation for Circle or EmptyView was recorded as part of
`080ea06`. That is the gap the adversary named, and this record does not
retroactively close it by prose.

## Closure

Commit `93de85f` (this slice) adds the plan-driven guard to
`leafView`: any plan with `IndirectResult == false` and `Result.Kind ==
ResultNone` now refuses construction when the resolved type's layout size is
nonzero, converting the previously silent mis-lowering case into a clean
refusal. The predicate is plan-driven, so future empty-struct leaves inherit
the check with no schema, generator, or classifier change. The guard's teeth were demonstrated red-first in a scratch copy
before landing (see the slice deliverable for the run). Scope caveats carried
from the adversary verdict:

- The guard runs inside the tagged oracle window, exactly like its
  precedents (`swiftui/leaves_darwin_arm64.go:23` Image size = 8;
  `swiftui/hstack_darwin_arm64.go@67aa5e81f605:71` Spacer size = 9). It creates NO
  untagged witness: an untagged build neither executes nor checks it.
- It is a refusal, not a proof of correct lowering: it catches a nonzero-size
  type bound to an empty-leaf plan, not every conceivable mis-lowering.

## Teeth: red-first demonstration and why the marker is unique

The guard was seen to fail BEFORE landing, in scratch copies of this tree:

- **Null control** (`~/tmp/patha-scratch-null`, byte-identical unmutated
  copy): `go test -count=1 -tags swiftuioracle ./swiftui -run
  '^TestCircleOracle$'` → PASS (1/1 by PASS-line count), exit 0.
- **Mutant** (`~/tmp/patha-scratch`, identical except `Circle()` binds
  `s1TypeSpacer` — the measured 9-byte Spacer type — to the empty-leaf
  `CircleInit` plan): same command → `--- FAIL: TestCircleOracle`, exit 1,
  failure text `swiftui: Circle size = 9, want 0`. The red is therefore a
  delta attributable solely to the mutation, not a broken copy.

The failure marker itself is attributable to the new guard alone: grep for
the literal `want 0"` across all non-test Go files in this repo finds exactly
two sites — `swiftui/leaves_darwin_arm64.go:80` (this guard) and an unrelated
counter message in `example/swiftuicounter/main_darwin_arm64.go:289`. No
pre-existing size check can produce this failure text. The mutation was made
in the wrapper call site only; the generated plan, schema, and generator are
untouched in both copies.

Predicate population at landing time, re-derived by jq over callplans.json
(self == "none", indirect_result false or absent, result.kind == "none"):
exactly RectangleInit, CircleInit, EmptyViewInit — matching the adversary's
scoped count of three.

## Falsifier

Re-derive items 1–2 from the retained probe files; re-run
`go test -count=1 -tags swiftuioracle ./swiftui
-run '^(TestCircleOracle|TestEmptyViewOracle)$'`. If the interface gains a
stored property to either struct while the plan stays self:none/result:none,
the new leafView guard must go red with "size = N, want 0"; if it does not,
this record and the assertion are both wrong.
