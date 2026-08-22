# The balance gate's discriminator: a floor over windows, not a bound on one

Date: 2026-08-19. Branch: main-pi-session.

`swiftgen.Balance` bounded the balanced loop's malloc-block growth with
`balancedGrowth > n/10` measured in a single window. On the host that has the
CoreAIDelegates image that line fired at zero leak, 29 runs in 30. This record
is the replacement and the evidence that chose its shape.

Two earlier records this rests on: the failure is not a leak (the bindings
release what they own, established three independent ways), and the growth the
old bound was reading is not a live allocation at all — `heap(1)`, walking every
zone, moved by 2 nodes across a window in which `BlocksInUse` moved by 2050,
while both instruments counted 20000 deliberately leaked strings exactly and
agreed to the block.

## Why the second bound is replaced and not deleted

`[PROVED]` Deletion was the alternative and the arithmetic rules it out. With a
partial leak of one block on a fraction `f` of cycles, and `c` the ambient chunk
residual:

    balancedGrowth ~= f*n + c          leakedGrowth ~= n + c'
    the differential fires when  f*n > n/2 + (c'-c)   ->  f > ~0.50
    the absolute bound fires when  f*n + c > n/10       ->  f > 0.10 - c/n

So the differential catches only a loop leaking on about half its cycles or
more — such a loop drives `balancedGrowth` up to the control's and leaves the
two indistinguishable, which is what that line is for. The absolute bound's
unique coverage is `0.10 < f < 0.50`: a binding that drops a block on one cycle
in ten. That is a real defect class, so the line earns its place.

`[PROVED]` And no constant can hold it on this row. `c` reaches 5634 and `n` is
20000, so `c/n` reaches 0.28 — larger than the 0.10 the line is trying to
resolve. The bound fires at `f = 0` before it can express any threshold.

## The shape the evidence chose

`[PROVED]` The chunks are not paid for by the cycles. Sampling every 100 cycles
across 20000, growth arrives in one to five discrete steps of exactly 512 or
1536, flat on both sides, at offsets that move run to run, with some runs
showing no step at all. Consecutive identical windows: `[4096 2048 2048 0 0 512
0 0 0 0 0 0]` — six of twelve are zero. A leak is present in every window,
because the cycles buy it.

So the discriminator is a floor over windows rather than a bound on one. Each
loop runs in `balanceWindows = 8` consecutive windows of `n/8` cycles and is
judged on the smallest growth it produced. Total work is unchanged: the old code
measured one window of `n` per loop, the new one measures eight of `n/8`.

The bound on the floor is `window/20`, which reddens at `f > 0.05` and so
reddens on the 1-in-10 leak named above with a factor of two in hand.

`swiftgen/verify.go` — `Balance`, `balanceWindows`, `floorGrowth`.

## The measurement on the row that chunks

`[PROVED]` H27 (`tmc2@10.0.76.103`), 30 isolated runs of the real
`TestStringOwnershipBalance` on `internal/coreaidelegates`, cross-compiled from
DEV: **pass=30 fail=0**. The same gate at the old bound was **pass=1 fail=29**.

`[PROVED]` And it still reddens there, which is the half a green cannot show. A
1-in-10 leak injected into the real binding loop — one extra unreleased
`swiftstring.FromUTF8` every tenth cycle, built as a throwaway binary and the
file restored — fails on H27 three runs for three:

    balanced loop grew the heap by 250 blocks in every one of 8 windows of 2500
    cycles, want under 125; per-window growth was [251 1786 251 251 251 251 250
    1786], and deliberately leaking grew it by 2500

Both signals are visible in that one list and separated by it. The floor is 250,
exactly `window/10`, present in every window: the leak. The spikes are
`1786 = 250 + 1536`, in two windows of eight: the chunk. The old shape summed
them and could not tell which it was reading.

## Teeth

`swiftgen/balance_darwin_test.go`, and they run on every darwin host including
the ones with no Swift image, because the leak they need is a C block that is
never freed rather than a Swift value.

- `TestBalanceRedensOnAFullLeak` — one block per cycle does not survive.
- `TestBalanceRedensOnAPartialLeak` — one block every ten cycles does not
  survive. This is the case that justifies the bound existing.
- `TestBalanceStaysGreenAcrossChunkedAmbientGrowth` — replays measured
  residuals `[5634 2048 0 3074 0 512 0 4612 0]` and must stay green. This is the
  tooth the old bound would have failed, and it is what makes this a change of
  shape rather than a number moved to fit a red.

`[PROVED]` Three mutations, each on a scratch copy, each reddening the case that
names it:

    floor -> max in floorGrowth      chunk tooth RED (the calibration fatals)
    balanceWindows 8 -> 1            chunk tooth RED: "2176 blocks in every one
                                     of 1 windows ... want under 400"
    window/20 -> window/2            partial-leak tooth RED (passes a leak)

The second mutation is the argument in one line: reduced to a single window, the
new code reproduces the old failure on the old numbers.

## The probe lands as the evidence

`internal/coreaidelegates/attributeprobe_test.go`, build-tagged
`darwin && ownershipprobe`, asserting nothing, no gate depending on it. It
carries the `heap`-versus-`BlocksInUse` pair *and* its leak calibration; the
calibration is not optional, because without it the +2 against +2050 is two
tools disagreeing rather than a measurement.

## Limits

`[LIMIT]` The code that allocates the chunks is still not named. `512 x ~24-32`
bytes is a region-sized quantum and allocator-internal region structure is the
surviving reading, but `malloc_zone_print` produced no output on that host and
`heap` attributes the residual to no bucket, so the two tools that could have
named it did not. Nothing in this change depends on that inference: the
discriminator keys on presence in every window, not on any chunk size.

`[LIMIT]` One chunking row. DEV never produced a chunk, so the H27 numbers have
no second host to confirm them on. The teeth are synthetic for exactly this
reason and do run on both.

`[LIMIT]` The floor answers a leak that is present in every window. A leak that
fires a few times per process, not per cycle, is below this gate and always was.

## Scope

`swiftgen/emit_shape.go:1729` emits this gate for every package with a String
binding, `:1685` at 200000 for Arrays and `:1778` at 5000 for hashed
collections, and `Balance` is also called directly by `swiftstring`,
`swifthashed`, `swiftclosure`, `swiftruntime` and `swiftobjc`. The change is to
all of them. No generated file changes: `Balance` is library code, and the
emitted call sites are untouched.

## Release commands

`[PROVED]` DEV `go test -count=1 ./...`: green, 98.1s.
`[PROVED]` DEV `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`:
`ok github.com/tmc/swiftgo/swiftgen 1153.053s`, exit 0.

## Changed expectations

`swiftgen/verify.go` — the balanced loop's bound changes from `n/10` on a single
window of `n` cycles to `window/20` on the floor of 8 windows of `n/8`. The old
value is not adjusted; the quantity it bounded is replaced by one that
distinguishes per-cycle growth from growth that merely occurred during the
cycles. The old bound's failure was measured (pass=1/30 at zero leak) and the
new one's success and failure are both measured on the same row.
