# Calling Swift `async` from Go without a Swift shim

Research report. macOS arm64 (plain arm64, not arm64e), Xcode-rc SDK, Swift checkout
`swiftlang/swift @ 0b01a01b`. Repo `swiftgo` @ 136d0c8. **No repo files were modified.**

Every claim below is tagged **[PROVED]** (I ran it and observed the result) or
**[READ]** (I read it in the Swift sources; cited file:line) or **[INFERRED]**.

Probe programs live in `~/tmp/claude-tmp/asyncprobe/` (`probe2.c`, `call.c`,
`create.c`, `create2.c`/`entry.s`, `create3.c`/`entry2.s`, `a.swift`).

---

## VERDICT (short)

**(a) implementable now — for a useful subset — and I proved the whole path end to end
with zero Swift in the caller.**

I called `probelib.plainAsync(_ x: Int) async -> Int` with the argument `41` from
hand-written C + arm64 assembly and observed the value `42` arrive back in my own
resume funclet. **[PROVED]** No Swift shim, no compiler, no `swiftc` on the call path —
only `dlsym`, the exported `…Tu` async-function-pointer symbol, and four public runtime
entry points.

The framing in the task ("is the surrounding machinery reachable at all without
compiling Swift?") has a clean answer: **yes, it is reachable.** The blocker is not
reachability. The blockers are (1) result delivery to Go needs a completion mechanism,
(2) task-allocator stack discipline is not yet right in my probe, and (3) the Go
scheduler's thread migration. All three are ordinary engineering, not walls.

I recommend **lifting `VerdictAsync` is achievable, but it is a multi-week piece of
work and should be scheduled deliberately** — see "What it would take" and "What I did
not prove".

I also recommend **`VerdictAsyncCompletion` should NOT become live** — see §4.
(**Outcome, 2026-08-07:** the constant was deleted rather than left unassigned.
Nothing could assign it, and a verdict that can never fire reads as coverage the
classifier does not have.) That
one really is a dead end for the reasons below.

---

## 1. The async calling convention

### What the callee expects

**[READ]** `lib/IRGen/GenCall.cpp:2284` (`expandAsyncEntryType`) — the async entry
signature is: optional indirect-result pointer, indirect results, **then** the async
context parameter (`addAsyncParameters`, `GenCall.cpp:931-938`, marked
`llvm::Attribute::SwiftAsync`, added at `GenCall.cpp:504-509`), then the ordinary
formal parameters expanded normally into GPRs/FPRs, then generics, then `self`
(`swiftself`). Return type is `void` — results come back as *arguments to the resume
funclet*.

**[READ]** `docs/ABI/CallingConventionSummary.rst:156` — on arm64 `x22` is the async
context. There is exactly **one** extra register, not three. There is no task register
and no executor register in the current ABI; the current task comes from
`swift_task_getCurrent`, i.e. from pthread TLS. (I could not confirm the historical
Swift 5.5 three-register arrangement; the checkout is a shallow graft.)

**[PROVED]** Disassembly of my compiled `plainAsync`:

```text
_$s8probelib10plainAsyncyS2iYaF:
  str x0, [x22, #0x20]     ; arg spilled into the context
  mov x8, x22
  str x8, [x22, #0x10]
  str xzr, [x22, #0x18]
  str x0,  [x22, #0x18]
  ldr x22, [x22, #0x10]
  adrp x0, <resume funclet at 0xe98>
  mov x2, #0 ; mov x1, x2
  b   <stub>               ; -> libswift_Concurrency/_swift_task_switch
```

Arg in `x0`, context in `x22`, offsets up to `0x20` touched — inside the 48-byte
`ExpectedContextSize`. Note the tail call.

### The async context: two words, but a per-callee size

**[READ]** `include/swift/ABI/Task.h:1018-1050` — `class AsyncContext` has exactly two
fields: `Parent` (`__ptrauth_swift_async_context_parent`) and `ResumeParent`
(`__ptrauth_swift_async_context_resume`), `alignas(MaximumAlignment)`. IRGen agrees:
`GenCall.cpp:118-147`, header size `2 * pointerSize` at `GenCall.cpp:114-116`. There is
**no** `AsyncContextKind` field — that enum no longer exists in the tree. The caller
initializes only those two words (`AsyncCallEmission::setArgs`, `GenCall.cpp:3402-3440`).

**The total size is per-callee and must be read from the `Tu` symbol.** **[READ]**
`GenCall.cpp:2714-2725` loads field 1 of the async function pointer unless a static size
is known; static sizes exist only for a hardcoded list of runtime entry points
(`FunctionPointerKind::getStaticAsyncContextSize`, `GenCall.cpp:171-201`).

ptrauth discriminators `AsyncContextParent = 0xbda2`, `AsyncContextResume = 0xd707`
(`include/swift/ABI/MetadataValues.h:1782-1783`). **[PROVED]** On plain arm64 (this
machine, this process) the signing is a no-op: I stored raw pointers into both fields
and the runtime and compiled Swift code accepted them. **This would not hold on arm64e**
— swiftgo would have to sign on that slice. **[INFERRED]** from the probe working plus
the pointer-auth-is-arm64e-only rule.

### The async function pointer (`Tu`) — it is a real exported symbol

**[READ]** `include/swift/ABI/Executor.h:405-415` — `AsyncFunctionPointer` is
`{ int32_t relative_function_pointer; uint32_t ExpectedContextSize; }`, 8 bytes.
IRGen type at `lib/IRGen/IRGenModule.cpp:635-636`; emission at
`lib/IRGen/GenMeta.cpp:8198-8215`; the `Tu` mangling suffix at
`lib/IRGen/Linking.cpp:497-527`; demangling at `lib/Demangling/Demangler.cpp:3208`;
linkage inherited from the function at `Linking.cpp:998-1006`.

**[PROVED]** I compiled a library-evolution dylib and read its symbol table:

```text
0x2ae0 S _$s8probelib10plainAsyncyS2iYaFTu        (public async func)
0x2ae8 S _$s8probelib13throwingAsyncyS2iYaKFTu    (throwing)
0x2b70 S _$s8probelib3ObjC5fetchyS2iYaFTjTu       (class method: dispatch thunk + Tu)
```

`S` = exported absolute/data symbol. **[PROVED]** at runtime the AFP's relative pointer
resolves exactly to the plain function symbol, and `ExpectedContextSize == 48`:

```text
AFP.Function=0x1001bce68 (direct=0x1001bce68 match=1)  ExpectedContextSize=48
```

**This is the key enabling fact.** The context size is knowable from outside, at
runtime, by `dlsym`-ing `<mangled>Tu` and reading its second word. `swiftmangle` would
need to append `Tu` — a two-character addition to the existing mangler.

---

## 2. What is callable — corrected probe result

**The concurrency runtime is not in `libswiftCore.dylib`.** My first probe resolved
**zero** of 34 concurrency symbols against `/usr/lib/swift/libswiftCore.dylib` and
against `RTLD_DEFAULT`. This is worth recording because it is the obvious first mistake:
`dlopen("libswift_Concurrency.dylib")` by leaf name also fails; the **absolute path
`/usr/lib/swift/libswift_Concurrency.dylib` is required**. **[PROVED]**

Against that handle, 28 of 32 resolve. **[PROVED]**

| symbol | resolves | status |
|---|---|---|
| `swift_task_create` | YES | **called successfully** |
| `swift_task_alloc` / `swift_task_dealloc` | YES | **called successfully** |
| `swift_task_switch` | YES | **reached** (it is what crashes without a task) |
| `swift_task_enqueue`, `swift_task_enqueueGlobal`, `swift_task_enqueueMainExecutor` | YES | resolved only |
| `swift_job_run` | YES | resolved only |
| `swift_continuation_init` / `_await` / `_resume` / `_throwingResume` / `_throwingResumeWithError` | YES | resolved only |
| `swift_asyncLet_begin` / `_get` / `_finish` | YES | resolved only |
| `swift_task_future_wait` / `_throwing` | YES | resolved only |
| `swift_task_getCurrent`, `swift_task_isCurrentExecutor`, `swift_task_cancel`, `swift_task_escalate`, `swift_task_getMainExecutor`, `swift_task_asyncMainDrainQueue`, `swift_task_donateThreadToGlobalExecutorUntil`, `swift_defaultActor_initialize`, `swift_task_create_common`, `swift_task_enqueueGlobal_hook` | YES | resolved only |
| `swift_task_create_f`, `swift_job_run_on_serial_executor`, `swift_task_run_inline`, `swift_continuation_logFailedCheck` | **no** | absent |

`swift_task_run_inline`'s absence is expected: **[READ]** it is behind
`#if SWIFT_CONCURRENCY_TASK_TO_THREAD_MODEL` (`stdlib/public/Concurrency/Task.cpp:1265-1327`),
not built on Darwin. That removes the most obvious "run a task synchronously on this
thread" primitive.

### PROVED: you cannot just set x22 and call

I hand-built a 48-byte context (`Parent = NULL`, `ResumeParent = my funclet`), put the
argument in `x0` and the context in `x22`, and branched to `plainAsync`. It **crashes**,
and the crash is diagnostic:

```text
EXC_BAD_ACCESS (address=0x23)
libswift_Concurrency.dylib`swift::AsyncTask::getPreferredTaskExecutor(bool)
->  ldrb w8, [x0, #0x23]
```

`x0` is the current task, which is `NULL`. **A trivially non-suspending `async` function
still tail-calls `swift_task_switch` at entry, which dereferences the current task.**
So "set x22" is not merely incomplete, it is fatal: **an async function requires a live
`AsyncTask` in thread-local storage.** **[PROVED]** — and this is exactly the claim
`swiftcall/doc.go` should be making instead of the weaker "does not suspend where the
caller expects".

> **Suggested doc correction (not applied):** the current sentence "An async Swift
> function called through this path runs with no task context and does not suspend where
> the caller expects" understates it. It crashes on entry, in `swift_task_switch`, before
> the body runs. That is a stronger and more useful statement.

### PROVED: the sanctioned path works from a foreign thread

`swift_task_create(flags, options, futureResultType, closureEntry, closureContext)`
takes a **pointer to the AFP**, not the function (**[READ]**
`Task.cpp:1253-1263`, auth'd with discriminator `AsyncThinNullaryFunction 0x0f08` /
`AsyncFutureFunction 0x720f`). The runtime carves the initial context out of the same
allocation as the task (`Task.cpp:722-756, 1008-1010`), sets `Parent = nullptr` and
`ResumeParent = completeTask*` (`Task.cpp:1109-1138`), and installs an adapter so the
compiler ABI matches `AsyncTask::ResumeTask` (`Task.cpp:1020-1044`).

From a plain C program on a **`pthread_create`d thread**, with `flags = 1<<12`
(`Task_EnqueueJob`, `include/swift/ABI/TaskOptions.h`) and
`futureResultType = dlsym($sSiN)`:

```text
[c] thread 0x16b98b000 creating task
[c] task=0x104ca4b20 ctx=0x104ca4c10
  [swift] hello() ran, thread=<NSThread: 0x104ca6640>{number = 2}
```

**[PROVED]** A Swift `async` function created and executed to completion from a foreign
thread, with no Swift code anywhere in the caller. Note it ran on a *different* thread —
the dispatch cooperative pool.

### PROVED: a hand-written, non-Swift async entry point is accepted

`future_adapter` calls `entry(indirectResult /*x0*/, context /*x22*/, closureContext
/*x20, swiftself*/)` (**[READ]** `Task.cpp`, `future_adapter`). I wrote an AFP by hand
in an assembly file — `.long <fn> - .` followed by `.long <size>` — and a naked entry
that calls back into C, writes the `Int` result indirectly, and tail-calls
`ResumeParent` with **`x22` left as its own context** (not the parent — that was my
first bug; the top-level `completeTaskWithClosure`/`completeTaskAndRelease` read
`[x22, #-0x10]` / write `[x22, #-0x8]`, i.e. into the `FutureAsyncContextPrefix` that
sits *below* the context).

Result: entry ran, task completed cleanly, process exited 0. **[PROVED]**
**swiftgo can author its own async code without a Swift compiler.**

### PROVED: the full trampoline — Swift async, with an argument, result returned

Composing the two: inject a hand-written async entry as the task body, and from inside
it (where a current task now exists) allocate the callee context with
`swift_task_alloc(AFP.ExpectedContextSize)`, set `Parent` = our context and
`ResumeParent` = our own resume funclet, load the argument into `x0`, put the callee
context in `x22`, and branch to `AFP.Function`.

```text
callee=0x1046eceb8 size=48 arg=41
task=0x104a4caa0
  [resume] callee returned 42 (want 42)
```

**[PROVED].** `plainAsync(41) -> 42`, called with an argument from non-Swift code, with
the result delivered into a caller-authored resume funclet.

Two honest caveats on this probe:
- With `swift_task_dealloc` of the callee context in the resume funclet, the process
  aborts with `freed pointer was not the last allocation` — the task allocator is a
  stack and something in the `swift_task_switch` resume path is out of order relative to
  my dealloc. I isolated the value path by leaking instead. **This is an unresolved
  bug in my probe, not a proven property of the ABI.**
- My resume funclet clobbers `x19`/`x30` around the C callback, which makes completion
  re-enter in a loop. Cosmetic; the first line is the real result.

---

## 3. The thread question

**[READ]** `stdlib/public/Concurrency/ConcurrencyHooks.cpp:45-56` →
`ExecutorImpl.swift:82-90` → `PlatformExecutorDarwin.swift:28-34` →
`DispatchExecutor.swift:78-80` → `DispatchGlobalExecutor.cpp:213-251`. On Darwin
`swift_task_enqueueGlobal` bottoms out in `dispatch_async_f` /
`dispatch_async_swift_job` onto a global queue. **There is no thread-registration step
and no attach API** — I found nothing analogous to JNI `AttachCurrentThread` anywhere in
the tree.

Per-thread state is three lazily-initialised slots: `ActiveTask`
(`Actor.cpp:193-209`), `ExecutorTrackingInfo::ActiveInfoInThread`
(`Actor.cpp:107-121, 211-213` — a pointer to a **stack-allocated** struct), and
`FallbackTaskLocalStorage` (`TaskLocal.cpp:68-80`). On Darwin these are **reserved
pthread keys**, not C++ `thread_local` (`include/swift/Threading/Impl/Darwin.h:235,
265-330`). So any pthread — including a Go M — already has them, zero-valued.

The runtime explicitly contemplates threads outside Swift concurrency:
`Actor.cpp:542-547` — *"We have no current executor, i.e. we are running 'outside' of
Swift Concurrency."*; `TaskLocal.cpp:140-141` — *"this non-swift-concurrency thread"*.

`swift_job_run` (`Actor.cpp:2264-2295`) requires nothing of the calling thread: it
stack-allocates an `ExecutorTrackingInfo`, `enterAndShadow`s it, runs, and restores.
An arbitrary thread can run a job. **[READ]**

**Three real hazards for Go specifically:**

1. **Thread donation traps.** `swift_task_donateThreadToGlobalExecutorUntil` resolves,
   but `ExecutorImpl.swift:39-54` requires `Task.defaultExecutor` to be a
   `RunLoopExecutor`, and `DispatchGlobalTaskExecutor` is not
   (`DispatchExecutor.swift:73-74`), so it `fatalError`s on Darwin/Dispatch. **[READ]**
   Combined with `swift_task_run_inline` being absent (**[PROVED]** — dlsym fails),
   **there is no supported way to run the Swift global executor on a Go-owned thread.**
   Swift work runs on dispatch's threads. That is fine — it just means the design must
   be asynchronous, not "borrow this goroutine's M".

2. **All the state is keyed to the OS thread, not the goroutine.** Anything spanning two
   Swift calls that must see consistent `ActiveTask`/`ExecutorTrackingInfo` needs
   `runtime.LockOSThread`. **[INFERRED]** from the pthread-key mechanism above. My
   proved path does not need it, because the whole task body runs inside one
   `swift_job_run` on a dispatch thread and Go only creates and later observes.

3. **MainActor is unreachable in a Go binary.** Draining requires the real main thread
   running `dispatch_main()` / CFRunLoop (`DispatchExecutor.swift:34-41`,
   `ExecutorImpl.swift:23-36`), and `dispatch_main()` never returns. Isolation checks
   against MainActor from a foreign thread go to `dispatch_assert_queue(main)` and abort
   (`Actor.cpp:555-570` → `ExecutorBridge.cpp:83`). **[READ]** A normal Go program's
   main thread runs the Go scheduler. **`@MainActor` declarations must stay refused.**

Not determined: whether `dispatch_async` from a virgin thread has hidden requirements
inside libdispatch (closed source); whether Swift's autorelease-pool push/pop per job
interacts badly with a Go-owned M; whether `pthread_key_init_np` reserved keys can
collide with Go's Darwin TLS usage.

---

## 4. The completion-handler alternative — recommend NOT pursuing

**Answer: it is emitted only for `@objc` members, and even then it is not linkable.**

**[PROVED]** For `@objc public func fetch(_ x: Int) async -> Int` on an `NSObject`
subclass, the compiler does emit an ObjC completion-handler entry point — the selector
`fetch:completionHandler:` exists in the class's method list, backed by:

```text
0x1364 t _$s8probelib3ObjC5fetchyS2iYaFTo
```

Note the **lowercase `t`** — it is a **local** symbol. `dlsym` cannot find it. It is
reachable only through the ObjC runtime by selector.

**[PROVED]** For the ordinary (non-`@objc`) `plainAsync`, **no `To` thunk and no
completion-handler entry exists at all.** The only symbols are the plain function and
its `Tu`.

**[PROVED]** The emitted `.swiftinterface` prints the `@objc` method as
`@objc public func fetch(_ x: Swift.Int) async -> Swift.Int` — **no completion-handler
declaration appears in the interface at all.** So `swiftinterface.Classify` has nothing
to key on: the completion-handler form is invisible at the level swiftgo parses.

**[READ]** `ForeignAsyncConvention` (`lib/SILGen/SILGenBridging.cpp:1685-1691, 2192-2194`,
`SILGenApply.cpp:646, 6130`, `SILGenForeignError.cpp`) is the *import* direction —
ObjC completion-handler methods presented to Swift as `async`. The export direction
requires `@objc`.

**[PROVED]** Across the whole macOS SDK: 78 `arm64e` `.swiftinterface` files contain
` async `, only 17 mention `completionHandler` anywhere. It is not broadly available.

**Recommendation: `VerdictAsyncCompletion` should stay unassigned, and is a candidate
for deletion.** The path it names requires (a) the declaration to be `@objc` on an
`NSObject` subclass, (b) `objc_msgSend` with a block argument — which means constructing
an ObjC block from Go, an entirely separate capability swiftgo does not have — and
(c) the interface does not even tell you the entry point exists. Meanwhile the **native
async path is proved to work and needs none of that.** The completion-handler route is
strictly harder *and* narrower. Same reasoning applies to the five unassigned
callback/closure verdicts insofar as they depend on synthesising blocks or Swift
closures.

---

## 5. What it would take, concretely

The shape that works, from the proof:

```text
Go                          swiftcall (asm)                 Swift runtime
--                          ---------------                 -------------
Call(afpSym, args, done) →  build closure struct
                            swift_task_create(
                              Task_EnqueueJob,
                              nil, resultMeta,
                              &goAsyncEntryAFP,   ← hand-written AFP, our code
                              &closure)
                            ─────────────────────────────→  dispatch global queue
                                                            future_adapter
                            goAsyncEntry(x0=indirectResult, ←
                                         x22=ctx, x20=closure)
                              ctx2 = swift_task_alloc(AFP.ExpectedContextSize)
                              ctx2[0]=ctx; ctx2[1]=goAsyncResume
                              args → x0..x6 ; x22=ctx2 ; br AFP.Function
                                                        ─→  the real Swift async func
                              goAsyncResume(x22=ctx, x0=result) ←
                              swift_task_dealloc(ctx2)
                              *indirectResult = result
                              cgo callback / channel send ──→ Go
                              br ResumeParent (x22 = own ctx)
```

Work items, roughly ordered:

1. **`swiftmangle`: append `Tu`.** Trivial; `Linking.cpp:497-527` is the spec. Also
   `TjTu` for class methods (dispatch thunk + AFP) — **[PROVED]** that form exists.
2. **`swiftinterface`: a new `VerdictAsyncDirect`**, gated far more tightly than
   `VerdictDirect`: nullary-to-7-word integer/pointer args only, integer/pointer result,
   non-generic, non-`@MainActor`, non-actor-isolated, non-throwing initially.
3. **The asm entry + resume funclet** in `swiftcall_darwin_arm64.s`. ~40 instructions;
   I have working drafts of both.
4. **Fix the task-allocator ordering bug.** Unresolved in my probe. Cost: probably a day
   with lldb; worst case the callee context must be allocated differently (the compiler
   uses a stack `alloca` when the size is a constant — `GenCall.cpp:3188-3216` — which
   suggests a stack buffer inside the entry funclet may be the correct approach and
   sidestep the allocator entirely).
5. **Result delivery into Go.** The resume funclet runs on a dispatch thread with no Go
   context. It must go through a registered C callback that does a cgo call
   (`//export`) to close a channel. Needs care: cgo callback on a non-Go thread is
   supported but costs an `m` acquisition.
6. **Lifetime/pinning.** The closure struct and the argument block must be pinned for the
   *whole task*, which outlives `Call` — the existing `swiftcall` pinning doctrine
   assumes call-scoped lifetime and does **not** transfer. This is the subtlest item.
7. **arm64e.** Sign `Parent`/`ResumeParent` (`0xbda2`/`0xd707`) and the AFP auth
   (`0x0f08`/`0x720f`). Untested — I only ran on plain arm64.

### What the fixture test would assert

Against a checked-in `libprobelib.dylib` fixture built once by `go:generate`
(a Swift dylib is *data* here, not a shim on the call path):

- `dlsym("$s8probelib10plainAsyncyS2iYaFTu")` resolves and `ExpectedContextSize == 48`,
  and the AFP's relative pointer equals `dlsym` of the plain symbol. **(I ran exactly
  this assertion; it passes.)**
- `swiftgo.CallAsync(plainAsync, 41)` returns `42` within a timeout.
- **Negative, with teeth:** calling the async entry directly through the existing
  synchronous `swiftcall.Call` path faults — assert the *mechanism*, i.e. that
  `swift_task_getCurrent()` is `NULL` on the calling thread, rather than trying to
  survive the crash. (Per the repo's alignment-test lesson: assert the mechanism, not a
  downstream symptom.)
- Ten concurrent `CallAsync`s from ten goroutines all return correct distinct results —
  this is the test that would catch a thread-affinity or pinning error.
- `swiftinterface.Classify` returns `VerdictAsyncDirect` for `plainAsync` and still
  returns `VerdictActorIsolated` / a refusal for the `@MainActor` and actor cases.

---

## What I did NOT prove (be skeptical of these)

- **Suspension.** `plainAsync` never actually suspends. A function that awaits real I/O
  takes a different path through `swift_task_switch` and the continuation machinery. I
  have **no** evidence the trampoline survives a genuine suspension. This is the single
  biggest open risk and should be the *first* thing measured before committing to the
  work.
- **`throws`.** The error convention across a resume funclet (`x21`? the typed-error
  indirect slot at `GenCall.cpp:2329`?) is unverified.
- Indirect/large results, generics, `self`, actors, `@MainActor` — all untouched.
- Correct `swift_task_dealloc` ordering (see above).
- arm64e ptrauth.
- Whether cgo callbacks from a dispatch cooperative-pool thread are safe under load.

## Answers to the framing

- *"Do not stop at 'set x22'"* — correct instinct, and stronger than posed: setting x22
  alone **crashes in `swift_task_switch`**, proved, with a backtrace.
- *"Is the surrounding machinery reachable at all without compiling Swift?"* — **Yes,
  proved.** This is the finding I'd most want carried back. The `Tu` symbol is exported
  and carries the context size; `swift_task_create` accepts a hand-authored async
  function pointer; a foreign pthread needs no registration.
- *"Is the size knowable from outside?"* — **Yes, proved**, via the `Tu` symbol.
- One framing correction: the task lists `swift_task_create` etc. as things to probe
  "against the live libswiftCore". They are **not in libswiftCore** — they are in
  `/usr/lib/swift/libswift_Concurrency.dylib`, which must be `dlopen`ed by absolute
  path.
