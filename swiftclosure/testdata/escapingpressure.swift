// escapingpressure.swift is the callee-saved-register witness for the
// escaping trampoline, the counterpart of pressure.swift and
// valuepressure.swift for the other two. It is built with -O so the
// optimiser has a reason to keep a value in a callee-saved register across a
// callback: two Strings and seven scalars stay live past both calls, and the
// bytes of both are read again after the second, so a String's object pointer
// -- not just its count -- has to survive. Measured on this toolchain the
// first String's object pointer is the value that lives in x27.

private var slot: (() -> Int)?

@inline(never)
public func pInstall(_ f: @escaping () -> Int) {
    slot = f
}

@inline(never)
public func pEscapingPressure(_ v: String, _ w: String, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
    let r = slot?() ?? 0
    var t = 0
    for u in v.utf8 { t &+= Int(u) }
    for u in w.utf8 { t &+= Int(u) }
    let s = slot?() ?? 0
    for u in v.utf8 { t &+= Int(u) }
    for u in w.utf8 { t &+= Int(u) }
    return r &+ s &+ t &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}

// The arg-shaped pair is the same witness for the fourth trampoline, the one
// an escaping (Int) -> Int closure is invoked through. It is a separate slot
// and a separate callee, because the two trampolines save x27 separately and
// a gate over one says nothing about the other.

private var argSlot: ((Int) -> Int)?

@inline(never)
public func pInstallArg(_ f: @escaping (Int) -> Int) {
    argSlot = f
}

@inline(never)
public func pEscapingArgPressure(_ v: String, _ w: String, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
    let r = argSlot?(a) ?? 0
    var t = 0
    for u in v.utf8 { t &+= Int(u) }
    for u in w.utf8 { t &+= Int(u) }
    let s = argSlot?(b) ?? 0
    for u in v.utf8 { t &+= Int(u) }
    for u in w.utf8 { t &+= Int(u) }
    return r &+ s &+ t &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}
