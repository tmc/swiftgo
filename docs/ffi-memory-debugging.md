# Debugging memory and lifetime at a Go FFI boundary

Reference document. Written for `swiftgo` (Go calling Swift with no shim), but
nothing below is Swift-specific: it applies to any Go program that hands
pointers to, or receives objects from, a foreign runtime with its own
allocator — C, C++, Rust, Objective-C, Swift.

Measured on macOS 26.6 arm64, go1.26.3. Claims are tagged **[PROVED]** (run
and observed), **[READ]** (cited file:line in the Go or system sources), or
**[INFERRED]** (reasoning from a stated premise). Untagged means unsupported.

---

## VERDICT (short)

**There are two heaps, and almost every debugging tool you know about only
sees one of them.** Go's GC debug flags — including `clobberfree` — act on the
Go heap. A foreign object lives on the system allocator's heap and is
invisible to all of them. Choosing a tool from the wrong side produces a clean
pass that means nothing.

This document exists because that mistake was made here: an ownership test was
validated under `GODEBUG=clobberfree=1`, which cannot observe the allocator
the objects under test were on.

---

## 1. The model: two heaps, four hazards

```text
   Go heap                          system malloc heap
   ────────                         ──────────────────
   Go objects                       swift_allocObject / malloc / new
   moved by the GC                  never moved
   freed by the GC                  freed by refcount or explicit free
   sees: GODEBUG=*                  sees: Malloc*, libgmalloc, ObjC zombies
```

Everything that goes wrong at the boundary is one of four things:

| # | hazard | which heap | instrument |
|---|---|---|---|
| 1 | Go pointer handed to foreign code, then moved or freed by the GC | Go | `cgocheck`, `Pinner`, `GOGC=1` |
| 2 | Foreign object freed while Go still holds it | foreign | `MallocScribble`, Guard Malloc |
| 3 | Go object collected while foreign code holds it (missing `KeepAlive`) | Go | `GOGC=1`, `gccheckmark`, `efence` |
| 4 | Signals/stack moves during the foreign call | neither — scheduler | `asyncpreemptoff`, `gcshrinkstackoff` |

Hazards 1 and 3 are Go-heap and are well covered by `GODEBUG`. **Hazard 2 is
not covered by `GODEBUG` at all** and is the one most often mis-instrumented.

## 2. Why `clobberfree` does not do what it sounds like

`clobberfree` is documented as making the GC "clobber the memory content of an
object with bad content when it frees the object" **[READ:
`runtime/extern.go:38`]**. The implementation writes `0xdeadbeef` over the
object **[READ: `runtime/mgcsweep.go:970-975`]**:

```go
func clobberfree(x unsafe.Pointer, size uintptr) {
	// size (span.elemsize) is always a multiple of 4.
	for i := uintptr(0); i < size; i += 4 {
		*(*uint32)(add(x, i)) = 0xdeadbeef
	}
}
```

Its only two call sites are the span sweeper and `mallocgc`'s free path
**[READ: `runtime/mgcsweep.go:633`, `runtime/malloc.go:1985`]**. Both operate
on Go spans. A `swift_release` that drops the last reference to a Swift object
returns that memory to the *system* allocator; no Go span is involved, and
`clobberfree` never touches it **[INFERRED, from the two call sites]**.

**Consequence:** a use-after-free of a foreign object passes cleanly under
`clobberfree=1`. Use it for hazards 1 and 3, never for hazard 2.

## 3. Go-side: `GODEBUG` flags that matter at a boundary

Full set for this toolchain is in `runtime/runtime1.go` (`dbgvars`) **[READ]**.
These are the ones with a bearing on FFI.

### Pointers crossing into foreign code (hazard 1)

| flag | effect |
|---|---|
| `cgocheck=1` | **Default.** Cheap checks for Go pointers passed to non-Go code; "may miss some errors" **[READ: `extern.go`]**. Enabled at `runtime1.go:408`. |
| `cgocheck=0` | Disables the checks. Do not use to silence a failure. |
| `GOEXPERIMENT=cgocheck2` | The thorough mode. **Build-time only.** |
| `invalidptr=1` | Default-on; crashes when a bad pointer is found in the heap. |

**`GODEBUG=cgocheck=2` no longer exists.** Setting it aborts at startup
**[READ: `runtime/runtime1.go:554-555`]**:

```text
throw("cgocheck > 1 mode is no longer supported at runtime. Use GOEXPERIMENT=cgocheck2 at build time instead.")
```

It moved to a build-time experiment because the deep checks are compiled into
the write barriers. `GOEXPERIMENT=cgocheck2 go test ...` rebuilds the standard
library; expect it to be slow the first time and to need its own build cache.

### Objects collected too early (hazard 3)

This is the missing-`KeepAlive`/missing-`Pinner` class. The goal is to convert
a rare race into a deterministic failure.

| flag | effect | cost |
|---|---|---|
| `GOGC=1` (env, not GODEBUG) | Collect almost continuously. The single cheapest way to surface a missing `KeepAlive`. | moderate |
| `gccheckmark=1` | Second, stop-the-world mark pass verifying the concurrent one; panics if concurrent mark missed a reachable object **[READ: `extern.go`]**. Force-sets `asyncpreemptoff=1` **[READ: `runtime1.go:457-458`]**. | moderate |
| `checkfinalizers=1` | Partial STW collections that diagnose finalizer and cleanup misuse **[READ: `extern.go`]**. Directly relevant wherever a handle type carries a finalizer. | moderate |
| `gcstoptheworld=1` | No concurrent GC. `=2` also disables concurrent sweep. Removes timing luck from a repro. | high |
| `efence=1` | Every object on its own page; addresses never recycled **[READ: `extern.go`]**. Go-side UAF faults at the access. | very high |
| `sbrk=1` | Trivial allocator, no reuse and no GC at all. Strongest Go-side UAF signal; only for short runs. | extreme |

`efence` and `sbrk` are mutually exclusive in practice and both exhaust memory
on a long test binary. Point them at one test.

### Scheduler interference during the call (hazard 4)

Worth reaching for when a crash appears *inside* a foreign frame, or reports
`signal arrived during cgo execution`.

| flag | effect |
|---|---|
| `asyncpreemptoff=1` | Stops the runtime delivering preemption signals to running goroutines. If a crash vanishes under this, preemption interacting with the foreign frame is a real finding — record it, don't ship the flag as a fix. |
| `gcshrinkstackoff=1` | Goroutine stacks may grow but never move to a smaller stack **[READ: `extern.go`]**. Relevant when foreign code may hold a Go stack address. |
| `dontfreezetheworld=1` | Other threads keep running during panic processing **[READ: `extern.go`]**, so a crash dump can show the foreign thread's state instead of only Go's. |

Pair the last one with `GOTRACEBACK=crash` or `GOTRACEBACK=system`.

## 4. Foreign-side: the macOS system allocator (hazard 2)

None of the above sees this. On macOS the relevant controls are environment
variables read by `libmalloc` — Swift's heap, Objective-C's heap, and plain
`malloc` all go through it. See `man malloc` **[READ]**.

| variable | effect |
|---|---|
| `MallocScribble=1` | Fills **allocated** memory with `0xaa` and **deallocated** memory with `0x55` **[READ: `man malloc`]**. One variable, both fills. |
| `MallocGuardEdges=1` | Guard page before and after each large block **[READ: `man malloc`]**. |
| `MallocStackLogging=1` | Records allocation stacks; lets `malloc_history` name the allocator of a bad block. `lite` is the default mode. |
| `MallocNanoZone=0` | Disables the nano allocator for small objects. **Usually required** for the others to apply to small allocations, and required by Guard Malloc. |

Note there is no `MallocPreScribble` — `MallocScribble` alone does both fills
**[PROVED: absent from `man malloc` on this system]**. A misspelled `Malloc*`
variable is silently ignored, so a typo here reads as a clean pass.

### Guard Malloc — the precise instrument

```bash
DYLD_INSERT_LIBRARIES=/usr/lib/libgmalloc.dylib MallocNanoZone=0 \
  ./probe.test -test.run='^TestSomething$'
```

Every allocation gets its own page with a guard page after it, and freed pages
are unmapped. A use-after-free or overflow faults **at the instruction that
did it**, not later. This is what makes a foreign-lifetime bug localizable.

Cost is severe — memory and time both — so it is a single-test tool, never a
suite-wide default. `/usr/lib/libgmalloc.dylib` is present on stock macOS
**[PROVED]**.

## 5. Sanitizers: what is actually available

Checked against `internal/platform/supported.go` **[READ]**:

| sanitizer | linux/arm64 | darwin/arm64 |
|---|---|---|
| `-race` | yes | **yes** (`supported.go:27-28`) |
| `-msan` | yes | **no** (`supported.go:38-46`) |
| `-asan` | yes | **no** (`supported.go:51-58`) |

So on macOS, `-race` is the only sanitizer, and Guard Malloc substitutes for
what `-asan` would give you on Linux.

`-race` covers something no `GODEBUG` does: **Go functions invoked as
callbacks from foreign threads.** If the foreign runtime calls back on a
thread Go did not create, or concurrently from several, the race detector is
the instrument that sees it. Any FFI surface with callbacks should have a
race-enabled run.

## 6. Recipes

Three tiers, cheapest first. Tier 1 belongs in CI; tier 3 is for a specific
crash.

```bash
# Tier 1 — every run. Go-side lifetime. Near-free.
GOGC=1 GODEBUG=checkfinalizers=1,gccheckmark=1 go test -count=10 ./...

# Tier 2 — foreign-side lifetime. The tier most projects are missing.
MallocScribble=1 MallocNanoZone=0 go test -count=10 ./...

# Tier 3 — localizing a crash. One test at a time.
go test -c -o probe.test ./pkg
GODEBUG=asyncpreemptoff=1,dontfreezetheworld=1 GOTRACEBACK=crash \
DYLD_INSERT_LIBRARIES=/usr/lib/libgmalloc.dylib MallocNanoZone=0 \
  ./probe.test -test.run='^TestX$' -test.v

# Callback surfaces — foreign threads calling into Go.
go test -race -count=5 ./...

# Deep pointer-crossing check. Rebuilds std; slow.
GOEXPERIMENT=cgocheck2 go test -count=1 ./...
```

Combining tier 1 and tier 2 in one run is fine and is a good default for a
nightly job:

```bash
GOGC=1 GODEBUG=checkfinalizers=1,gccheckmark=1 \
MallocScribble=1 MallocNanoZone=0 go test -count=10 ./...
```

## 7. The limit of all of it

**None of these make a test discriminating.** They surface memory errors in
code that already executes; they do not supply an oracle.

A lifetime test that destroys a Go handle, renders, and asserts only that the
render did not crash proves nothing about ownership — freed memory renders
correctly far too often. Running it under Guard Malloc raises the odds of a
fault but still does not establish that the retain was *necessary*. Only a
negative control does that: remove the retain, confirm the test goes RED,
restore.

Sanitizers narrow the gap between "wrong" and "observably wrong". They never
close the gap between "passes" and "would have failed if the code were wrong".
Mutation-test the assertion; instrument the run. Both, not either.

## 8. Reproducing the claims here

```bash
# clobberfree writes 0xdeadbeef over Go spans only
grep -n -A6 'func clobberfree' $(go env GOROOT)/src/runtime/mgcsweep.go
grep -rn 'clobberfree' $(go env GOROOT)/src/runtime/*.go | grep -v _test

# cgocheck=2 is gone
grep -n -B2 'no longer supported at runtime' $(go env GOROOT)/src/runtime/runtime1.go

# the full GODEBUG set for this toolchain
grep -n 'name:' $(go env GOROOT)/src/runtime/runtime1.go

# sanitizer availability
sed -n '18,60p' $(go env GOROOT)/src/internal/platform/supported.go

# macOS allocator controls
man malloc | grep -A8 'MallocScribble'
ls -la /usr/lib/libgmalloc.dylib
```

## 9. Still unmeasured

The section a future reader needs most.

- **Guard Malloc has not been run against this project's probe suite.** Only
  `MallocScribble` has **[PROVED]**. Whether the suite completes under
  `libgmalloc` at all — memory and time — is unknown.
- **`GOEXPERIMENT=cgocheck2` has not been run here.** Cost and whether it
  reports anything on the current call paths are both unknown.
- **`-race` has not been run against the callback paths.** This is the
  highest-value untried item in the document: Go functions are invoked from
  Swift and nothing has checked them for races.
- **`efence` and `sbrk` untried.** Expected to exhaust memory on a suite that
  loads real frameworks, but not confirmed.
- **Linux equivalents unwritten.** On Linux the hazard-2 instrument is
  `-asan` or `valgrind`, not `Malloc*`. The two-heap model holds; the tooling
  table does not carry over.
- **arm64e.** Pointer authentication changes what a corrupted pointer does on
  dereference. Nothing here was measured with signed pointers.
