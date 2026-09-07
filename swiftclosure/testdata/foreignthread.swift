// foreignthread.swift is the C2c witness for a callback delivered from a
// thread Go did not create. Its own module and its own slot, so nothing here
// can be confused with the C2a probe's storage.
//
// The closure is installed from whatever thread the Go test is on, and
// invoked from a pthread this module spawns. c2cSelfThread reports the
// calling thread's pthread identity, so the Go closure can call it from
// inside its own body and the test can compare that value with the one the
// installing thread saw. That comparison is the measurement: it is the Go
// func's own frame reporting which thread it ran on, not an inference from
// where the invocation was scheduled.
//
// Built the way a resilient framework is built, like escaping.swift, so the
// calls go through the public convention.
import Darwin

private var slot: (() -> Int)?
private var argSlot: ((Int) -> Int)?

@inline(never)
public func c2cInstall(_ f: @escaping () -> Int) {
    slot = f
}

@inline(never)
public func c2cInstallArg(_ f: @escaping (Int) -> Int) {
    argSlot = f
}

@inline(never)
public func c2cClear() {
    slot = nil
    argSlot = nil
}

// c2cSelfThread is the calling thread's pthread identity as an Int. Swift and
// Go both call it; the comparison of two answers is what names a thread.
@inline(never)
public func c2cSelfThread() -> Int {
    return Int(bitPattern: UInt(bitPattern: pthread_self()))
}

// Work is retained for the pthread entry independently of its caller. The
// worker consumes that retain; a failed create gives it back on the caller.
private final class Work {
    let body: () -> Int
    var result = 0
    init(_ body: @escaping () -> Int) { self.body = body }
}
private var threadError: Int32 = 0
public func c2cThreadError() -> Int { Int(threadError) }

private func joined(_ body: @escaping () -> Int) -> Int {
    threadError = 0
    var attributes = pthread_attr_t()
    threadError = pthread_attr_init(&attributes)
    guard threadError == 0 else { return Int.min }
    defer { pthread_attr_destroy(&attributes) }
    threadError = pthread_attr_setstacksize(&attributes, 512 * 1024)
    guard threadError == 0 else { return Int.min }

    let work = Work(body)
    let context = Unmanaged.passRetained(work).toOpaque()
    var thread: pthread_t?
    threadError = pthread_create(&thread, &attributes, { raw in
        let work = Unmanaged<Work>.fromOpaque(raw).takeRetainedValue()
        work.result = work.body()
        return nil
    }, context)
    guard threadError == 0 else {
        Unmanaged<Work>.fromOpaque(context).release()
        return Int.min
    }
    threadError = pthread_join(thread!, nil)
    // On join failure the worker still owns its reference. Do not read its
    // result or release that reference from the caller.
    guard threadError == 0 else { return Int.min }
    return work.result
}

@inline(never)
public func c2cCallOnForeignThread() -> Int {
    joined { slot?() ?? -1 }
}

@inline(never)
public func c2cCallArgOnForeignThread(_ v: Int) -> Int {
    joined { argSlot?(v) ?? -1 }
}

@inline(never)
public func c2cClearOnForeignThread() {
    _ = joined {
        slot = nil
        argSlot = nil
        return 0
    }
}
