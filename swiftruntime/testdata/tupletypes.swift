// Synthetic Swift fixture for swiftruntime TupleType, TupleElementOffsets,
// and ProtocolFromPointer tests.

private var tupleDestroyed = 0

public final class TupleTracker {
    public var id: Int
    public init(_ id: Int) { self.id = id }
    deinit { tupleDestroyed += 1 }
}

public func makeTupleTracker(_ id: Int) -> TupleTracker { TupleTracker(id) }
public func tupleDestroyCount() -> Int { tupleDestroyed }

public func initTupleString(_ seed: Int, _ dst: UnsafeMutablePointer<String>) {
    dst.initialize(to: "swiftgo-tuple-heap-string-\(seed)-payload")
}

// Mixed-alignment 2-, 3-, 4-, and 5-element tuple round-trip helpers.

public func initTuple2(_ a: Int8, _ b: Int64, _ dst: UnsafeMutablePointer<(Int8, Int64)>) {
    dst.initialize(to: (a, b))
}

public func readTuple2(_ p: UnsafePointer<(Int8, Int64)>) -> (Int, Int) {
    let v = p.pointee
    return (Int(v.0), Int(v.1))
}

public func initTuple3(_ flag: Bool, _ mid: Int32, _ id: Int, _ dst: UnsafeMutablePointer<(Bool, Int32, TupleTracker)>) {
    dst.initialize(to: (flag, mid, TupleTracker(id)))
}

public func readTuple3(_ p: UnsafePointer<(Bool, Int32, TupleTracker)>) -> (Int, Int, Int) {
    let v = p.pointee
    return (v.0 ? 1 : 0, Int(v.1), v.2.id)
}

public func initTuple4(_ a: Int8, _ b: Int64, _ c: Bool, _ d: Int32, _ dst: UnsafeMutablePointer<(Int8, Int64, Bool, Int32)>) {
    dst.initialize(to: (a, b, c, d))
}

public func readTuple4(_ p: UnsafePointer<(Int8, Int64, Bool, Int32)>) -> (Int, Int, Int, Int) {
    let v = p.pointee
    return (Int(v.0), Int(v.1), v.2 ? 1 : 0, Int(v.3))
}

// 5-element mixed-alignment tuple with heap-backed String.
public func initTuple5(_ a: Int8, _ b: Int64, _ c: Bool, _ d: Int32, _ seed: Int, _ dst: UnsafeMutablePointer<(Int8, Int64, Bool, Int32, String)>) {
    dst.initialize(to: (a, b, c, d, "swiftgo-tuple5-heap-string-\(seed)-end"))
}

public func readTuple5(_ p: UnsafePointer<(Int8, Int64, Bool, Int32, String)>) -> (Int, Int, Int, Int) {
    let v = p.pointee
    let sum = Int(v.0) + Int(v.1) + (v.2 ? 1000 : 0) + Int(v.3)
    return (sum, v.4.utf8.count, Int(v.0), Int(v.3))
}

// 5-element mixed-alignment tuple carrying both a tracked class reference and a heap String.
public func initTuple5Tracked(_ a: Int8, _ id: Int, _ c: Bool, _ d: Int32, _ seed: Int, _ dst: UnsafeMutablePointer<(Int8, TupleTracker, Bool, Int32, String)>) {
    dst.initialize(to: (a, TupleTracker(id), c, d, "swiftgo-tuple5-tracked-string-\(seed)-end"))
}

public func readTuple5Tracked(_ p: UnsafePointer<(Int8, TupleTracker, Bool, Int32, String)>) -> (Int, Int, Int) {
    let v = p.pointee
    return (Int(v.0) + (v.2 ? 100 : 0) + Int(v.3), v.1.id, v.4.utf8.count)
}

// Offset/size oracles using Swift's own pointer arithmetic on tuple element addresses.
public func tuple5LayoutOracle() -> (Int, Int, Int) {
    return (
        MemoryLayout<(Int8, Int64, Bool, Int32, String)>.size,
        MemoryLayout<(Int8, Int64, Bool, Int32, String)>.stride,
        MemoryLayout<(Int8, Int64, Bool, Int32, String)>.alignment
    )
}

public func tuple5OffsetsOracle(_ out: UnsafeMutablePointer<Int>) {
    typealias T5 = (Int8, Int64, Bool, Int32, String)
    out[0] = MemoryLayout<T5>.offset(of: \.0)!
    out[1] = MemoryLayout<T5>.offset(of: \.1)!
    out[2] = MemoryLayout<T5>.offset(of: \.2)!
    out[3] = MemoryLayout<T5>.offset(of: \.3)!
    out[4] = MemoryLayout<T5>.offset(of: \.4)!
}

// Protocol & conformer for testing ProtocolFromPointer on a privately opened image.
public protocol TupleTagProto {
    func tagValue() -> Int
}

public struct TupleTagConformer: TupleTagProto {
    public var x: Int
    public init(_ x: Int) { self.x = x }
    public func tagValue() -> Int { x }
}

public struct TupleTagNonConformer {
    public var x: Int
    public init(_ x: Int) { self.x = x }
}
