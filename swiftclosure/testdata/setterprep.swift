private var a: ((String) -> Void)?
private var b: ((String) -> Void)?

@inline(never) public func installA(_ f: @escaping (String) -> Void) { a = f }
@inline(never) public func installB(_ f: @escaping (String) -> Void) { b = f }
@inline(never) public func installNull() { a = { _ in }; b = { _ in } }
@inline(never) public func writeA(_ value: String) { a?(value) }
@inline(never) public func writeB(_ value: String) { b?(value) }
@inline(never) public func clearA() { a = nil }
@inline(never) public func clearB() { b = nil }
