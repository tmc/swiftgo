public protocol HiddenStackCode {
    func hiddenStackCode() -> Int
}

public struct HiddenStackToken: HiddenStackCode {
    public let code: Int

    public func hiddenStackCode() -> Int { code }
}

@inline(never)
public func hiddenStackSplit<T: HiddenStackCode>(
    _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ value: T
) -> Int {
    a + 2*b + 3*c + 4*d + 5*e + 6*f + 100*MemoryLayout<T>.size + 1000*value.hiddenStackCode()
}

@inline(never)
public func hiddenStackMixed<T: HiddenStackCode>(
    _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int, _ value: T
) -> Int {
    a + 2*b + 3*c + 4*d + 5*e + 6*f + 7*g + 8*h + 100*MemoryLayout<T>.size + 1000*value.hiddenStackCode()
}

public func hiddenStackReference(_ code: Int) -> (Int, Int) {
    let value = HiddenStackToken(code: code)
    return (hiddenStackSplit(1, 2, 3, 4, 5, 6, value), hiddenStackMixed(1, 2, 3, 4, 5, 6, 7, 8, value))
}
