// Package swiftasync invokes Swift async, async throws, actor-isolated, and
// @MainActor entry points from Go on darwin/arm64 with CGO_ENABLED=0.
//
// It sits above [swiftcall]'s low-level arm64 async funclets (x22 task context,
// x0..x7 arguments, x20 receiver/error) and [swiftruntime]'s ownership and
// concurrency bindings, providing a context-aware call lifecycle:
//
//   - Decodes the callee's async function pointer (direct Tu or actor dispatch
//     thunk TjTu) to obtain its entry point and per-callee frame size.
//   - Retains an object receiver (x20) across the entire call, including
//     suspensions, and releases it only after completion arrives.
//   - Allocates and pins a [swiftruntime.ManagedValue] for indirect resilient
//     results (passed in x0 ahead of declared arguments), checking x20 first on
//     resume and discarding the uninitialized buffer if the callee threw.
//   - Extracts thrown Swift errors from x20 as [*swiftruntime.SwiftError] and
//     releases the +1 Swift error box with swift_errorRelease.
//   - Delivers cooperative pre-enqueue cancellation when ctx is already
//     cancelled before enqueue, avoiding concurrent swift_task_cancel races
//     against task reclamation.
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
//	fn, err := swiftasync.ReadFunction(afpAddr)
//	if err != nil {
//	    return err
//	}
//	plan := swiftasync.Plan{Symbol: sym, Args: 1, Result: swiftasync.ResultWord}
//	got, err := rt.CallWord(ctx, plan, fn, 0, 41)
//
// # Main-actor isolation
//
// Tasks are enqueued onto Swift's global executor (swift_task_enqueueGlobal).
// A @MainActor callee hops to the main-actor executor in its own prologue,
// which enqueues onto libdispatch's main queue. Pair this package with
// [github.com/tmc/swiftgo/swiftmainloop.Loop] running on the process's main
// thread so main-actor calls resume and complete.
package swiftasync
