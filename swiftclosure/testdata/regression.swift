import Foundation

// Struct > 4 words with a String so Swift returns it indirectly via x0 on async
// calls and destroys the buffer on return.
public struct RegBigIndirect: Sendable {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public var label: String
    public init(a: Int, b: Int, c: Int, d: Int, label: String) {
        self.a = a
        self.b = b
        self.c = c
        self.d = d
        self.label = label
    }
}

public func regCallAsyncIndirect(_ f: @escaping @Sendable () async -> RegBigIndirect) async -> Int {
    let v = await f()
    return v.a &+ v.b &+ v.c &+ v.d &+ v.label.utf8.count
}

public func regCallEscapingInt(_ f: @escaping () -> Int) -> Int {
    return f()
}

public func regCallEscapingIntArg(_ x: Int, _ f: @escaping (Int) -> Int) -> Int {
    return f(x)
}
