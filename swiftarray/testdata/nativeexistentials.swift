public protocol ArrayCode {
    var code: Int { get }
}

public protocol OtherCode {
    var code: Int { get }
}

private final class Tracker {
    nonisolated(unsafe) static var destroyed = 0
    deinit { Tracker.destroyed += 1 }
}

private struct Inline: ArrayCode, OtherCode {
    let tracker = Tracker()
    let code: Int
}

private struct Boxed: ArrayCode {
    let tracker = Tracker()
    let code: Int
    let a, b, c: Int
}

@_cdecl("native_existential_initialize")
public func initialize(_ dst: UnsafeMutableRawPointer, _ code: Int, _ boxed: Int) {
    let value: any ArrayCode
    if boxed == 0 {
        value = Inline(code: code)
    } else {
        value = Boxed(code: code, a: 1, b: 2, c: 3)
    }
    dst.assumingMemoryBound(to: (any ArrayCode).self).initialize(to: value)
}

@_cdecl("native_existential_destroyed")
public func destroyed() -> Int {
    Tracker.destroyed
}

public func fold(_ array: [any ArrayCode]) -> Int {
    array.reduce(0) { $0 * 10 + $1.code }
}

@_cdecl("native_existential_initialize_other")
public func initializeOther(_ dst: UnsafeMutableRawPointer) {
    dst.assumingMemoryBound(to: (any OtherCode).self).initialize(to: Inline(code: 42))
}
