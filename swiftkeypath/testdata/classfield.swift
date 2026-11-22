import Foundation
import ObjectiveC

public final class KVCRow: NSObject {
    @objc public let active: Bool
    @objc public let name: String

    public override init() {
        self.active = true
        self.name = "alpha 🐦 with heap storage"
        super.init()
    }
}

@_cdecl("keypath_row_new")
public func keypathRowNew() -> UnsafeMutableRawPointer {
    Unmanaged.passRetained(KVCRow()).toOpaque()
}

@_cdecl("keypath_row_offset")
public func keypathRowOffset(_ leaf: Int) -> Int {
    ivar_getOffset(class_getInstanceVariable(KVCRow.self, leaf == 0 ? "active" : "name")!)
}

@_cdecl("keypath_row_check")
public func keypathRowCheck(_ row: UnsafeRawPointer, _ object: UnsafeRawPointer, _ leaf: Int) -> Int {
    let instance = Unmanaged<KVCRow>.fromOpaque(row).takeUnretainedValue()
    let object = Unmanaged<AnyObject>.fromOpaque(object).takeUnretainedValue()
    if leaf == 0 {
        let oracle = \KVCRow.active
        guard let path = object as? KeyPath<KVCRow, Bool>,
              type(of: path) == type(of: oracle),
              path._kvcKeyPathString == oracle._kvcKeyPathString,
              path._kvcKeyPathString == "active" else { return 0 }
        return instance[keyPath: path] == instance[keyPath: oracle] ? 1 : 0
    }
    let oracle = \KVCRow.name
    guard let path = object as? KeyPath<KVCRow, String>,
          type(of: path) == type(of: oracle),
          path._kvcKeyPathString == oracle._kvcKeyPathString,
          path._kvcKeyPathString == "name" else { return 0 }
    return instance[keyPath: path] == instance[keyPath: oracle] ? 1 : 0
}
