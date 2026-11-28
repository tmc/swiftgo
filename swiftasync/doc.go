// Package swiftasync invokes Swift async, async throws, Swift 6 typed-throws,
// actor-isolated, @MainActor, and AsyncSequence/AsyncStream entry points from
// Go on darwin/arm64 with CGO_ENABLED=0.
//
// Basic usage:
//
//	rt, err := swiftasync.Open()
//	if err != nil {
//	    return err
//	}
//	defer rt.Close()
//
//	fn, err := rt.Lookup(afpSymbol)
//	if err != nil {
//	    return err
//	}
//	plan := swiftasync.Plan{Symbol: sym, Args: 1, Result: swiftasync.ResultString, Throws: true}
//	text, err := rt.CallString(ctx, plan, fn, 0, 42)
//
// # Call lifecycle
//
// On darwin/arm64, [Runtime] drives Swift's swifttailcc calling convention
// (x22 async context, x0..x7 integer arguments, d0..d7 floating-point
// arguments, x20 entry receiver / resume error, x0..x3 and d0..d3 direct
// returns) without hooking Swift's global executor or donating Go threads:
//
//   - [Runtime.Lookup] and [ReadFunction] decode a callee's async function
//     pointer (direct Tu or dispatch thunk TjTu) to obtain its entry point and
//     per-callee task-allocator frame size.
//   - When [Plan.Self] is set, [Runtime] retains the object or actor receiver
//     across the entire call (including suspensions) and releases it only after
//     completion. When [Plan.ValueSelf] is set, the caller supplies a pinned
//     value pointer in x20 without retain/release.
//   - [Runtime.CallVoid], [Runtime.CallWord], [Runtime.CallString],
//     [Runtime.CallDirect], [Runtime.CallIndirect], and
//     [Runtime.CallIndirectWithFloats] handle Void, scalar, owned String,
//     multi-register (including Void or scalar calls with floating-point
//     arguments), and indirect
//     [github.com/tmc/swiftgo/swiftruntime.ManagedValue] results.
//   - Untyped thrown Swift errors returned in x20 are extracted as [*Error]
//     (wrapping [*github.com/tmc/swiftgo/swiftruntime.SwiftError] with
//     qualified type name and localized description) and released once with
//     swift_errorRelease.
//   - Swift 6 typed throws (async throws(ConcreteError)) resume with x20 = 1
//     and deliver the concrete error directly ([TypedErrorDirect]) or into a
//     caller-allocated trailing buffer ([TypedErrorIndirect] via
//     [Runtime.CallTypedError] and [Runtime.CallIndirectTypedError]) as
//     [*TypedError].
//
// # Cancellation and shutdown
//
// Passing a cancelled or mid-flight-cancelled [context.Context] delivers
// cooperative cancellation via swift_task_cancel synchronized against
// completion before the Swift task is reclaimed. Every call waits for Swift
// completion before returning so borrowed receivers, arguments, and pinned
// result buffers remain valid across suspensions.
//
// [Runtime.Shutdown] rejects new calls and waits for all in-flight calls to
// complete (or until ctx expires) before closing an owned runtime handle.
//
// # Streams and readers
//
// [Runtime.OpenAsyncSequence] and [Runtime.OpenAsyncIterator] wrap Swift
// AsyncSequence, AsyncStream, and AsyncIteratorProtocol values in a pull-based
// [*Stream]. [Stream.Next] serializes iterator pulls, [Stream.All] yields an
// [iter.Seq2] sequence with no background goroutine, [Stream.Chan] bridges onto
// channels with cancellation cleanup, [Stream.Map] and [MapStream] transform
// elements, and [NewByteReader] and [NewChunkReader] adapt byte and chunk
// streams to [io.ReadCloser]. Always call [Stream.Close] when done (even after
// early break or cancellation) to release the underlying iterator.
//
// # Main-actor isolation
//
// Tasks are enqueued onto Swift's global executor (swift_task_enqueueGlobal).
// A @MainActor callee hops to the main-actor executor in its own prologue,
// which enqueues onto libdispatch's main queue. Run
// [github.com/tmc/swiftgo/swiftmainloop.Loop] on the process's main thread so
// main-actor calls resume and complete without activating AppKit.
//
// # Platforms
//
// Full Swift async execution requires darwin/arm64. On other platforms this
// package compiles cleanly with fail-closed runtime stubs ([Open] and runtime
// call methods return an unsupported-platform error), while portable types
// ([Plan], [Stream], [ByteReader], [ChunkReader], [Error], and [TypedError])
// remain usable.
package swiftasync
