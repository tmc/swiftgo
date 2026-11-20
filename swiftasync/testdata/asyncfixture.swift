import Darwin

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
private var workerDeinitCount: Int = 0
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
public func readWorkerDeinits() -> Int { withLock { workerDeinitCount } }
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

public func asyncThrows(_ x: Int) async throws -> Int {
    await Task.yield()
    if x < 0 {
        throw BoxedError(x)
    }
    return x &* 5 &+ 1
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
