import Foundation
public class Counter {
    private var count: Int = 0

    public init() {}

    public func bump(_ amount: Int, fail: Bool) throws -> Int {
        if fail {
            throw NSError(domain: "CounterError", code: 1, userInfo: nil)
        }
        count += amount
        return count
    }
}

public func add(_ a: Int, _ b: Int) -> Int {
    return a + b
}

public struct ResilientPoint {
    public var x: Int
    public var y: Int

    public init(x: Int, y: Int) {
        self.x = x
        self.y = y
    }

    public var sum: Int {
        return x + y
    }
}

public struct ResilientLargeStruct {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public var e: Int

    public init(a: Int, b: Int, c: Int, d: Int, e: Int) {
        self.a = a
        self.b = b
        self.c = c
        self.d = d
        self.e = e
    }

    public var total: Int {
        return a + b + c + d + e
    }
}

public class DestroyTracker {
    public static var destroyCount: Int = 0
    public init() {}
    deinit {
        DestroyTracker.destroyCount += 1
    }
}

public struct NonTrivialValue {
    public var tracker: DestroyTracker
    public var val: Int

    public init(val: Int) {
        self.tracker = DestroyTracker()
        self.val = val
    }
}

public func makeResilientLargeStruct(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int) -> ResilientLargeStruct {
    return ResilientLargeStruct(a: a, b: b, c: c, d: d, e: e)
}

public func makeNonTrivialValue(_ val: Int) -> NonTrivialValue {
    return NonTrivialValue(val: val)
}

public func getDestroyCount() -> Int {
    return DestroyTracker.destroyCount
}

// Priority 2 Declarations:
public func makeTwoTuple(_ a: Int, _ b: Int) -> (Int, Int) {
    return (a, b)
}

public func makeThreeTuple(_ a: Int, _ b: Int, _ c: Int) -> (Int, Int, Int) {
    return (a, b, c)
}

public func incrementScalarInout(_ val: inout Int) {
    val += 1
}

public func updatePointInout(_ p: inout ResilientPoint, dx: Int, dy: Int) {
    p.x += dx
    p.y += dy
}

public func wrapOptionalInt(_ val: Int64) -> Int64? {
    return val >= 0 ? val : nil
}

public func wrapOptionalClass(_ tracker: DestroyTracker?) -> DestroyTracker? {
    return tracker
}

@frozen
public enum SimpleEnum: Int {
    case alpha = 10
    case beta = 20
    case gamma = 30
}

public func processEnum(_ e: SimpleEnum) -> SimpleEnum {
    switch e {
    case .alpha: return .beta
    case .beta: return .gamma
    case .gamma: return .alpha
    }
}

public func sumEightArgs(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int) -> Int {
    return a + b + c + d + e + f + g + h
}

// Priority 3 Declarations:
public func mixIntDoubleFloat(_ a: Int, _ b: Double, _ c: Float) -> Double {
    return Double(a) + b + Double(c)
}

public func returnDouble(_ a: Double, _ b: Double) -> Double {
    return a * b
}

public func returnFPTuple(_ a: Double, _ b: Double) -> (Double, Double) {
    return (a + 1.0, b + 2.0)
}

public func processSIMD(_ v: SIMD4<Float>) -> SIMD4<Float> {
    return v * 2.0
}

// Priority 4 Declarations:
public protocol CustomValueProtocol {
    func getValue() -> Int
}

public struct ConcreteCustomValue: CustomValueProtocol {
    public var val: Int
    public init(val: Int) { self.val = val }
    public func getValue() -> Int { return val + 100 }
}

public func callExistential(_ item: CustomValueProtocol) -> Int {
    return item.getValue()
}

@_specialize(where T == Int64)
public func genericIdentity<T>(_ val: T) -> T {
    return val
}

public func genericUnspecialized<T>(_ val: T) -> T {
    return val
}

// MARK: - Array buffer layout
//
// makeIntArray returns an Array<Int> so that a caller can read the buffer
// header Swift itself produced, rather than one laid out by hand in Go. The
// two agreeing is the only evidence that the Go header matches the ABI.
public func makeIntArray(_ count: Int) -> [Int] {
    var out = [Int]()
    out.reserveCapacity(count)
    for i in 0..<count {
        out.append(i * 10)
    }
    return out
}

// makeTracker returns a fresh DestroyTracker at +1, so a caller that stores it
// into a value buffer and runs the type's destroy witness can observe the
// deinit through getDestroyCount. Without an observable deinit, a destroy that
// silently does nothing is indistinguishable from one that works.
public func makeTracker() -> DestroyTracker {
    return DestroyTracker()
}
