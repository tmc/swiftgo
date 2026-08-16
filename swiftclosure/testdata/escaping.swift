// escaping.swift is the C2a witness: a closure the callee keeps. Each
// install function stores its argument in a module-level variable, so the
// closure outlives the call that installed it and the Swift runtime must
// retain its context to keep it valid. Two slots exist so that two
// generations of one Go registry slot can be held at the same time, which is
// what a stale context needs in order to be invoked at all.
//
// Built the way a resilient framework is built, like value.swift, so the
// calls go through the public convention.

private var slotA: (() -> Int)?
private var slotB: (() -> Int)?

@inline(never)
public func c2aInstallA(_ f: @escaping () -> Int) {
    slotA = f
}

@inline(never)
public func c2aInstallB(_ f: @escaping () -> Int) {
    slotB = f
}

// c2aCallA invokes the closure installed earlier, from a later call. This is
// the whole point of the slice: nothing of the installing call's frame is
// live any more.
@inline(never)
public func c2aCallA() -> Int {
    return slotA?() ?? -1
}

@inline(never)
public func c2aCallB() -> Int {
    return slotB?() ?? -1
}

// c2bCopyAToB is the copy half of C2b. Assigning one closure variable to
// another is what "Swift copies the closure" means at the source level, and
// the only thing a copy can do to a thick closure's context is retain it:
// there is no per-object copy hook to call. With both slots holding the same
// closure the context is retained twice and released twice, once per clear.
@inline(never)
public func c2bCopyAToB() {
    slotB = slotA
}

@inline(never)
public func c2aClearA() {
    slotA = nil
}

@inline(never)
public func c2aClearB() {
    slotB = nil
}

// c2aInstallAndCall installs the closure and calls it once before returning,
// so a lender can see one answer from inside the installing call and another
// from outside it.
@inline(never)
public func c2aInstallAndCall(_ f: @escaping () -> Int) -> Int {
    slotA = f
    return f()
}

// C2aPair and c2aApplyPairInto exist for one gate: an invocation of a loan
// that has been returned still owes Swift the shape's zero value, and for an
// address-only result that means writing through the indirect result address.
// Nothing in a nonescaping probe lets the caller see that buffer, because it
// is the callee's own temporary. Here the buffer is the caller's: the closure
// writes into out.
public struct C2aPair {
    public var a: Int
    public var b: Int
    public init(a: Int, b: Int) {
        self.a = a
        self.b = b
    }
}

@inline(never)
public func c2aApplyPairInto(_ f: (C2aPair) -> C2aPair, _ v: C2aPair, _ out: inout C2aPair) {
    out = f(v)
}
