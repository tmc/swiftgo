import Darwin
import Foundation

private var stateLock = pthread_mutex_t()
private var lockReady: Bool = {
    pthread_mutex_init(&stateLock, nil)
    return true
}()

private func withLock<T>(_ body: () -> T) -> T {
    _ = lockReady
    pthread_mutex_lock(&stateLock)
    defer { pthread_mutex_unlock(&stateLock) }
    return body()
}

private var voidCount: Int = 0
private var errorDeinitCount: Int = 0
private var detailedErrorDeinitCount: Int = 0
private var workerDeinitCount: Int = 0
private var payloadRefDeinitCount: Int = 0
private var counterDeinitCount: Int = 0
private var lastBodyThread: Int = 0

private var actorCompleted: Int = 0
private var actorActive: Int = 0
private var actorOverlaps: Int = 0
private var actorSuspended: Int = 0
private var actorReenters: Int = 0

private var mainRuns: Int = 0
private var offMainRuns: Int = 0
private var mainResumedOnMain: Int = 0
private var mainResumedOffMain: Int = 0

private func currentThreadID() -> Int {
    Int(bitPattern: pthread_self())
}

public func resetCounters() {
    withLock {
        voidCount = 0
        actorCompleted = 0
        actorActive = 0
        actorOverlaps = 0
        actorSuspended = 0
        actorReenters = 0
        mainRuns = 0
        offMainRuns = 0
        mainResumedOnMain = 0
        mainResumedOffMain = 0
    }
}

public func readVoidCount() -> Int { withLock { voidCount } }
public func readErrorDeinits() -> Int { withLock { errorDeinitCount } }
public func readDetailedErrorDeinits() -> Int { withLock { detailedErrorDeinitCount } }
public func readWorkerDeinits() -> Int { withLock { workerDeinitCount } }
public func readPayloadRefDeinits() -> Int { withLock { payloadRefDeinitCount } }
public func readCounterDeinits() -> Int { withLock { counterDeinitCount } }
public func readLastBodyThread() -> Int { withLock { lastBodyThread } }
public func bodyRanOnThisThread() -> Bool {
    let tid = currentThreadID()
    return withLock { lastBodyThread == tid }
}
public func readActorCompleted() -> Int { withLock { actorCompleted } }
public func readActorOverlaps() -> Int { withLock { actorOverlaps } }
public func readActorReenters() -> Int { withLock { actorReenters } }
public func readMainRuns() -> Int { withLock { mainRuns } }
public func readOffMainRuns() -> Int { withLock { offMainRuns } }
public func readMainResumedOnMain() -> Int { withLock { mainResumedOnMain } }
public func readMainResumedOffMain() -> Int { withLock { mainResumedOffMain } }

public final class BoxedError: Error {
    public let code: Int
    public init(_ code: Int) { self.code = code }
    deinit {
        withLock { errorDeinitCount &+= 1 }
    }
}

public final class DetailedError: Error, LocalizedError {
    public let code: Int
    public init(_ code: Int) { self.code = code }
    public var errorDescription: String? {
        "detailed async error \(code)"
    }
    deinit {
        withLock { detailedErrorDeinitCount &+= 1 }
    }
}

public func asyncWrap(_ x: Int) async -> Int {
    x &+ 1
}

public func asyncYield(_ x: Int) async -> Int {
    await Task.yield()
    let tid = currentThreadID()
    withLock { lastBodyThread = tid }
    return x &* 3 &+ 1
}

public func asyncVoid(_ delta: Int) async {
    await Task.yield()
    withLock { voidCount &+= delta }
}

public func asyncVoidFloat(_ x: Double) async {
    await Task.yield()
    withLock { voidCount &+= Int(x * 100.0) }
}

public func asyncThrows(_ x: Int) async throws -> Int {
    await Task.yield()
    if x < 0 {
        throw BoxedError(x)
    }
    return x &* 5 &+ 1
}

public func asyncThrowsDetailed(_ x: Int) async throws -> Int {
    await Task.yield()
    if x < 0 {
        throw DetailedError(x)
    }
    return x &* 7 &+ 2
}

public func asyncCancelPoll(_ x: Int) async -> Int {
    if Task.isCancelled {
        return -1
    }
    await Task.yield()
    if Task.isCancelled {
        return -1
    }
    return x &+ 2
}

public func asyncString(_ x: Int, _ long: Bool) async -> String {
    await Task.yield()
    if long {
        return "swiftasync-heap-string-payload-\(x)-0123456789abcdef"
    }
    return "ok-\(x)"
}

public func asyncStringThrows(_ x: Int, _ long: Bool) async throws -> String {
    await Task.yield()
    if x < 0 {
        throw DetailedError(x)
    }
    if long {
        return "swiftasync-heap-throws-payload-\(x)-0123456789abcdef"
    }
    return "ok-\(x)"
}

public func asyncStringLen(_ s: String) async -> Int {
    await Task.yield()
    return s.utf8.count
}

public func asyncPairInts(_ x: Int) async -> (Int, Int) {
    await Task.yield()
    return (x &+ 1, x &* 2)
}

public func asyncQuadInts(_ x: Int) async -> (Int, Int, Int, Int) {
    await Task.yield()
    return (x, x &+ 10, x &+ 20, x &+ 30)
}

public func asyncQuadIntsThrows(_ x: Int) async throws -> (Int, Int, Int, Int) {
    await Task.yield()
    if x < 0 {
        throw DetailedError(x)
    }
    return (x, x &* 2, x &* 3, x &* 4)
}

public func asyncDouble(_ x: Double) async -> Double {
    await Task.yield()
    return x * 2.0 + 0.5
}

public func asyncDoublePair(_ x: Double, _ y: Double) async -> (Double, Double) {
    await Task.yield()
    return (x + y, x - y)
}

public func asyncMixed(_ a: Int, _ b: Double) async -> (Int, Double) {
    await Task.yield()
    return (a &+ 100, b * 3.0)
}

public func asyncMixedThrows(_ a: Int, _ b: Double) async throws -> (Int, Double) {
    await Task.yield()
    if a < 0 {
        throw DetailedError(a)
    }
    return (a &+ 100, b * 3.0)
}

public struct AsyncPair {
    public var a: Int
    public var b: Int
    public init(a: Int, b: Int) {
        self.a = a
        self.b = b
    }
    public var code: Int {
        a &* 1000 &+ b
    }
    public static func specialize(_ a: Int, _ b: Int) async throws -> AsyncPair {
        await Task.yield()
        if a < 0 {
            throw BoxedError(a)
        }
        return AsyncPair(a: a &* 2, b: b &* 2)
    }
}

public func asyncMakePair(_ a: Int, _ b: Int) async -> AsyncPair {
    await Task.yield()
    return AsyncPair(a: a &+ 1, b: b &+ 1)
}

public func asyncMakePairThrows(_ a: Int, _ b: Int) async throws -> AsyncPair {
    await Task.yield()
    if a < 0 {
        throw BoxedError(a)
    }
    return AsyncPair(a: a &* 2, b: b &* 2)
}

public final class PayloadRef {
    public let tag: Int
    public init(_ tag: Int) {
        self.tag = tag
    }
    deinit {
        withLock { payloadRefDeinitCount &+= 1 }
    }
}

public struct AsyncRecord {
    public var tag: Int
    public var label: String
    public var ref: PayloadRef
    public init(tag: Int, label: String, ref: PayloadRef) {
        self.tag = tag
        self.label = label
        self.ref = ref
    }
    public var tagValue: Int {
        tag &* 10 &+ ref.tag
    }
    public var labelLen: Int {
        label.utf8.count
    }
}

public func asyncMakeRecord(_ tag: Int) async -> AsyncRecord {
    await Task.yield()
    let label = "resilient-record-payload-\(tag)-heap-allocated-string"
    return AsyncRecord(tag: tag, label: label, ref: PayloadRef(tag &+ 1))
}

public func asyncMakeRecordFloat(_ tag: Int, _ scale: Double) async -> AsyncRecord {
    await Task.yield()
    let scaled = tag &+ Int(scale)
    let label = "resilient-record-float-\(scaled)-heap-allocated-string"
    return AsyncRecord(tag: scaled, label: label, ref: PayloadRef(scaled &+ 1))
}

public func asyncMakeRecordThrows(_ tag: Int) async throws -> AsyncRecord {
    let transient = PayloadRef(tag)
    let label = "resilient-record-throws-\(tag)-heap-allocated-string"
    await Task.yield()
    if tag < 0 {
        _ = transient.tag + label.utf8.count
        throw DetailedError(tag)
    }
    return AsyncRecord(tag: tag, label: label, ref: transient)
}

public final class AsyncWorker {
    public let base: Int
    public init(base: Int) {
        self.base = base
    }
    deinit {
        withLock { workerDeinitCount &+= 1 }
    }
    public func step(_ delta: Int) async throws -> Int {
        await Task.yield()
        if delta < 0 {
            throw BoxedError(delta)
        }
        return base &* 10 &+ delta
    }
}

public func makeWorker(_ base: Int) -> AsyncWorker {
    AsyncWorker(base: base)
}

public actor AsyncCounter {
    private var total: Int = 0
    public init() {}
    deinit {
        withLock { counterDeinitCount &+= 1 }
    }

    public func step(_ x: Int) async -> Int {
        withLock {
            actorActive &+= 1
            if actorActive > 1 {
                actorOverlaps &+= 1
            }
        }
        total &+= x
        // Small CPU spin inside actor isolation so any overlap is observable.
        var acc = x
        for i in 0..<200 {
            acc = acc &+ (i & 1)
        }
        withLock {
            actorActive &-= 1
            actorCompleted &+= 1
        }
        return x &+ 1 &+ (acc &- acc)
    }

    public func stepYield(_ x: Int) async -> Int {
        withLock {
            actorActive &+= 1
            if actorActive > 1 {
                actorOverlaps &+= 1
            }
            if actorSuspended > 0 {
                actorReenters &+= 1
            }
            actorSuspended &+= 1
            actorActive &-= 1
        }
        await Task.yield()
        withLock {
            actorActive &+= 1
            if actorActive > 1 {
                actorOverlaps &+= 1
            }
            actorSuspended &-= 1
            actorActive &-= 1
            actorCompleted &+= 1
        }
        return x &+ 1
    }

    public func stepCancelPoll(_ x: Int) async -> Int {
        if Task.isCancelled {
            return -1
        }
        await Task.yield()
        if Task.isCancelled {
            return -1
        }
        return x &+ 2
    }

    public func stepThrows(_ x: Int) async throws -> Int {
        await Task.yield()
        if x < 0 {
            throw DetailedError(x)
        }
        total &+= x
        return x &+ 10
    }

    public func greet(_ x: Int, _ long: Bool) async -> String {
        await Task.yield()
        total &+= x
        if long {
            return "actor-greeting-heap-payload-\(x)-0123456789abcdef"
        }
        return "hi-\(x)"
    }

    public func makeRecord(_ tag: Int) async throws -> AsyncRecord {
        await Task.yield()
        if tag < 0 {
            throw DetailedError(tag)
        }
        total &+= tag
        return AsyncRecord(
            tag: tag,
            label: "actor-record-heap-payload-\(tag)-0123456789abcdef",
            ref: PayloadRef(tag &+ 2)
        )
    }
}

public func makeCounter() -> AsyncCounter {
    AsyncCounter()
}

@MainActor
public func mainStep(_ x: Int) async -> Int {
    let onMain = pthread_main_np() != 0
    withLock {
        if onMain {
            mainRuns &+= 1
        } else {
            offMainRuns &+= 1
        }
    }
    return x &+ 1
}

@MainActor
public func mainYield(_ x: Int) async -> Int {
    let before = pthread_main_np() != 0
    withLock {
        if before {
            mainRuns &+= 1
        } else {
            offMainRuns &+= 1
        }
    }
    await Task.yield()
    let after = pthread_main_np() != 0
    withLock {
        if after {
            mainResumedOnMain &+= 1
        } else {
            mainResumedOffMain &+= 1
        }
    }
    return x &+ 1
}

@MainActor
public func mainCancelPoll(_ x: Int) async -> Int {
    if Task.isCancelled {
        return -1
    }
    await Task.yield()
    if Task.isCancelled {
        return -1
    }
    return x &+ 2
}

@MainActor
public func mainString(_ x: Int, _ long: Bool) async throws -> String {
    let before = pthread_main_np() != 0
    withLock {
        if before { mainRuns &+= 1 } else { offMainRuns &+= 1 }
    }
    await Task.yield()
    let after = pthread_main_np() != 0
    withLock {
        if after { mainResumedOnMain &+= 1 } else { mainResumedOffMain &+= 1 }
    }
    if x < 0 {
        throw DetailedError(x)
    }
    if long {
        return "main-actor-heap-string-\(x)-0123456789abcdef"
    }
    return "m-\(x)"
}

@MainActor
public func mainRecord(_ tag: Int) async throws -> AsyncRecord {
    let before = pthread_main_np() != 0
    withLock {
        if before { mainRuns &+= 1 } else { offMainRuns &+= 1 }
    }
    await Task.yield()
    let after = pthread_main_np() != 0
    withLock {
        if after { mainResumedOnMain &+= 1 } else { mainResumedOffMain &+= 1 }
    }
    if tag < 0 {
        throw DetailedError(tag)
    }
    return AsyncRecord(
        tag: tag,
        label: "main-actor-record-heap-\(tag)-0123456789abcdef",
        ref: PayloadRef(tag &+ 3)
    )
}
