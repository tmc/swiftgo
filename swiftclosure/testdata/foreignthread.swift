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
import Foundation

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

// c2cCallOnForeignThread invokes the installed closure on a thread this
// module spawns and joins. The join is what makes the answer a measurement of
// the callback and not of the scheduler.
@inline(never)
public func c2cCallOnForeignThread() -> Int {
    var result = -1
    let sem = DispatchSemaphore(value: 0)
    let t = Thread {
        result = slot?() ?? -1
        sem.signal()
    }
    t.stackSize = 512 * 1024
    t.start()
    sem.wait()
    return result
}

// c2cCallArgOnForeignThread is the same for a closure that takes a value.
@inline(never)
public func c2cCallArgOnForeignThread(_ v: Int) -> Int {
    var result = -1
    let sem = DispatchSemaphore(value: 0)
    let t = Thread {
        result = argSlot?(v) ?? -1
        sem.signal()
    }
    t.stackSize = 512 * 1024
    t.start()
    sem.wait()
    return result
}

// c2cClearOnForeignThread drops both slots from a foreign thread, so the last
// release -- and therefore the context's destroy hook, which is also Go code
// -- runs on a thread Go did not create.
@inline(never)
public func c2cClearOnForeignThread() {
    let sem = DispatchSemaphore(value: 0)
    let t = Thread {
        slot = nil
        argSlot = nil
        sem.signal()
    }
    t.stackSize = 512 * 1024
    t.start()
    sem.wait()
}
