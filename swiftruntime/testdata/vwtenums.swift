// Synthetic Swift fixture for swiftruntime VWT Optional, enum, generic
// instantiation, conditional conformance, and ARC balance tests.

private var destroyed = 0

public final class Tracker {
    public var id: Int
    public init(_ id: Int) { self.id = id }
    deinit { destroyed += 1 }
}

public func makeTracker(_ id: Int) -> Tracker { Tracker(id) }
public func trackerID(_ t: Tracker) -> Int { t.id }
public func destroyCount() -> Int { destroyed }

public func initLongString(_ seed: Int, _ dst: UnsafeMutablePointer<String>) {
    // Long enough (>15 UTF-8 bytes) to force a heap-allocated Swift String buffer.
    dst.initialize(to: "swiftgo-vwt-heap-string-payload-\(seed)-end")
}

public func stringSummary(_ p: UnsafePointer<String>) -> (Int, Int) {
    let bytes = Array(p.pointee.utf8)
    var sum = 0
    for b in bytes { sum += Int(b) }
    return (bytes.count, sum)
}

public struct ResilientPair {
    public var a: Int
    public var b: Int
    public init(_ a: Int, _ b: Int) {
        self.a = a
        self.b = b
    }
}

public func initResilientPair(_ a: Int, _ b: Int, _ dst: UnsafeMutablePointer<ResilientPair>) {
    dst.initialize(to: ResilientPair(a, b))
}

public struct ResilientOwned {
    public var tracker: Tracker
    public var label: String
    public var score: Int
    public init(_ tracker: Tracker, _ label: String, _ score: Int) {
        self.tracker = tracker
        self.label = label
        self.score = score
    }
}

public func initResilientOwned(_ id: Int, _ score: Int, _ dst: UnsafeMutablePointer<ResilientOwned>) {
    dst.initialize(to: ResilientOwned(Tracker(id), "swiftgo-resilient-owned-\(id)-\(score)", score))
}

public func observeResilientOwned(_ p: UnsafePointer<ResilientOwned>) -> (Int, Int, Int) {
    let v = p.pointee
    return (v.tracker.id, v.label.utf8.count, v.score)
}

// Optional observers.

public func observeOptInt(_ p: UnsafePointer<Int?>) -> (Int, Int) {
    switch p.pointee {
    case .none: return (0, 0)
    case .some(let v): return (1, v)
    }
}

public func observeOptBool(_ p: UnsafePointer<Bool?>) -> Int {
    switch p.pointee {
    case .none: return -1
    case .some(false): return 0
    case .some(true): return 1
    }
}

public func observeOptString(_ p: UnsafePointer<String?>) -> (Int, Int) {
    switch p.pointee {
    case .none: return (0, 0)
    case .some(let s): return (1, s.utf8.count)
    }
}

public func observeOptResilientPair(_ p: UnsafePointer<ResilientPair?>) -> (Int, Int, Int) {
    switch p.pointee {
    case .none: return (0, 0, 0)
    case .some(let v): return (1, v.a, v.b)
    }
}

public func observeOptResilientOwned(_ p: UnsafePointer<ResilientOwned?>) -> (Int, Int, Int) {
    switch p.pointee {
    case .none: return (0, 0, 0)
    case .some(let v): return (1, v.tracker.id, v.label.utf8.count + v.score)
    }
}

// No-payload enum.

public enum Direction {
    case north
    case south
    case east
    case west
}

public func initDirection(_ which: Int, _ dst: UnsafeMutablePointer<Direction>) {
    switch which {
    case 0: dst.initialize(to: .north)
    case 1: dst.initialize(to: .south)
    case 2: dst.initialize(to: .east)
    default: dst.initialize(to: .west)
    }
}

public func observeDirection(_ p: UnsafePointer<Direction>) -> Int {
    switch p.pointee {
    case .north: return 0
    case .south: return 1
    case .east: return 2
    case .west: return 3
    }
}

// Single-payload enum with 3 empty cases and a non-trivial String payload.

public enum LoadState {
    case idle
    case loading
    case loaded(String)
    case failed
}

public func initLoadState(_ which: Int, _ seed: Int, _ dst: UnsafeMutablePointer<LoadState>) {
    switch which {
    case 0: dst.initialize(to: .loaded("swiftgo-loadstate-heap-payload-\(seed)"))
    case 1: dst.initialize(to: .idle)
    case 2: dst.initialize(to: .loading)
    default: dst.initialize(to: .failed)
    }
}

public func observeLoadState(_ p: UnsafePointer<LoadState>) -> (Int, Int) {
    switch p.pointee {
    case .loaded(let s): return (0, s.utf8.count)
    case .idle: return (1, 0)
    case .loading: return (2, 0)
    case .failed: return (3, 0)
    }
}

// Multi-payload enum that packs tag bits into class pointer spare bits.

public enum TwoRef {
    case left(Tracker)
    case right(Tracker)
    case empty
}

public func initTwoRef(_ which: Int, _ id: Int, _ dst: UnsafeMutablePointer<TwoRef>) {
    switch which {
    case 0: dst.initialize(to: .left(Tracker(id)))
    case 1: dst.initialize(to: .right(Tracker(id)))
    default: dst.initialize(to: .empty)
    }
}

public func observeTwoRef(_ p: UnsafePointer<TwoRef>) -> (Int, Int) {
    switch p.pointee {
    case .left(let t): return (0, t.id)
    case .right(let t): return (1, t.id)
    case .empty: return (2, 0)
    }
}

// General multi-payload enum with mixed payload sizes and empty cases.

public enum MultiValue {
    case text(String)
    case owned(ResilientOwned)
    case number(Int)
    case emptyA
    case emptyB
}

public func initMultiValue(_ which: Int, _ id: Int, _ dst: UnsafeMutablePointer<MultiValue>) {
    switch which {
    case 0: dst.initialize(to: .text("swiftgo-multi-text-payload-\(id)-long"))
    case 1: dst.initialize(to: .owned(ResilientOwned(Tracker(id), "swiftgo-multi-owned-\(id)", id * 3)))
    case 2: dst.initialize(to: .number(id))
    case 3: dst.initialize(to: .emptyA)
    default: dst.initialize(to: .emptyB)
    }
}

public func observeMultiValue(_ p: UnsafePointer<MultiValue>) -> (Int, Int) {
    switch p.pointee {
    case .text(let s): return (0, s.utf8.count)
    case .owned(let o): return (1, o.tracker.id * 1000 + o.score)
    case .number(let n): return (2, n)
    case .emptyA: return (3, 0)
    case .emptyB: return (4, 0)
    }
}

// Generic nominal types (2 args direct, 4 args indirect) and conditional conformance.

public protocol Scoreable {
    func score() -> Int
}

public struct ScoredItem: Scoreable {
    public var value: Int
    public init(_ value: Int) { self.value = value }
    public func score() -> Int { value * 2 }
}

public struct PlainItem {
    public var value: Int
    public init(_ value: Int) { self.value = value }
}

public struct GenericPair<A, B> {
    public var first: A
    public var second: B
    public init(_ first: A, _ second: B) {
        self.first = first
        self.second = second
    }
}

public struct GenericQuad<A, B, C, D> {
    public var a: A
    public var b: B
    public var c: C
    public var d: D
    public init(_ a: A, _ b: B, _ c: C, _ d: D) {
        self.a = a
        self.b = b
        self.c = c
        self.d = d
    }
}

public struct ConstrainedPair<A: Scoreable, B: Scoreable> {
    public var a: A
    public var b: B
    public init(_ a: A, _ b: B) {
        self.a = a
        self.b = b
    }
}

public struct Box<T> {
    public var item: T
    public init(_ item: T) { self.item = item }
}

extension Box: Scoreable where T: Scoreable {
    public func score() -> Int { item.score() + 10 }
}

public func callScore<T: Scoreable>(_ p: UnsafePointer<T>) -> Int {
    p.pointee.score()
}
