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
