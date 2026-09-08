// Test-only escaping getter contract. No production consumer depends on this image.
private var a: (() -> String)?
private var b: (() -> String)?

// Private native-owner witness for the generated S0 fixture. The weak
// reference never retains the String's native storage.
private final class WeakOwner {
    weak var object: AnyObject?
    var observedNative = false
}
private let ownerA = WeakOwner()
private let ownerB = WeakOwner()

@inline(never) private func observe(_ value: String, _ owner: WeakOwner) {
    owner.observedNative = false
    switch value._classify()._form {
    case ._native(let object):
        owner.object = object
        owner.observedNative = true
    default:
        owner.object = nil
    }
}

@inline(never) public func installA(_ f: @escaping () -> String) { a = f }
@inline(never) public func installB(_ f: @escaping () -> String) { b = f }
@inline(never) public func installNull() { a = { "" }; b = { "" } }
@inline(never) public func readA() -> String {
    let value = a?() ?? "missing A"
    observe(value, ownerA)
    return value
}
@inline(never) public func readB() -> String {
    let value = b?() ?? "missing B"
    observe(value, ownerB)
    return value
}
@inline(never) public func ownerAObserved() -> Bool { ownerA.observedNative }
@inline(never) public func ownerAAlive() -> Bool { ownerA.object != nil }
@inline(never) public func ownerBObserved() -> Bool { ownerB.observedNative }
@inline(never) public func ownerBAlive() -> Bool { ownerB.object != nil }
@inline(never) public func clearA() { a = nil }
@inline(never) public func clearB() { b = nil }
