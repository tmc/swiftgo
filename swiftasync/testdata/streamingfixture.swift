import Darwin
import Foundation

private var streamLock = pthread_mutex_t()
private var streamLockReady: Bool = {
    pthread_mutex_init(&streamLock, nil)
    return true
}()

private func withStreamLock<T>(_ body: () -> T) -> T {
    _ = streamLockReady
    pthread_mutex_lock(&streamLock)
    defer { pthread_mutex_unlock(&streamLock) }
    return body()
}

private var cancelHandlerCount: Int = 0
private var streamRefDeinits: Int = 0
private var streamErrorDeinits: Int = 0
private var typedClassErrorDeinits: Int = 0
private var typedPayloadDeinits: Int = 0
private var typedWorkerDeinits: Int = 0

public func resetStreamCounters() {
    withStreamLock {
        cancelHandlerCount = 0
    }
}

public func readCancelHandlerCount() -> Int { withStreamLock { cancelHandlerCount } }
public func readStreamRefDeinits() -> Int { withStreamLock { streamRefDeinits } }
public func readStreamErrorDeinits() -> Int { withStreamLock { streamErrorDeinits } }
public func readTypedClassErrorDeinits() -> Int { withStreamLock { typedClassErrorDeinits } }
public func readTypedPayloadDeinits() -> Int { withStreamLock { typedPayloadDeinits } }
public func readTypedWorkerDeinits() -> Int { withStreamLock { typedWorkerDeinits } }

// MARK: - 1. Mid-flight cooperative cancellation fixtures

private final class CancelWaitState: @unchecked Sendable {
    var lock = pthread_mutex_t()
    var cont: CheckedContinuation<Int, Error>?
    var finished = false
    init() { pthread_mutex_init(&lock, nil) }
    deinit { pthread_mutex_destroy(&lock) }

    func install(_ c: CheckedContinuation<Int, Error>) {
        pthread_mutex_lock(&lock)
        if finished {
            pthread_mutex_unlock(&lock)
            c.resume(throwing: CancellationError())
            return
        }
        cont = c
        pthread_mutex_unlock(&lock)
    }

    func cancel() {
        pthread_mutex_lock(&lock)
        finished = true
        let c = cont
        cont = nil
        pthread_mutex_unlock(&lock)
        withStreamLock { cancelHandlerCount &+= 1 }
        c?.resume(throwing: CancellationError())
    }
}

public func asyncWaitCancellationHandler() async throws -> Int {
    let state = CancelWaitState()
    return try await withTaskCancellationHandler {
        try await withCheckedThrowingContinuation { cont in
            state.install(cont)
        }
    } onCancel: {
        state.cancel()
    }
}

public func asyncWaitSleepCancel() async throws -> Int {
    try Task.checkCancellation()
    try await Task.sleep(nanoseconds: 10_000_000_000)
    return 999
}

public func asyncCancelRace(_ yields: Int) async -> Int {
    if Task.isCancelled {
        return -1
    }
    let steps = yields < 0 ? 0 : (yields > 8 ? 8 : yields)
    for _ in 0..<steps {
        await Task.yield()
        if Task.isCancelled {
            return -1
        }
    }
    return 100 &+ yields
}

public func asyncWaitCancelRecord(_ tag: Int) async throws -> StreamRecord {
    let transient = StreamRef(tag)
    try await Task.sleep(nanoseconds: 10_000_000_000)
    return StreamRecord(id: tag, label: "never-reached-\(tag)", ref: transient)
}

// MARK: - 2. AsyncSequence / AsyncStream fixtures

public final class StreamRef: @unchecked Sendable {
    public let tag: Int
    public init(_ tag: Int) { self.tag = tag }
    deinit {
        withStreamLock { streamRefDeinits &+= 1 }
    }
}

public struct StreamRecord: Sendable {
    public var id: Int
    public var label: String
    public var ref: StreamRef
    public init(id: Int, label: String, ref: StreamRef) {
        self.id = id
        self.label = label
        self.ref = ref
    }
    public var score: Int { id &* 100 &+ ref.tag }
    public var labelLen: Int { label.utf8.count }
}

public final class StreamFailure: Error, LocalizedError, @unchecked Sendable {
    public let code: Int
    public init(_ code: Int) { self.code = code }
    public var errorDescription: String? { "stream failed at \(code)" }
    deinit {
        withStreamLock { streamErrorDeinits &+= 1 }
    }
}

public func makeIntAsyncStream(_ count: Int) -> AsyncStream<Int> {
    AsyncStream { cont in
        for i in 0..<count {
            cont.yield(i &* 10 &+ 1)
        }
        cont.finish()
    }
}

public func makeIntAsyncStreamIter(_ count: Int) -> AsyncStream<Int>.Iterator {
    makeIntAsyncStream(count).makeAsyncIterator()
}

public func makeStringAsyncStream(_ count: Int) -> AsyncStream<String> {
    AsyncStream { cont in
        for i in 0..<count {
            cont.yield("swift-async-stream-heap-string-\(i)-0123456789abcdef")
        }
        cont.finish()
    }
}

public struct ThrowingIntSeq: AsyncSequence {
    public typealias Element = Int
    public let limit: Int
    public let failAt: Int
    public init(limit: Int, failAt: Int) {
        self.limit = limit
        self.failAt = failAt
    }

    public struct AsyncIterator: AsyncIteratorProtocol {
        var cur: Int = 0
        let limit: Int
        let failAt: Int
        public mutating func next() async throws -> Int? {
            await Task.yield()
            try Task.checkCancellation()
            if failAt >= 0 && cur == failAt {
                throw StreamFailure(cur)
            }
            if cur >= limit {
                return nil
            }
            let v = cur &* 3 &+ 7
            cur += 1
            return v
        }
    }

    public func makeAsyncIterator() -> AsyncIterator {
        AsyncIterator(limit: limit, failAt: failAt)
    }
}

public func makeThrowingIntSeq(_ limit: Int, _ failAt: Int) -> ThrowingIntSeq {
    ThrowingIntSeq(limit: limit, failAt: failAt)
}

public func makeThrowingIntIter(_ limit: Int, _ failAt: Int) -> ThrowingIntSeq.AsyncIterator {
    ThrowingIntSeq(limit: limit, failAt: failAt).makeAsyncIterator()
}

public struct ThrowingRecordSeq: AsyncSequence {
    public typealias Element = StreamRecord
    public let limit: Int
    public let failAt: Int
    public init(limit: Int, failAt: Int) {
        self.limit = limit
        self.failAt = failAt
    }

    public struct AsyncIterator: AsyncIteratorProtocol {
        var cur: Int = 0
        let limit: Int
        let failAt: Int
        public mutating func next() async throws -> StreamRecord? {
            await Task.yield()
            try Task.checkCancellation()
            if failAt >= 0 && cur == failAt {
                throw StreamFailure(cur)
            }
            if cur >= limit {
                return nil
            }
            let id = cur
            cur += 1
            return StreamRecord(
                id: id,
                label: "record-stream-heap-label-\(id)-0123456789abcdef",
                ref: StreamRef(id &+ 5)
            )
        }
    }

    public func makeAsyncIterator() -> AsyncIterator {
        AsyncIterator(limit: limit, failAt: failAt)
    }
}

public func makeThrowingRecordSeq(_ limit: Int, _ failAt: Int) -> ThrowingRecordSeq {
    ThrowingRecordSeq(limit: limit, failAt: failAt)
}

// Go chan -> Swift AsyncStream bridges via AsyncStream.makeStream()
public final class IntStreamBridge: @unchecked Sendable {
    public let stream: AsyncStream<Int>
    private let continuation: AsyncStream<Int>.Continuation

    public init() {
        let (s, c) = AsyncStream.makeStream(of: Int.self)
        self.stream = s
        self.continuation = c
    }

    public func yield(_ value: Int) {
        _ = continuation.yield(value)
    }

    public func finish() {
        continuation.finish()
    }

    public func makeIterator() -> AsyncStream<Int>.Iterator {
        stream.makeAsyncIterator()
    }

    public func consumeSum() async -> Int {
        var total = 0
        for await v in stream {
            total &+= v
        }
        return total
    }
}

public func makeIntStreamBridge() -> IntStreamBridge {
    IntStreamBridge()
}

public final class StringStreamBridge: @unchecked Sendable {
    public let stream: AsyncStream<String>
    private let continuation: AsyncStream<String>.Continuation

    public init() {
        let (s, c) = AsyncStream.makeStream(of: String.self)
        self.stream = s
        self.continuation = c
    }

    public func yield(_ value: String) {
        _ = continuation.yield(value)
    }

    public func finish() {
        continuation.finish()
    }

    public func makeIterator() -> AsyncStream<String>.Iterator {
        stream.makeAsyncIterator()
    }

    public func consumeTotalBytes() async -> Int {
        var total = 0
        for await s in stream {
            total &+= s.utf8.count
        }
        return total
    }
}

public func makeStringStreamBridge() -> StringStreamBridge {
    StringStreamBridge()
}

// MARK: - 3. Swift 6 Typed Throws fixtures

public final class ClassTypedError: Error, @unchecked Sendable {
    public let code: Int
    public init(_ code: Int) { self.code = code }
    deinit {
        withStreamLock { typedClassErrorDeinits &+= 1 }
    }
}

@frozen
public enum FrozenTypedError: Error, Sendable {
    case badInput
    case limitExceeded(Int)
}

public final class TypedErrorPayload: @unchecked Sendable {
    public let code: Int
    public init(_ code: Int) { self.code = code }
    deinit {
        withStreamLock { typedPayloadDeinits &+= 1 }
    }
}

public enum ResilientTypedError: Error, Sendable {
    case rejected(Int, TypedErrorPayload)
    case empty

    public var summaryCode: Int {
        switch self {
        case .rejected(let n, let p):
            return n &* 100 &+ p.code
        case .empty:
            return -999
        }
    }
}

public func asyncTypedClass(_ x: Int) async throws(ClassTypedError) -> Int {
    await Task.yield()
    if x < 0 {
        throw ClassTypedError(x)
    }
    return x &* 4 &+ 1
}

public func asyncTypedFrozen(_ x: Int) async throws(FrozenTypedError) -> Int {
    await Task.yield()
    if x == 0 {
        throw .badInput
    }
    if x < 0 {
        throw .limitExceeded(x)
    }
    return x &+ 10
}

public func asyncTypedDoubleFrozen(_ x: Double) async throws(FrozenTypedError) -> Double {
    await Task.yield()
    if x < 0 {
        throw .limitExceeded(Int(x))
    }
    return x * 2.0 + 1.5
}

public func asyncTypedResilient(_ x: Int) async throws(ResilientTypedError) -> Int {
    await Task.yield()
    if x == 0 {
        throw .empty
    }
    if x < 0 {
        throw .rejected(x, TypedErrorPayload(-x))
    }
    return x &* 3 &+ 2
}

public func asyncTypedIndirectBoth(_ x: Int) async throws(ResilientTypedError) -> StreamRecord {
    let transient = StreamRef(x)
    await Task.yield()
    if x < 0 {
        _ = transient.tag
        throw .rejected(x, TypedErrorPayload(-x &+ 1))
    }
    return StreamRecord(
        id: x,
        label: "typed-indirect-record-\(x)-0123456789abcdef",
        ref: transient
    )
}

public final class TypedWorker: @unchecked Sendable {
    public let base: Int
    public init(_ base: Int) { self.base = base }
    deinit {
        withStreamLock { typedWorkerDeinits &+= 1 }
    }
    public func stepResilient(_ x: Int) async throws(ResilientTypedError) -> Int {
        await Task.yield()
        if x < 0 {
            throw .rejected(x, TypedErrorPayload(base))
        }
        return base &* 10 &+ x
    }
}

public func makeTypedWorker(_ base: Int) -> TypedWorker {
    TypedWorker(base)
}
