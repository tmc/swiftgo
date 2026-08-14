# S5 local re-verification

This re-runs the exact runner gate from
[`s5-compatibility-handoff-2026-08-13.md`](s5-compatibility-handoff-2026-08-13.md),
re-checks whether a second runtime is reachable, and — unlike the earlier
attempt recorded here — performs the physical Add/Reset/Quit/teardown
checklist. Doing so found and fixed a real crash that no automated gate in
this repository could see. [PROVED unless marked otherwise]

## Host identity

Checkout at HEAD `71a433ea13514168e2bff72e41b8cf148994eedf` plus the fix
described below. [PROVED]

```text
sw_vers: macOS 26.6.1, build 25G76
uname -m: arm64
hostname: m4max.local
go:      go1.26.3
```

This is the same physical machine and OS build recorded in
`s5-compatibility-handoff-2026-08-13.md` and `final-audit-2026-08-13.md`, not
a second runtime. [PROVED]

## Second-runtime check

[PROVED] `~/.ssh/config` lists three machine-name hosts on private/local-net
addresses: `mac2` (10.0.18.249), `mac2-rdma` (169.254.240.246, loopback alias
of `mac2`), and `vm1` (192.168.64.7). Each was probed read-only with
`ssh -o BatchMode=yes -o ConnectTimeout=5 <host> 'sw_vers; uname -m'`; all
three timed out at the TCP layer (`Operation timed out`), i.e. unreachable
from this workspace's network, not merely unauthenticated. Two further SSH
hosts (`prime`, `spark`) are remote Linux root servers and are out of scope:
`compatibility.md` states `Target: macOS arm64 measured; amd64 unmeasured`,
and S5 is specifically a macOS version/runner question.

[PROVED] No second macOS runtime is reachable from this workspace today.

## The physical checklist found a crash

[PROVED] Driving the real interactive `example/swiftuicounter` — not
`SWIFTUICOUNTER_SMOKE=1` — through the macOS accessibility API and clicking
"Add entry" segfaulted the process every time:

```text
SIGSEGV: segmentation violation
PC=0x19cb5c3dc addr=0xfffffffffffffff8
swiftui.msgSend                 swiftui/host_darwin_arm64.go:123
swiftui.(*Host).Replace         swiftui/host_darwin_arm64.go:358
main.(*model).rebuild           example/swiftuicounter/main_darwin_arm64.go:418
main.(*model).root.func1        example/swiftuicounter/main_darwin_arm64.go:361
```

[PROVED] `go test -count=1 -tags swiftuioracle ./example/swiftuicounter`
drives the identical `Replace` path and passes. It calls `pressAdd` from Go
rather than letting AppKit dispatch a press, and nothing in the suite attaches
an accessibility client, so the suite cannot reach the state that crashes.
This is exactly the gap the physical checklist exists to cover.

### Root cause

[PROVED] The Go stack was misleading: the fault is not in `Replace`, in the
nested run loop it pumps, or in callback re-entrancy. Under lldb the native
stack is SwiftUI's accessibility teardown:

```text
ValueWitnesses<OpaqueExistentialBox<1>>::destroy          <- ldr x16, [x17, #-8]
Swift._DictionaryStorage.deinit + 568                     <- cbnz x27
destroy value witness for SwiftUI.AccessibilityAttachment
SwiftUI.AccessibilityNode.__ivar_destroyer
SwiftUI.AccessibilityNode.updateChildren(_:)
SwiftUI.NSHostingView.layout()
```

[PROVED] At the fault, `x27 = runtime.mheap_+98496` — a Go runtime address
sitting in the register `_DictionaryStorage.deinit` uses as its bucket cursor,
which is why it then destroys a bogus existential.

[PROVED] AAPCS64, which Swift follows, makes `x19`–`x28` callee-saved. The Go
assembler materialises the address of a Go global through `R27`: in
`swiftui_trampolines_darwin_arm64.s`, `MOVD ·buttonActionCallback(SB), R9`
assembles to `ADRP → R27` plus a load. Every trampoline that named a Go global
then *tail jumped* to the callback, so it returned to Swift with a Go address
in `x27` and no chance to restore it. Disassembly of the shipped binary:

```text
buttonContextDestroyTrampoline:
	MOVD R20, R0
	ADRP 1368064(PC), R27      <- clobbers a callee-saved register
	MOVD 336(R27), R9
	JMP (R9)                   <- returns to Swift without restoring it
```

The same shape was present in `vstackCopyTrampoline`,
`anyViewCallbackTrampoline`, `buttonActionTrampoline`,
`foreachContentTrampoline`, `foreachKeyedContentTrampoline`,
`foreachContextDestroyTrampoline`, and `bindingContextDestroyTrampoline`. The
register-shuffling trampolines that name no global (`bindingGetTrampoline`,
`bindingSetTrampoline`, `boolBindingGetTrampoline`,
`boolBindingSetTrampoline`) never touch `R27` and were correct.

[INFERRED] The damage is unbounded and non-local: it lands wherever Swift
happens to hold a live value in `x27` across a call into swiftgo. It surfaced
here only because SwiftUI's accessibility teardown keeps a cursor there, and
that teardown only runs when an accessibility client is attached — so the bug
was invisible to a headless test suite while corrupting the Swift runtime in
every real interactive session.

### Isolation

[PROVED] A standalone probe replaced an `NSHostingView` root in a loop while
walking its own accessibility tree, with no Go callback on the stack. Results,
each configuration run at least twice:

| Configuration | Result |
| --- | --- |
| `Text` / `HStack` / `VStack` roots, no `Button` | clean, 42+ replaces |
| root containing a `Button` | crash within 3 replaces |
| `Button` built with a null closure context | clean, 42+ replaces |
| `Button` whose context destroy is a no-op | clean, 42+ replaces |
| growing root, press delivered via `AXPress` | crash on first press |
| all of the above, after the fix | clean, 34–44 replaces |

[PROVED] The crash needs a `Button` (the only view whose teardown re-enters Go
through a trampoline, from inside `_DictionaryStorage.deinit`) and an attached
accessibility client. It does not need a callback on the stack, a growing
tree, or a real mouse event; those change only how quickly it fires.

[PROVED] Guard Malloc (`libgmalloc`) did not move the fault, and the corrupt
block lies in `MALLOC_SMALL`, not the Go heap: the corruption is a clobbered
register, not a use-after-free or Go memory handed to Swift.

### Fix

[PROVED] `swiftui/swiftui_trampolines_darwin_arm64.s` now routes every
global-naming trampoline through a `CALLBACK` macro that saves `R27`, calls
rather than jumps, and restores `R27` before returning. The reasoning is
recorded in the file so the tail jump is not reintroduced as a
"simplification".

[PROVED] The Button closure-context metadata was audited against ground truth
while chasing this, by compiling a Swift closure and reading the emitted
`swift.full_boxmetadata`: `{ destroy, valueWitnesses, kind 1024,
offsetToFirstCapture 16, captureDescriptor }`, allocated with
`swift_allocObject(metadata+16, 32, 7)`, destroyed by a `swiftself` function.
swiftgo matches on every field and on both calls. The null value-witness slot
is what swiftc emits too. Only the capture descriptor differs, and it is not
load-bearing: with the register fix in place, nulling it changes nothing
(clean, 42 replaces, twice). No change was made there; the measured layout is
now documented in `swiftui/button_darwin_arm64.go`.

### Regression test

[PROVED] `TestTrampolinePreservesX27` in
`swiftui/trampoline_registers_darwin_arm64_test.go` calls a trampoline through
purego — so the callback runs on a real C-to-Go transition, as in production —
with a sentinel in `R27`, and asserts the sentinel survives. It runs in the
default suite, needs no window and no accessibility client.

[PROVED] Mutation check: restoring the original
`MOVD ·buttonActionCallback(SB), R9; JMP (R9)` makes it fail with
`R27 after trampoline = 0x102556000, want 0x5eedc0de5eedc0de`; the fixed
trampoline passes.

## Physical operator checklist: performed

[PROVED] Run against `go run ./example/swiftuicounter` with the fix in place,
every step driven through the accessibility API and read back from the
accessibility tree, not asserted from Go:

| Step | Observed |
| --- | --- |
| Add entry | `Entries: 1`, row `1. Entry 1` |
| Add entry | `Entries: 2`, rows `1. Entry 1`, `2. Entry 2` |
| Reset | `Entries: 0`, no rows |
| Add entry after Reset | `Entries: 1`, row `1. Entry 1` |
| Quit | window gone, process exited, no crash output |

[PROVED] Teardown is clean: the process left no stack trace and no non-zero
exit, and no `swiftuicounter` process remained.

[INFERRED] One cosmetic gap is unchanged and not a defect in the library: the
window settles to an auto-fit size around 209x81 driven by `NSHostingView`'s
intrinsic content size, so lower entry rows can be clipped, even though
`sizeWindow` asks for 420x420 and a debug read-back confirms the frame is set
to `{W:420 H:452}` before layout shrinks it. All content is present in the
accessibility tree and reachable; this is a sizing polish item for the
example, not a correctness one.

## Runner gate readback

[PROVED] Every command exited 0, re-run after the fix; full output retained
under `~/tmp/swiftgo-s5-reverify-20260814/`.

```text
go build ./...                                      PASS
CGO_ENABLED=0 go build ./...                        PASS
go test -count=1 ./...                              PASS
go test -count=1 -tags swiftuioracle ./swiftui/     PASS (66.884s)
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
                                                     PASS (45.213s)
go vet ./swiftui/                                   PASS
```

[PROVED] The S3 23-operation execution artifact was regenerated with the
command recorded in `s3-execution-2026-08-13.md` and reread:

```text
$HOME/tmp/swiftgo-s5-reverify-20260814/s3-execution-20260814.json
operations: 23
oracle_pass: 23
mutation_pass: 23
go: go1.26.3
os/arch: darwin/arm64
```

The toolchain minor version moved from `go1.25.0` (2026-08-13 record) to
`go1.26.3`; every gate above still passed under the newer toolchain. [PROVED]

## Verdict

[PROVED] The physical Add/Reset/Quit/teardown checklist is performed and
passes, and it earned its place: it caught a register-ABI defect that
corrupted the Swift runtime in every interactive session and that no gate in
this repository could observe. That defect is fixed, and the fix is pinned by
a test in the default suite.

[PROVED] S5 remains `BLOCKED` on one reason rather than two: no second macOS
runtime is reachable from this workspace, so the claim of support beyond
macOS 26.6.1 arm64 on this one machine is still unmeasured.

[INFERRED] The register-clobber finding is a reason to widen, not relax, the
compatibility evidence: it was a real defect on the *measured* configuration
that only physical interaction exposed, so a second runner should run the
physical checklist too, not just the automated gate.
