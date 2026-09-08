// Private ABI/conversion probe; not generated setter support.
private var a: ((String) -> Void)?
private var b: ((String) -> Void)?

@inline(never) public func installA(_ setter: @escaping (String) -> Void) { a = setter }
@inline(never) public func installB(_ setter: @escaping (String) -> Void) { b = setter }
@inline(never) public func writeA(_ value: String) { a?(value) }
@inline(never) public func writeB(_ value: String) { b?(value) }
@inline(never) public func clearA() { a = nil }
@inline(never) public func clearB() { b = nil }

// Full-work null: the same write functions receive valid inputs, but Swift
// invokes a native no-op instead of entering the Go callback.
@inline(never) public func installNull() {
    a = { _ in }
    b = { _ in }
}
