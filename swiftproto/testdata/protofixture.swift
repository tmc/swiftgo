// Pure-Swift test fixture for package swiftproto.
// Deliberately imports only the Swift standard library (zero Apple frameworks).

public protocol HelperProto {
    func helperValue() -> Int
}

public struct HelperBox: HelperProto {
    public var value: Int
    public init(value: Int) {
        self.value = value
    }
    public func helperValue() -> Int {
        return value
    }
}

public struct GenericBox<Element> {
    public var first: Element
    public var tag: Int
    public init(first: Element, tag: Int) {
        self.first = first
        self.tag = tag
    }
}

public protocol MyProto {
    associatedtype Associated: HelperProto
    func directScore(delta: Int) -> Int
    func makeAssociated() -> Associated
    func defaultBonus() -> Int
    func formatSummary(prefix: String) -> String
}

extension MyProto {
    public func defaultBonus() -> Int {
        return 77
    }
}

public protocol DefaultOnlyProto {
    func constant() -> Int
}

extension DefaultOnlyProto {
    public func constant() -> Int {
        return 1234
    }
}

public protocol FloatProto {
    func combine(_ a: Double, _ b: Double) -> Double
}

public func invokeGeneric<T: MyProto>(_ x: T, delta: Int) -> Int {
    let s = x.directScore(delta: delta)
    let a = x.makeAssociated().helperValue()
    let b = x.defaultBonus()
    return s + a + b
}

public func invokeExistential(_ x: any MyProto, delta: Int) -> Int {
    let s = x.directScore(delta: delta)
    let a = x.makeAssociated().helperValue()
    let b = x.defaultBonus()
    return s + a + b
}

public func invokeGenericSummary<T: MyProto>(_ x: T, prefix: String) -> String {
    return x.formatSummary(prefix: prefix)
}

public func invokeExistentialSummary(_ x: any MyProto, prefix: String) -> String {
    return x.formatSummary(prefix: prefix)
}

public func copyAndInvokeExistential(_ x: any MyProto, delta: Int) -> Int {
    var copy1 = x
    var copy2 = copy1
    copy1 = copy2
    copy2 = x
    return invokeExistential(copy1, delta: delta) + invokeExistential(copy2, delta: delta)
}

public func invokeDefaultOnly<T: DefaultOnlyProto>(_ x: T) -> Int {
    return x.constant()
}

public func invokeFloat<T: FloatProto>(_ x: T, _ a: Double, _ b: Double) -> Double {
    return x.combine(a, b)
}

public func inspectMirror<T>(_ x: T) -> String {
    let mirror = Mirror(reflecting: x)
    var parts: [String] = []
    for child in mirror.children {
        let label = child.label ?? "_"
        parts.append("\(label)=\(child.value)")
    }
    return parts.joined(separator: ",")
}

public func checkOptional<T>(_ x: T?) -> Int {
    return x == nil ? 0 : 1
}

public func roundtripCopyAssign<T>(_ a: T, _ b: T) -> T {
    var v = a
    v = b
    return v
}
