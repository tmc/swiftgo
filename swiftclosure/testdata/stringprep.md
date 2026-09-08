# Escaping String getter preparation

These private fixtures isolate install/read/clear for two escaping String
getters. They are not generated consumer support or a production bridge.
The Go and assembly probe requires the `swiftstringprobe` build tag.

On Apple Swift 6.3.3, arm64 macOS 26.6.2, language mode 5,
`-Onone`, library evolution, and module name `stringprep`:

- SIL closure: `@callee_guaranteed () -> @owned String`.
- LLVM reverse call: `call swiftcc { i64, ptr } %fn(ptr swiftself %context)`.
- Result: direct x0/x1; context: x20. This getter does not use x8.
- `watchString(UnsafePointer<String>, Int) -> UInt`: swiftcc pointer x0,
  slot x1, scalar result x0, no hidden operands.
- `ownerAlive(Int) -> Bool`: swiftcc slot x0, scalar result x0.

The private trampoline adapts the existing escaping context registry through
purego's callback entry. It returns a valid empty String on revocation or panic.
The weak witness borrows the exact live String and requires its native storage
classification. It never bridges String to AnyObject or reads a freed pointer.
Unsupported representations stop the experiment; this is not a general owner API.

Calibration executed a real String VWT copy with identical owner identity:
dropping one ownership unit left both weak witnesses live; dropping the final
unit cleared both. Two independently constructed callback results then had
distinct owners. Releasing A cleared A while B remained live; releasing B
cleared B. Omitting A's release left A live even after B's release; repair
cleared A. Closure context cleanup is checked separately.

| Arm | Exit | Semantic mismatches | Ownership mismatches |
| --- | --- | --- | --- |
| fixed | 0 | 0 | 0 |
| null (same implementation) | 0 | 0 | 0 |
| alternate getter | 1 | 7 | 0 |
| omitted result release, repaired | 1 | 0 | 1 |

Every arm passed calibration and completed 17 reads, 17 releases (including
repair), 16 callbacks, and three context destructions. Content cases include
empty, ASCII, Unicode, embedded NUL, heap-backed, and changed-after-install
values, with Go GC between cases. The two failing arms are intentional controls.

Reproduce from the checkout, using a persistent scratch directory:

```sh
probe="$HOME/tmp/swift-string-probe"
mkdir -p "$probe"
swiftc -language-mode 5 -Onone -enable-library-evolution -module-name stringprep \
  -emit-library swiftclosure/testdata/stringprep.swift \
  swiftclosure/testdata/stringowner.swift -o "$probe/libstringprep.dylib"
GOWORK=off CGO_ENABLED=0 TMPDIR="$probe" go test -tags=swiftstringprobe \
  -c -o "$probe/stringprobe.test" ./swiftclosure
cd swiftclosure
TMPDIR="$probe" SWIFTGO_STRING_LIBRARY="$probe/libstringprep.dylib" \
  SWIFTGO_STRING_MODE=fixed "$probe/stringprobe.test" \
  -test.v -test.run='^TestStringPreparation$' -test.count=1 -test.timeout=2m
```

Repeat with `null`, `alternate`, and `omit-release`. The last two must exit 1
with the named ordinary mismatch and complete work, rather than crash or skip.

Current compiler output and raw results:
`~/tmp/swiftgo-string-callback/68F50858-owner/`.
The earlier default malloc-zone observer was blind (held-result delta zero);
its historical HOLD remains in `~/tmp/swiftgo-string-callback/68F50858-prep/`.
This weak-owner experiment supersedes that observer for these pinned inputs.
Generated S0 and setter/Binding/TextField work remain outstanding.
