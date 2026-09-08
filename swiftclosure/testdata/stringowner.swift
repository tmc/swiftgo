// Private owner witness for this test fixture, not a production String API.
private final class WeakOwner {
    weak var object: AnyObject?
}
private let owners = [WeakOwner(), WeakOwner(), WeakOwner(), WeakOwner()]

@inline(never)
public func watchString(_ value: UnsafePointer<String>, _ slot: Int) -> UInt {
    precondition(owners.indices.contains(slot))
    switch value.pointee._classify()._form {
    case ._native(let object):
        owners[slot].object = object
        return UInt(bitPattern: ObjectIdentifier(object))
    default:
        owners[slot].object = nil
        return 0
    }
}

// Sampling happens in a separate call, after classification and all strong
// locals in watchString have ended. The returned identity is never dereferenced.
@inline(never)
public func ownerAlive(_ slot: Int) -> Bool {
    precondition(owners.indices.contains(slot))
    return owners[slot].object != nil
}
