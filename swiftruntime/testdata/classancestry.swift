import Foundation

public class Ancestor: NSObject {}
public final class Descendant: Ancestor {}
public final class Unrelated {}

@inline(never)
private func isNSObject(_ type: Any.Type) -> Bool {
    type is NSObject.Type
}

@_cdecl("ancestry_oracle")
public func ancestryOracle() -> UInt64 {
    (isNSObject(Ancestor.self) ? 1 : 0)
    | (isNSObject(Descendant.self) ? 2 : 0)
    | (isNSObject(Unrelated.self) ? 4 : 0)
    | (isNSObject(Int.self) ? 8 : 0)
}
