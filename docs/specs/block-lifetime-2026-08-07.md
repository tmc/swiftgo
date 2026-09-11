# The lifetime contract of a synthesised Objective-C block

Status: measured. macOS arm64. Companion note to `callbacks.md` §4.2.
Measured by `internal/objcblock` (`synth_darwin.go`, `helper_darwin.go`,
`synth_darwin_test.go`).

## What was built

A block literal allocated by `calloc`, with:

    offset  field       value
    0       isa         dlsym(RTLD_DEFAULT, "_NSConcreteMallocBlock")
    8       flags       BLOCK_HAS_COPY_DISPOSE | BLOCK_HAS_SIGNATURE
    12      reserved    0
    16      invoke      a C thunk that calls an //export'd Go function
    24      descriptor  the 40-byte five-word descriptor below
    32      capture     one word, standing in for a cgo.Handle

    descriptor (40 bytes)
    0       reserved    0
    8       size        40
    16      copy        C thunk -> //export goBlockCopyHelper
    24      dispose     C thunk -> //export goBlockDisposeHelper
    32      signature   "q16@?0q8"

No compiled Swift is involved. `_NSConcreteMallocBlock` resolves through
`dlsym` from a process linking nothing but libSystem, and `_Block_copy` and
`_Block_release` are called directly.

WITHDRAWN 2026-08-18 by D2b-2. This said the transition into Go goes through
cgo's `//export`, never a hand-written `crosscall2` call, and that this was not
a stylistic choice but a consequence of the attachment the cgo wrapper does.
`0df1112` ported this package to purego four days after this was written and no
`import "C"` remains anywhere in the repo. See `d2b2-objc-block-2026-08-18.md`.

## Measured results

**BLOCK_NEEDS_FREE, not the isa, decides what `_Block_copy` does.**
[PROVED]

    flags on the literal                     _Block_copy returns   copy helper runs
    HAS_COPY_DISPOSE|HAS_SIGNATURE           a new pointer         once
    NEEDS_FREE|HAS_COPY_DISPOSE|HAS_SIGNATURE the same pointer     never

Both literals carry `_NSConcreteMallocBlock` as their isa. Setting the isa is
therefore not sufficient to make the runtime treat a block as heap-resident;
`BLOCK_NEEDS_FREE` is what it tests. Without that bit the runtime promotes:
allocates a fresh block, copies the literal into it, and calls the descriptor's
copy helper. With it, `_Block_copy` is a retain in place and the copy helper is
unreachable.

**The copy helper is called once, on promotion only — not per retain.**
[PROVED]

Observed across `copy, copy, release, release` on a promotion-shaped block:

    step                    copy helper   dispose helper   flags & 0xffff
    after copy #1           1             0                2
    after copy #2           1             0                4
    after release #1        1             0                2
    after release #2        1             1                (freed)

So helper invocations do **not** track the retain count. The copy helper fires
exactly once, at the stack-to-heap transition; the dispose helper fires exactly
once, when the count reaches zero.

**The retain count steps by two, not by one.** [PROVED]

A freshly promoted block reads 2, one retain takes it to 4, one release returns
it to 2. `callbacks.md` §4.2 says the low half of flags (`0xffff`) is a retain
count, which is true of the field but not of its units: the bottom bit is a
separate deallocating flag and the count occupies the bits above it. This was
found by a test that predicted 1, 2, 1 and failed. The specification's table is
not wrong, but a reader who takes "retain count" literally and compares against
1 will be surprised.

**The runtime copies the literal before calling the copy helper.** [PROVED]

At the moment the copy helper runs, the capture word is already present at
offset 32 of `dst`. A handle-duplicating copy helper can therefore read the
handle out of `dst` and does not need `src` to find it. The helper receives
`(dst, src)` in that order, with `src` the original block and `dst` the
runtime's new allocation.

**`invoke` receives the block as argument zero.** [PROVED]

Entered through the literal's own `invoke` slot from C, the callee recovers its
capture word at offset 32 from the pointer it was passed and returns a value
derived from it. This is the context word the bare C-convention tier lacks, and
it is what would carry a `cgo.Handle`.

**Copy and dispose run on foreign threads.** [PROVED as written; NARROWED]

A `_Block_copy`/`_Block_release` pair executed on a thread created by
`pthread_create` delivers both helpers into Go, and `pthread_self` inside each
helper equals the worker's identity, not the test's. NARROWED 2026-08-18: under
the cgo code that also proved entry from an UNATTACHED thread; after `0df1112`
the start routine is a purego callback. D2b-2 re-measured it without cgo.

**`_Block_release` on a block without BLOCK_NEEDS_FREE is inert.** [INFERRED]

Not directly asserted. It is consistent with everything observed — the
promotion-shape original is freed by the test's own `free`, and no dispose
helper was logged for it — but no test releases an unpromoted block and checks
that nothing happens. Anyone relying on this should measure it.

## Consequences for the block tier

A Go-synthesised block carrying a handle should set `BLOCK_NEEDS_FREE` from the
start and be heap-allocated by swiftgo itself. Then:

- `_Block_copy` never duplicates it, so no handle duplication is needed and the
  copy helper slot, while it must be non-null for the flag to be honest, is
  never entered.
- The handle is deleted exactly once, in the dispose helper, when the last
  release lands.
- That dispose can arrive on any thread at any time, so the deletion must go
  through an entry the runtime can attach a thread for. WITHDRAWN 2026-08-18:
  this said `//export`; `purego.NewCallback` does it, measured by D2b-2.

The alternative — omitting `BLOCK_NEEDS_FREE` and duplicating the handle in the
copy helper — also works mechanically, but it means swiftgo's block can be
cloned without swiftgo's participation, and the original still needs its own
disposal path. It is the worse contract.

## Not measured

- Whether `_Block_copy` of an already-promoted block can ever re-enter the copy
  helper under concurrent pressure. Only the single-threaded sequence was run.
- `BLOCK_HAS_STRET`. No block this suite can write sets it.
- Behaviour when a block is passed to a real Apple API that stores it. Every
  copy and release here was issued by the test.
- amd64. Every number above is arm64.

## Mutation record

Each test was checked by introducing a defect and confirming the suite went
red, then restoring from a copy under `~/tmp/claude-tmp/`.

    mutation                                              result
    captureOffset 32 -> 24                                RED (layout, invoke, copy)
    copy helper stops calling into Go                     RED (copy, retain, foreign)
    dispose helper stops calling into Go                  RED (retain, foreign)
    invoke entered with block+8 instead of block          RED (invoke, all rows)
    foreign-thread work run inline on the caller          RED (foreign)
    descriptor.size 40 -> 32                              RED (layout, copy)
    blockNeedsFree 1<<24 -> 1<<23                         RED (copy, heap row)

<!-- AMENDMENT 2026-09-11: the measurement code named in the header moved out of
the module. It was parked under attic/packages/objcblock some time after this
record was written -- the header still gives the pre-park path -- and on
2026-09-11 the attic left main entirely, along with the Swift-translator tree it
sat beside. It is preserved whole on branch parked, at c4dd7a5, and nowhere else.

The three names in the header therefore no longer resolve against this tree, and
speclint scores them as bare names. That is the correct reading: the files are
not here. The record is not corrected, because it was true when written and its
line count is load-bearing for citations into it. Read it against branch parked. -->
