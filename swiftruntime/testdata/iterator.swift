// Only initialization and observation helpers. Go calls the next witness.
private var destroyed = 0
public final class Item {
    public let value: Int
    init(_ value: Int) { self.value = value }
    deinit { destroyed += 1 }
}
public func destroyCount() -> Int { destroyed }

public func initializeInts(_ out: UnsafeMutablePointer<IndexingIterator<[Int?]>>, _ empty: Bool) {
    let values: [Int?] = empty ? [] : [-21, nil, 34]
    out.initialize(to: values.makeIterator())
}
public func initializeItems(_ out: UnsafeMutablePointer<IndexingIterator<[Item]>>, _ empty: Bool) {
    let values: [Item] = empty ? [] : [Item(-21), Item(34)]
    out.initialize(to: values.makeIterator())
}
public func readInt(_ value: UnsafePointer<Int??>) -> (Int, Int) {
    switch value.pointee {
    case .none: return (0, 0)
    case .some(.none): return (1, 0)
    case .some(.some(let number)): return (2, number)
    }
}
public func readItem(_ value: UnsafePointer<Item?>) -> (Int, Int) {
    guard let item = value.pointee else { return (0, 0) }
    return (2, item.value)
}
