// Package swiftmainloop runs macOS's main-thread CFRunLoop so that Swift work
// isolated to @MainActor executes and completes cleanly.
//
// Swift's main-actor executor enqueues continuations onto libdispatch's main
// queue, which runs only while the process's main thread drains it. Without a
// main-thread run loop, a @MainActor call enqueued from Go suspends
// indefinitely.
//
// [Loop.Run] drives CoreFoundation's CFRunLoopRunInMode rather than
// dispatch_main (which never returns) and does not initialize AppKit or
// NSApplication, so command-line tools and tests can shut down cleanly without
// activating a GUI or stealing keyboard focus. It installs no Swift executor
// hook and does not donate threads to Swift's global executor.
//
// All [Loop] instances share a single process-wide dispatch_async_f callback
// that dispatches Go closures by integer token, avoiding per-loop callback
// allocation and never passing Go pointers across C.
//
// # Main-thread requirement
//
// [Loop.Run] must be called on the OS main thread from a goroutine locked to
// it (typically by calling [runtime.LockOSThread] in an init function before
// main or TestMain runs):
//
//	func init() { runtime.LockOSThread() }
//
//	func main() {
//	    loop, err := swiftmainloop.New()
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    go func() {
//	        // Run @MainActor Swift work or enqueue main-thread callbacks.
//	        loop.Do(func() { fmt.Println("on main thread:", swiftmainloop.OnMainThread()) })
//	        loop.Stop()
//	    }()
//	    if err := loop.Run(); err != nil {
//	        log.Fatal(err)
//	    }
//	}
//
// # Platforms
//
// The run loop is supported on darwin. On non-darwin platforms this package
// compiles cleanly with fail-closed stubs: [New] and [Loop.Run] return an error
// wrapping [swiftcall.ErrUnsupportedPlatform], [Loop.Do] returns false, and
// other methods report inactive or zero state.
package swiftmainloop
