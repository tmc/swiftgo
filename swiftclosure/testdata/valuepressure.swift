// valuepressure.swift is the callee-saved-register witness for the value
// trampoline, the counterpart of pressure.swift for C1a's scalar one. It is
// built with -O so that the optimiser has a reason to keep a value in a
// callee-saved register across a callback rather than spilling it: seven
// scalars stay live past both calls, and the first call's result is still
// needed after the second. The test asserts on the disassembly that x27 is
// one of the registers used that way before it trusts the call as a
// measurement.

@inline(never)
public func pStringPressure(_ f: (String) -> String, _ v: String, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
    let r = f(v).utf8.count
    let s = f(v).utf8.count
    return r &+ s &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}
