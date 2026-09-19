# The footprint discriminator reaches the hand-rolled gates

2026-09-19. Extends `balance-discriminator-2026-08-19.md`, which changed how
`swiftgen.Balance` separates a leak from the host's allocator but scoped itself
to `Balance`'s callers. Seven gates measured their own footprint by hand and
were never in that scope. All seven carried the shape the earlier spec had
already refuted, and one of them reddened.

## The gap was a scope line, not a decision

The 2026-08-19 spec's Scope section lists the callers of `swiftgen.Balance`:
`swiftgen/emit_shape.go` at three cycle counts, and direct calls from
`swiftstring`, `swifthashed`, `swiftclosure`, `swiftruntime`, `swiftobjc`.
Nothing in it excludes the hand-rolled gates; they simply are not callers, so
the sweep that found the callers did not find them. The fix landed in one place
and the same bug stayed in seven others.

## The red, and what it was

`TestURLQueryMethodsOwnership` reddened only inside a full `./swiftgen/` run:

    zz_querymethods_balance_test.go:38: semantic mismatch:
      persistent balanced windows=[512 1301 512], rejected=-1 leaked=3000

Green 3/3 run alone, and green 1/1 alone at a clean HEAD worktree. The values
are 512-aligned: that is the allocator's chunk quantum, not a leak. The gate
used `const windows=3` and required every window to exceed `n/10` = 300, which
512 does three times over.

The load that produced it is identified, not inferred. Two agent sessions share
this host; the reddening run overlapped another session's uploads, and the same
package ran 1614s against 711s on the two occasions, a 2.27x wall-clock spread
with no code difference. An earlier framing of this as "a far more contended
host" was wrong in a way worth recording: there is one host, and the contention
was self-inflicted and reproducible on purpose.

## The population, and how one member was nearly missed

Six gates were found by grepping the bound's spelling, `n/10`. The seventh,
`swifthashed/optionalresourcekey_darwin_arm64_test.go`, spells its bound as a
literal `64` and a sweep keyed on `n/10` cannot see it. Re-running the sweep on
the *shape* -- every tracked file that calls `malloc_zone_statistics` -- found
it. Its bound was the most vulnerable of the seven: a fixed 64 blocks against
an ambient chunk measured at 5634, and a `Fatalf` rather than an `Errorf`.

This is the repository's own lesson about filters arriving in a new place: a
filter that returns a plausible population is not thereby the right filter.

| gate | cycles | old bound | old shape |
| --- | --- | --- | --- |
| `swiftgen/urlquerymethods_darwin_test.go` | 3000 | `n/10` = 300 | 3 windows, every one | 
| `swiftgen/urlqueryitem_darwin_test.go` | 10000 | `n/10` = 1000 | 1 window |
| `swiftgen/urlqueryarray_darwin_test.go` | 3000 | `n/10` = 300 | 1 window |
| `swiftgen/urlresourcedates_darwin_test.go` | 3000 | `n/10` = 300 | 1 window |
| `swiftgen/foundationurl_text_setter_darwin_test.go` | 20000 | `n/10` = 2000 | 1 window, two sites |
| `swiftstring/swiftstring_darwin_test.go` | 50000 x2 | `n/10` = 5000 | 1 window |
| `swifthashed/optionalresourcekey_darwin_arm64_test.go` | 256 | literal 64 | 1 window |

The measured chunk residual reaches 5634 blocks in a single window, which
clears every one of the seven old bounds outright -- including the largest,
`swiftstring`'s 5000. There was no member of this population the measured
ambient growth could not have reddened.

## What replaced them

`swiftgen.Footprint` (`swiftgen/verify.go`) is `Balance` without the leaking
control, for the gates that build a deliberate leak of their own and so already
establish that the counter can see one. It warms, measures eight windows of
`n/8`, and judges the floor against `window/20`. `footprintBound` is now the one
place that number is written, and `Balance` reads it too.

The two `swiftstring` gates already had a leaking control in `Balance`'s exact
shape, so they call `Balance` directly rather than `Footprint`.

The bound scales with the window instead of with the cycle count, which is what
makes it immune to the load problem: a leak is paid for by the cycles and so
cannot be absent from a window, while a chunk is absent from most of them. No
fixed floor has that property at any number of windows.

## Measured

All seven, after: balanced floor 0, every window 0, every leak control still
fully visible.

    query methods  cycles=3000  balanced_floor=0 windows=[0 0 0 0 0 0 0 0] leaked=3000
    query array    cycles=3000  balanced_floor=0 windows=[0 0 0 0 0 0 0 0] leaked=3000
    query item     cycles=10000 balanced_floor=0 windows=[0 0 0 0 0 0 0 0] leaked=10000
    resource dates cycles=3000  balanced_floor=0 windows=[0 0 0 0 0 0 0 0] leaked=6000
    text setters   cycles=60000 balanced floor=0  windows=[0 0 0 0 0 0 0 0] leaked=20000
    optional Set   cycles=2000  balanced floor=0  windows=[0 0 0 0 0 0 0 0]

The rejected-cleanup path in each of the five swiftgen gates was measured the
same single-window way against the same `n/10`, and is now also windowed:
`rejected_floor=0`, all windows 0.

`optionalresourcekey` went from 256 cycles to 2000. The count is what the
discriminator needs to window, not what the loop needs to exercise; 256 leaves
windows of 32 whose twentieth is 1.

## Calibrated both ways

Four teeth in `swiftgen/balance_darwin_test.go`, mirroring the four that guard
`Balance`: `TestFootprintRedensOnAPartialLeak`, `TestFootprintRedensOnAFullLeak`,
`TestFootprintStaysGreenAcrossChunkedAmbientGrowth`,
`TestFootprintRefusesALoopItCannotWindow`. The chunk tooth replays
`chunkResiduals`, the measured per-window residuals from the host that chunks;
it is the case every one of the seven old bounds would have failed.

End to end, in a throwaway worktree, on the real query-methods gate with one
cycle in ten leaking a `makeQueryItems` array:

    loop grew the heap by 38 blocks in every one of 8 windows of 375 cycles,
    want under 18; per-window growth was [38 38 38 38 38 38 38 38]

Present in every window, which is the discriminator's premise stated as a
measurement rather than an argument.

The first mutation tried was dropping `result.Close()`, and it is recorded here
because it is not usable: it trips `runtime.Pinner: found leaking pinned
pointer` out of `runFinalizers` and kills the process before the footprint is
read. A footprint mutation has to leak an allocation, not a pinned Go pointer.

Arithmetic worth stating: the old query-methods gate needed every window of
3000 cycles to exceed 300 blocks, so it could not see a leak rate below 1 in
10. The new one needs a floor over 375 cycles to exceed 18, so it sees 1 in 20.
The replacement is more sensitive as well as load-immune.

## Conditions

Calibration ran with load average 6.4 and no compile in flight; the only busy
processes were `Console.app` and `diagnosticd`. This matters less than it would
for a fixed floor: the unit teeth use synthetic `malloc` and replay measured
residuals, so they do not depend on live load at all, and the end-to-end floors
were 0 rather than merely under bound. A quieter host can only reproduce them.

## What would reopen this

A `balanced_floor` above 0 on any of the seven with no ownership change in the
binding it measures. That would mean a leak is present in all eight windows and
the discriminator's premise -- growth the cycles pay for cannot miss a window --
is wrong, or the loop retains something per window it does not retain per cycle.
Either is a real finding; neither is the bound being too tight.
