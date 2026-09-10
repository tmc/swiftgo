public final class Item {
    public static var destroyed = 0
    public let code: Swift.Int
    public init(_ code: Swift.Int) { self.code = code }
    deinit { Item.destroyed += 1 }
}

public func itemDestroyed() -> Swift.Int { Item.destroyed }

public struct IntIterator: IteratorProtocol {
    private var values: [Swift.Int]
    private var index: Swift.Int

    public init(empty: Swift.Bool) {
        values = empty ? [] : [-21, 34]
        index = 0
    }

    public mutating func next() -> Swift.Int? {
        guard index < values.count else { return nil }
        defer { index += 1 }
        return values[index]
    }
}

public struct ItemIterator: IteratorProtocol {
    private var values: [Item]
    private var index: Swift.Int

    public init(empty: Swift.Bool) {
        values = empty ? [] : [Item(-21), Item(34)]
        index = 0
    }

    public mutating func next() -> Item? {
        guard index < values.count else { return nil }
        defer { index += 1 }
        return values[index]
    }
}

public struct RefusedIterator: IteratorProtocol {
    public init() {}
    public mutating func next() -> Swift.Int? { nil }
}
