// Package swiftcall provides a low-level calling convention translation
// between Go and Swift on darwin/arm64. On darwin/amd64, [Plan.Execute]
// supports synchronous, nonthrowing calls with up to two integer argument
// words, no receiver, and a single word or void result.
//
// On arm64 the package uses an assembly trampoline (swiftcall_darwin_arm64.s)
// executing on the g0 stack via runtime.cgocall to safely transition
// between Go and Swift.
//
// The assembly trampoline handles assigning the self pointer to the x20
// register and zeroing the x21 register (used by Swift for error returns).
//
// # What the trampoline drives
//
// The trampoline loads x0 through x7, v0 through v7, and a 16-byte-aligned
// stack argument area up to [MaxStackBytes] (512 bytes, 64 word slots), puts
// self in x20, the indirect result address in x8, and zeroes x21. On return
// it reads x0 through x3, v0 through v3, and x21.
//
// [Invoke] is the entry point that reaches all of it. Each argument carries a
// [Kind] saying which register file it belongs to, because the two files are
// consumed independently and each densely in argument order: the third
// argument of a function is not in general in the third register of anything.
// Arguments that overflow their register file pack onto the stack at their
// natural byte alignment following Apple's darwin/arm64 ABI: 1 byte for
// [Bool]/[Int8]/[Uint8], 2 bytes for [Int16]/[Uint16], 4 bytes for
// [Int32]/[Uint32]/[Float32], 8 bytes for word scalars ([Int], [Float64],
// [Float]), and 16 bytes at 16-byte alignment for 128-bit [KindVector] values
// ([Vector]). Use the typed constructors when a sub-word scalar may spill so
// its width and alignment are preserved on the stack.
//
// [Plan] and [Plan.Execute] drive the same carrier from explicit per-argument
// register and byte-offset placements, validating widths, alignments,
// non-overlapping stack ranges, and carrier bounds before calling.
//
// [Call] and [CallIndirect] remain the word-only entry points. They take a
// fixed seven-word block and reach x0 through x6, which is all their callers
// need.
//
// # Yield-once coroutines (_read and _modify)
//
// Swift property and subscript coroutines (mangled vr/vM/ir/iM) follow the
// darwin/arm64 yield_once convention. The caller supplies a pinned 32-byte
// scratch buffer ([CoroutineBufferSize]) as the leading argument in x0 (ahead
// of explicit arguments such as subscript indices) and passes self in x20
// (inout pointer for _modify, receiver pointer for resilient or class _read;
// frozen loadable _read receivers travel as ordinary arguments). The begin
// call returns the continuation funclet pointer in x0 (Result.R1) and the
// yielded pointer or value in x1..x3 / v0..v3.
//
// [BeginCoroutine] and [Plan.BeginCoroutine] allocate and pin that buffer
// inside a [*Coroutine] until completion. Callers must finish every suspended
// coroutine exactly once with [Coroutine.Resume] (normal commit/cleanup,
// passing x1=0) or [Coroutine.Abort] (unwind/defer-only cleanup, passing
// x1=1); subsequent calls return [ErrCoroutineFinished].
//
// # Swift 6 typed throws
//
// Unlike untyped throws (which return an owned Swift error box pointer in
// x21), Swift 6 typed throws (throws(ConcreteError)) use x21 strictly as a
// 0/1 flag: x21 is zeroed before entry, stays 0 on success, and becomes 1 when
// the callee throws. Callers must check [Result.Threw] rather than inspecting
// return registers because a Void-returning typed-throwing callee can leave
// non-zero scratch bits in x0 on the success path.
//
// Fixed-layout integer-only error types up to 4 words return directly in
// x0..x3 (Result.R1..R4) when the normal result is direct ([ThrowTypedDirect]).
// Resilient error types, generic error parameters, error types larger than 4
// words or containing floating-point fields, and any typed-throwing function
// with an indirect normal result (x8) write the thrown error into a
// caller-pinned buffer passed as a trailing pointer argument after all explicit
// and hidden arguments, in the next integer register or at 8-byte alignment on
// the stack ([ThrowTypedIndirect]). Use [InvokeTypedError] or
// [Plan.ExecuteTypedError] to drive both forms.
//
// # What it does not do
//
// The stack spill area is capped at [MaxStackBytes] (512 bytes) and total
// arguments at [MaxArguments] (80); calls exceeding either bound are refused.
// Hidden metadata/witness words and inout addresses are only accepted in
// integer argument registers, not spilled to the stack.
//
// It does not touch x22, the async task context. An async Swift function
// called through this path runs with no task context: measured, the callee
// reads its continuation out of x22 and branches through whatever the register
// held, and the process dies with EXC_BAD_ACCESS. Not every async callee
// faults there -- a call-free body compiled with wrapping arithmetic is
// lowered to a funclet that touches no runtime at all -- so "calling an async
// entry through this path always crashes" is not a rule to write a test
// against; what is a rule is that the call is wrong.
//
// Calling an async or actor-isolated Swift function through this synchronous
// path is invalid; use [AsyncPlan] for async functions instead.
//
// # Async calls
//
// [AsyncPlan] is the async convention, which is not this one with a suspension
// added. The caller creates a task, allocates the callee's frame from the task
// allocator at a size read from the callee's own async function pointer --
// [ReadAsyncFunction] -- writes a two-word {Parent, ResumeParent} header,
// passes the arguments in x0 through x7 and the context in x22, and supplies
// its own continuation, because every resume funclet the compiler emits is a
// local symbol that dlsym cannot find. A throwing async callee returns its
// error in x20, not the x21 a synchronous throwing callee uses, and the result
// of a suspending call arrives on a thread the caller did not create.
//
// [AsyncPlan.Start], [AsyncCall.Enqueue] and [AsyncCall.Wait] are those three
// steps. The global executor is not hooked and no thread is donated to it.
//
// Two placements are not ordinary arguments and [AsyncPlan.StartWith] takes
// them separately. An INDIRECT RESULT travels in x0 as a LEADING argument, so
// every declared argument shifts up one register -- not the x8 of the
// synchronous path -- and the buffer is the caller's, of at least the result
// type's value witness Size, alive until the completion arrives. A RECEIVER
// travels in x20 at ENTRY, which is the same register the error comes back in
// on RESUME; they are different phases of one call. Nobody on the async path
// retains the receiver, so the caller's own reference must span the completion
// rather than the enqueue.
//
// # Argument lifetimes are the caller's responsibility
//
// Arguments arrive as uintptr, which the garbage collector does not treat as
// a pointer. Call pins the argument block itself, but pinning a block of
// uintptr says nothing about the memory those words address: the collector
// cannot see through a uintptr to its referent. It follows that swiftcall
// cannot keep any argument alive, cannot keep any argument at a fixed
// address, and offers no guarantee about Go memory reached through an
// argument.
//
// A caller passing the address of Go memory must therefore, for the duration
// of the call, keep the object reachable with [runtime.KeepAlive] placed
// after the call returns, and hold its address fixed with a [runtime.Pinner].
// Pinning is what actually matters, and [runtime.KeepAlive] alone is not
// enough: Go memory that has not escaped may live on the goroutine stack, and
// a stack can be moved. Pinning also forces the object onto the heap, which
// is what makes its address stable. This applies equally to memory Swift only
// reads and to memory Swift writes into.
//
// Pointers into memory Swift owns need none of this.
package swiftcall
