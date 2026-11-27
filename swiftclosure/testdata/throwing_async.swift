import Dispatch
import Foundation
#if canImport(Darwin)
import Darwin
#endif

public struct ResilientVal {
    public var label: String
    public var count: Int
    public init(label: String, count: Int) {
        self.label = label
        self.count = count
    }
}

public func makeResilientVal(_ label: String, _ count: Int) -> ResilientVal {
    ResilientVal(label: label, count: count)
}

public func readResilientVal(_ v: ResilientVal) -> String {
    "\(v.label):\(v.count)"
}

// --- Nonescaping throwing callers ---

public func callNoEscapeThrowInt(_ f: () throws -> Int) -> String {
    do {
        let v = try f()
        return "ok:\(v)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowIntArg(_ x: Int, _ f: (Int) throws -> Int) -> String {
    do {
        let v = try f(x)
        return "ok:\(v)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowString(_ f: () throws -> String) -> String {
    do {
        let v = try f()
        return "ok:\(v)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowStringMap(_ s: String, _ f: (String) throws -> String) -> String {
    do {
        let v = try f(s)
        return "ok:\(v)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowStringConsumeMap(_ s: consuming String, _ f: (consuming String) throws -> String) -> String {
    do {
        let v = try f(s)
        return "ok:\(v)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowVal(_ x: ResilientVal, _ f: (ResilientVal) throws -> ResilientVal) -> String {
    do {
        let v = try f(x)
        return "ok:\(v.label):\(v.count)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowValConsume(_ x: consuming ResilientVal, _ f: (consuming ResilientVal) throws -> ResilientVal) -> String {
    do {
        let v = try f(x)
        return "ok:\(v.label):\(v.count)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callNoEscapeThrowNSErrorInfo(_ f: () throws -> Int) -> String {
    do {
        let v = try f()
        return "ok:\(v)"
    } catch let e as NSError {
        return "nserr:\(e.domain):\(e.code):\(e.localizedDescription)"
    } catch {
        return "other:\(error)"
    }
}

// Loop helpers for fixture.Balance (zero-leak proofs).
public func loopNoEscapeThrowIntNoDesc(_ n: Int, _ f: (Int) throws -> Int) -> Int {
    var caught = 0
    for i in 0..<n {
        do {
            caught += try f(i)
        } catch {
            caught += 1
        }
    }
    return caught
}

public func loopNoEscapeThrowInt(_ n: Int, _ f: (Int) throws -> Int) -> Int {
    var caught = 0
    for i in 0..<n {
        do {
            caught += try f(i)
        } catch {
            caught += error.localizedDescription.utf8.count
        }
    }
    return caught
}

public func loopNoEscapeThrowValConsume(_ n: Int, _ f: (consuming ResilientVal) throws -> ResilientVal) -> Int {
    var acc = 0
    for i in 0..<n {
        // Heap-backed (>15 bytes) String inside ResilientVal so any missing Destroy leaks malloc blocks.
        let v = ResilientVal(label: "heap-backed-resilient-label-\(i)", count: i)
        do {
            let out = try f(v)
            acc += out.label.utf8.count + out.count
        } catch {
            acc += error.localizedDescription.utf8.count
        }
    }
    return acc
}

public func loopLeakControl(_ n: Int) -> Int {
    var acc = 0
    for i in 0..<n {
        let err = NSError(
            domain: "swiftgo",
            code: 1,
            userInfo: [NSLocalizedDescriptionKey: "deliberately-leaked-error-\(i)"]
        )
        _ = Unmanaged.passRetained(err)
        acc += i
    }
    return acc
}

// --- Escaping throwing storage and callers ---

private var escThrowIntA: (() throws -> Int)?
private var escThrowIntB: (() throws -> Int)?
private var escThrowIntArg: ((Int) throws -> Int)?
private var escThrowStr: (() throws -> String)?
private var escThrowStrConsume: ((consuming String) throws -> String)?
private var escThrowValConsume: ((consuming ResilientVal) throws -> ResilientVal)?

public func installEscThrowIntA(_ f: @escaping () throws -> Int) { escThrowIntA = f }
public func copyEscThrowIntAToB() { escThrowIntB = escThrowIntA }
public func clearEscThrowIntA() { escThrowIntA = nil }
public func clearEscThrowIntB() { escThrowIntB = nil }

public func callEscThrowIntA() -> String {
    guard let f = escThrowIntA else { return "none" }
    do {
        return "ok:\(try f())"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callEscThrowIntB() -> String {
    guard let f = escThrowIntB else { return "none" }
    do {
        return "ok:\(try f())"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func installEscThrowIntArg(_ f: @escaping (Int) throws -> Int) { escThrowIntArg = f }
public func clearEscThrowIntArg() { escThrowIntArg = nil }
public func callEscThrowIntArg(_ x: Int) -> String {
    guard let f = escThrowIntArg else { return "none" }
    do {
        return "ok:\(try f(x))"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func installEscThrowStr(_ f: @escaping () throws -> String) { escThrowStr = f }
public func clearEscThrowStr() { escThrowStr = nil }
public func callEscThrowStr() -> String {
    guard let f = escThrowStr else { return "none" }
    do {
        return "ok:\(try f())"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func installEscThrowStrConsume(_ f: @escaping (consuming String) throws -> String) { escThrowStrConsume = f }
public func clearEscThrowStrConsume() { escThrowStrConsume = nil }
public func callEscThrowStrConsume(_ s: consuming String) -> String {
    guard let f = escThrowStrConsume else { return "none" }
    do {
        return "ok:\(try f(s))"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func installEscThrowValConsume(_ f: @escaping (consuming ResilientVal) throws -> ResilientVal) { escThrowValConsume = f }
public func clearEscThrowValConsume() { escThrowValConsume = nil }
public func callEscThrowValConsume(_ v: consuming ResilientVal) -> String {
    guard let f = escThrowValConsume else { return "none" }
    do {
        let out = try f(v)
        return "ok:\(out.label):\(out.count)"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

// Foreign pthread caller (no ObjC autorelease pool on thread).
private final class ThreadResultBox {
    var result: String = ""
}

private func runEscThrowIntAOnThread(_ raw: UnsafeMutableRawPointer) -> UnsafeMutableRawPointer? {
    let box = Unmanaged<ThreadResultBox>.fromOpaque(raw).takeUnretainedValue()
    box.result = callEscThrowIntA()
    return nil
}

public func callEscThrowIntAOnForeignThread() -> String {
    let box = ThreadResultBox()
    let raw = Unmanaged.passUnretained(box).toOpaque()
    var tid: pthread_t?
    let rc = pthread_create(&tid, nil, runEscThrowIntAOnThread, raw)
    if rc != 0 {
        return "pthread_create:\(rc)"
    }
    if let t = tid {
        pthread_join(t, nil)
    }
    return box.result
}

// --- Async escaping / @Sendable closure callers ---

private var escAsyncIntA: (@Sendable () async -> Int)?
private var escAsyncIntB: (@Sendable () async -> Int)?
private var escAsyncThrowInt: (@Sendable () async throws -> Int)?

public func installEscAsyncIntA(_ f: @escaping @Sendable () async -> Int) { escAsyncIntA = f }
public func copyEscAsyncIntAToB() { escAsyncIntB = escAsyncIntA }
public func clearEscAsyncIntA() { escAsyncIntA = nil }
public func clearEscAsyncIntB() { escAsyncIntB = nil }

public func callEscAsyncIntA() async -> Int {
    guard let f = escAsyncIntA else { return -999 }
    return await f()
}

public func callEscAsyncIntB() async -> Int {
    guard let f = escAsyncIntB else { return -999 }
    return await f()
}

public func installEscAsyncThrowInt(_ f: @escaping @Sendable () async throws -> Int) { escAsyncThrowInt = f }
public func clearEscAsyncThrowInt() { escAsyncThrowInt = nil }
public func callEscAsyncThrowInt() async -> String {
    guard let f = escAsyncThrowInt else { return "none" }
    do {
        return "ok:\(try await f())"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callAsyncInt(_ f: @escaping @Sendable () async -> Int) async -> Int {
    await f()
}

public func callAsyncIntArg(_ x: Int, _ f: @escaping @Sendable (Int) async -> Int) async -> Int {
    await f(x)
}

public func callAsyncThrowInt(_ f: @escaping @Sendable () async throws -> Int) async -> String {
    do {
        return "ok:\(try await f())"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callAsyncThrowIntArg(_ x: Int, _ f: @escaping @Sendable (Int) async throws -> Int) async -> String {
    do {
        return "ok:\(try await f(x))"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callAsyncString(_ f: @escaping @Sendable () async -> String) async -> String {
    await f()
}

public func callAsyncThrowString(_ f: @escaping @Sendable () async throws -> String) async -> String {
    do {
        return "ok:\(try await f())"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callAsyncConcurrent(_ n: Int, _ f: @escaping @Sendable (Int) async -> Int) async -> Int {
    await withTaskGroup(of: Int.self) { group in
        for i in 0..<n {
            group.addTask {
                await f(i)
            }
        }
        var sum = 0
        for await v in group {
            sum += v
        }
        return sum
    }
}

public func loopAsyncThrowInt(_ n: Int, _ f: @escaping @Sendable (Int) async throws -> Int) async -> Int {
    var acc = 0
    for i in 0..<n {
        do {
            acc += try await f(i)
        } catch {
            acc += error.localizedDescription.utf8.count
        }
    }
    return acc
}

// Synchronous driver for async throwing closures using Swift's native Task +
// DispatchSemaphore, allowing fuzz tests to exercise swiftclosure's async
// trampoline directly without routing through swiftasync's entry trampoline.
public func callAsyncThrowIntSync(_ f: @escaping @Sendable () async throws -> Int) -> String {
    final class Box: @unchecked Sendable {
        var work: (@Sendable () async throws -> Int)?
        var result: String = ""
        init(_ f: @escaping @Sendable () async throws -> Int) { self.work = f }
    }
    let box = Box(f)
    let sem = DispatchSemaphore(value: 0)
    Task {
        do {
            let v = try await box.work!()
            box.result = "ok:\(v)"
        } catch {
            box.result = "err:\(error.localizedDescription)"
        }
        box.work = nil
        sem.signal()
    }
    sem.wait()
    return box.result
}

// --- Async Void / throwing Void closure callers ---

private var escAsyncVoidA: (@Sendable () async -> Void)?
private var escAsyncVoidB: (@Sendable () async -> Void)?
private var escAsyncThrowVoid: (@Sendable () async throws -> Void)?

public func installEscAsyncVoidA(_ f: @escaping @Sendable () async -> Void) { escAsyncVoidA = f }
public func copyEscAsyncVoidAToB() { escAsyncVoidB = escAsyncVoidA }
public func clearEscAsyncVoidA() { escAsyncVoidA = nil }
public func clearEscAsyncVoidB() { escAsyncVoidB = nil }

public func callEscAsyncVoidA() async {
    guard let f = escAsyncVoidA else { return }
    await f()
}

public func callEscAsyncVoidB() async {
    guard let f = escAsyncVoidB else { return }
    await f()
}

public func installEscAsyncThrowVoid(_ f: @escaping @Sendable () async throws -> Void) { escAsyncThrowVoid = f }
public func clearEscAsyncThrowVoid() { escAsyncThrowVoid = nil }
public func callEscAsyncThrowVoid() async -> String {
    guard let f = escAsyncThrowVoid else { return "none" }
    do {
        try await f()
        return "ok"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callAsyncVoid(_ f: @escaping @Sendable () async -> Void) async {
    await f()
}

public func callAsyncVoidInTask(_ f: @escaping @Sendable () async -> Void) -> String {
    final class Box: @unchecked Sendable {
        var work: (@Sendable () async -> Void)?
        init(_ f: @escaping @Sendable () async -> Void) { self.work = f }
    }
    let box = Box(f)
    let sem = DispatchSemaphore(value: 0)
    Task {
        await box.work!()
        box.work = nil
        sem.signal()
    }
    sem.wait()
    return "ok"
}

public func callAsyncVoidMainActorIsolated(_ f: @isolated(any) @Sendable () async -> Void) -> Bool {
    guard let iso = f.isolation else { return false }
    return iso === MainActor.shared
}

public func callAsyncVoidConcurrent(_ n: Int, _ f: @escaping @Sendable () async -> Void) async {
    await withTaskGroup(of: Void.self) { group in
        for _ in 0..<n {
            group.addTask {
                await f()
            }
        }
        await group.waitForAll()
    }
}

public func callAsyncThrowVoid(_ f: @escaping @Sendable () async throws -> Void) async -> String {
    do {
        try await f()
        return "ok"
    } catch {
        return "err:\(error.localizedDescription)"
    }
}

public func callAsyncThrowVoidInTask(_ f: @escaping @Sendable () async throws -> Void) -> String {
    final class Box: @unchecked Sendable {
        var work: (@Sendable () async throws -> Void)?
        var result: String = ""
        init(_ f: @escaping @Sendable () async throws -> Void) { self.work = f }
    }
    let box = Box(f)
    let sem = DispatchSemaphore(value: 0)
    Task {
        do {
            try await box.work!()
            box.result = "ok"
        } catch {
            box.result = "err:\(error.localizedDescription)"
        }
        box.work = nil
        sem.signal()
    }
    sem.wait()
    return box.result
}

public func loopAsyncVoid(_ n: Int, _ f: @escaping @Sendable () async -> Void) async -> Int {
    for _ in 0..<n {
        await f()
    }
    return n
}

public func loopAsyncThrowVoid(_ n: Int, _ f: @escaping @Sendable () async throws -> Void) async -> Int {
    var acc = 0
    for _ in 0..<n {
        do {
            try await f()
            acc += 1
        } catch {
            acc += error.localizedDescription.utf8.count
        }
    }
    return acc
}
