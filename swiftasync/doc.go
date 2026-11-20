// Package swiftasync invokes Swift async, async throws, actor-isolated, and
// @MainActor entry points from Go on darwin/arm64 with CGO_ENABLED=0.
//
// It sits above [swiftcall], [swiftruntime], and [swiftstring] with arm64
// swifttailcc entry and resume funclets (x22 async context, x0..x7 integer
// arguments, d0..d7 floating-point arguments, x20 receiver/error, x0..x3 and
// d0..d3 direct returns), providing a complete async call lifecycle:
//
//   - Decodes the callee's async function pointer (direct Tu or actor dispatch
//     thunk TjTu) to obtain its entry point and per-callee frame size.
//   - Retains an object or actor receiver (x20) across the entire call,
//     including suspensions, and releases it only after completion arrives.
//   - Captures direct single-word ([Runtime.CallWord]), owned 2-word String
//     ([Runtime.CallString]), and multi-register integer/floating-point
//     ([Runtime.CallDirect]) returns across x0..x3 and d0..d3.
//   - Allocates and pins a [swiftruntime.ManagedValue] for indirect resilient
//     and non-trivial struct results ([Runtime.CallIndirect], passed in x0 ahead
//     of declared integer arguments), checking x20 first on resume and
//     discarding the uninitialized buffer if the callee threw.
//   - Extracts thrown Swift errors from x20 as [*Error] (wrapping
//     [*swiftruntime.SwiftError] with qualified type name and localized
//     description) and releases the +1 error box exactly once with
//     swift_errorRelease.
//   - Delivers cooperative pre-enqueue cancellation when ctx is already
//     cancelled before enqueue, avoiding concurrent swift_task_cancel races
//     against task reclamation. Every call waits for Swift completion before
//     returning so borrowed receivers, borrowed arguments, and pinned result
//     buffers stay valid across suspensions.
//   - Drains in-flight calls cleanly on [Runtime.Shutdown] without hooking or
//     taking over Swift's global executor.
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
// # Main-actor isolation
//
// Tasks are enqueued onto Swift's global executor (swift_task_enqueueGlobal).
// A @MainActor callee hops to the main-actor executor in its own prologue,
// which enqueues onto libdispatch's main queue. Pair this package with
// [github.com/tmc/swiftgo/swiftmainloop.Loop] running on the process's main
// thread so main-actor calls resume and complete without activating AppKit or
// stealing focus.
package swiftasync
