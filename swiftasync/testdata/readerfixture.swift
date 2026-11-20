import Darwin
import Foundation

private var readerLock = pthread_mutex_t()
private var readerLockReady: Bool = {
    pthread_mutex_init(&readerLock, nil)
    return true
}()

private func withReaderLock<T>(_ body: () -> T) -> T {
    _ = readerLockReady
    pthread_mutex_lock(&readerLock)
    defer { pthread_mutex_unlock(&readerLock) }
    return body()
}

private var readerErrorDeinits: Int = 0

public func readReaderErrorDeinits() -> Int {
    withReaderLock { readerErrorDeinits }
}

public final class ReaderFailure: Error, LocalizedError, @unchecked Sendable {
    public let offset: Int
    public init(_ offset: Int) { self.offset = offset }
    public var errorDescription: String? { "reader failed at byte \(offset)" }
    deinit {
        withReaderLock { readerErrorDeinits &+= 1 }
    }
}

public func makeByteAsyncStream(_ count: Int) -> AsyncStream<UInt8> {
    AsyncStream { cont in
        for i in 0..<count {
            cont.yield(UInt8((i &* 31 &+ 7) & 0xff))
        }
        cont.finish()
    }
}

public func makeChunkAsyncStream(_ chunks: Int, _ chunkLen: Int) -> AsyncStream<[UInt8]> {
    AsyncStream { cont in
        for c in 0..<chunks {
            if c == 1 {
                // Include an empty chunk to verify ChunkReader skips empty yields.
                cont.yield([])
            }
            var buf: [UInt8] = []
            buf.reserveCapacity(chunkLen)
            for j in 0..<chunkLen {
                buf.append(UInt8(((c &* chunkLen &+ j) &* 17 &+ 3) & 0xff))
            }
            cont.yield(buf)
        }
        cont.finish()
    }
}

public struct ThrowingByteSeq: AsyncSequence {
    public typealias Element = UInt8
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
        public mutating func next() async throws -> UInt8? {
            await Task.yield()
            try Task.checkCancellation()
            if failAt >= 0 && cur == failAt {
                throw ReaderFailure(cur)
            }
            if cur >= limit {
                return nil
            }
            let b = UInt8((cur &* 31 &+ 7) & 0xff)
            cur += 1
            return b
        }
    }

    public func makeAsyncIterator() -> AsyncIterator {
        AsyncIterator(limit: limit, failAt: failAt)
    }
}

public func makeThrowingByteSeq(_ limit: Int, _ failAt: Int) -> ThrowingByteSeq {
    ThrowingByteSeq(limit: limit, failAt: failAt)
}
