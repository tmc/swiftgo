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
