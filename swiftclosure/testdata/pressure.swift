// pressure.swift is the callee-saved-register witness. It is built with -O so
// that the optimiser has a reason to keep a value in a callee-saved register
// across the second callback rather than spilling it: seven scalars stay live
// past both calls, and the first call's result is still needed after the
// second. The test asserts on the disassembly that x27 is one of the
// registers used that way before it trusts the call as a measurement.

@inline(never)
public func pPressure(_ f: (Int) -> Int, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
    let r = f(a)
    let s = f(b)
    return r &+ s &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}
