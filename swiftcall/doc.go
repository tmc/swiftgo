// Package swiftcall implements the low-level calling convention bridge between
// Go and Swift with CGO_ENABLED=0.
//
// # Platforms
//
// Full support is provided on darwin/arm64 via assembly trampolines executing
// on the g0 stack through runtime.cgocall.
//
// On darwin/amd64, [Call], [CallIndirect], and [Invoke] support synchronous,
// nonthrowing register-only word calls without self or indirect results, and
// [Plan.Execute] supports up to two integer argument words and a single word
// or void result. Arm64-only entry points (async, coroutine, and typed-error
// execution) fail closed with an error wrapping [ErrUnsupportedPlatform].
//
// Outside darwin/arm64 and darwin/amd64 (such as linux/amd64), this package
// compiles cleanly with fail-closed runtime stubs: pure-data plan types
// ([Plan], [ArgSpec], [ResultSpec], [AsyncPlan], [Shape], [ThrowKind], and
// their Validate methods) work on every platform, while call execution and
// host macOS checks fail closed with [ErrUnsupportedPlatform].
//
// # Synchronous calls
//
// On darwin/arm64, the synchronous trampoline loads integer arguments into
// x0..x7, floating-point and 128-bit SIMD arguments into v0..v7, overflow
// arguments into a 16-byte-aligned stack area up to [MaxStackBytes] (512 bytes,
// 64 word slots), the receiver or metatype into x20, any indirect result
// buffer into x8, and zeroes x21 (Swift's error register). On return it reads
// x0..x3, v0..v3, and x21.
//
//   - [Invoke] assigns arguments in source order to register files and natural
//     stack offsets according to their [Kind], width, and alignment: 1 byte
//     for [Bool]/[Int8]/[Uint8], 2 bytes for [Int16]/[Uint16], 4 bytes for
//     [Int32]/[Uint32]/[Float32], 8 bytes for [Int]/[Float64]/[Float], and
//     16 bytes at 16-byte alignment for [Vector].
//   - [Plan] and [Plan.Execute] drive the same carrier from explicit
//     per-argument register and byte-offset placements, validating widths,
//     alignments, non-overlapping stack ranges, and carrier bounds before
//     calling.
//   - [Call] and [CallIndirect] provide word-only entry points over a fixed
//     seven-word block (x0..x6).
//
// Calls exceeding [MaxStackBytes] or [MaxArguments] (80) are refused. Hidden
// metadata/witness arguments and inout addresses are accepted only in integer
// registers. Calling an async or actor-isolated Swift function through the
// synchronous path is invalid; use [AsyncPlan] (or
// [github.com/tmc/swiftgo/swiftasync]) instead.
//
// # Yield-once coroutines (_read and _modify)
//
// Swift property and subscript coroutines (mangled vr/vM/ir/iM) follow the
// darwin/arm64 yield_once convention: a pinned 32-byte scratch buffer
// ([CoroutineBufferSize]) travels in x0 ahead of explicit arguments, self
// travels in x20, and the begin call returns the continuation funclet in x0
// (Result.R1) and the yielded address or value in x1..x3 / v0..v3.
//
// [BeginCoroutine] and [Plan.BeginCoroutine] allocate and pin that buffer
// inside a [*Coroutine] until completion. Every suspended coroutine must be
// finished once with [Coroutine.Resume] (commit/cleanup, x1=0) or
// [Coroutine.Abort] (unwind/defer cleanup, x1=1); subsequent calls return
// [ErrCoroutineFinished].
//
// # Swift 6 typed throws
//
// Untyped throws return an owned +1 Swift error box pointer in x21
// ([ThrowUntyped]). Swift 6 typed throws (throws(ConcreteError)) use x21 as a
// 0/1 flag: 0 on success and 1 on throw. Always check [Result.Threw] rather
// than return registers, since a Void-returning callee may leave scratch bits
// in x0 on success.
//
// Fixed-layout integer-only error types up to 4 words return directly in
// x0..x3 when the normal result is direct ([ThrowTypedDirect]). Resilient,
// generic, float-containing, or >4-word error types — and any typed-throwing
// function with an indirect normal result in x8 — write the thrown error into
// a caller-pinned trailing buffer pointer ([ThrowTypedIndirect]). Use
// [InvokeTypedError] or [Plan.ExecuteTypedError] for typed throws.
//
// # Async calls
//
// [AsyncPlan] implements the low-level darwin/arm64 swifttailcc async calling
// convention. [ReadAsyncFunction] decodes a callee's async function pointer
// (entry point and required task-allocator frame size). [AsyncPlan.Start] or
// [AsyncPlan.StartWith] creates the Swift task, [AsyncCall.Enqueue] schedules
// it onto Swift's global executor without hooking the executor or donating Go
// threads, and [AsyncCall.Wait] parks the calling goroutine until completion.
//
// Unlike synchronous calls, an async indirect result buffer travels in x0 as a
// leading argument (shifting declared arguments up one register), and x20
// carries the borrowed receiver at entry and the +1 thrown error box on resume.
// The async path does not retain receivers; the caller must keep any receiver
// and indirect result buffer alive until completion.
//
// # Argument lifetimes
//
// Arguments are passed as uintptr values, which the Go garbage collector does
// not trace as pointers. This package pins only its own internal call frames
// and stack spill buffers. A caller passing the address of Go memory (whether
// read or written by Swift) must pin the referent with [runtime.Pinner] and
// keep it reachable with [runtime.KeepAlive] until the call (or coroutine or
// async completion) finishes. Pointers to Swift-owned memory need no pinning.
package swiftcall
