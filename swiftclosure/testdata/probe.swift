// probe.swift is the layout witness for the thick closure C1a lends. It is
// built the way a resilient framework is built, so the calls below go through
// the public convention rather than a specialised one.

@inline(never)
public func c1aApplyInt(_ f: (Int) -> Int, _ v: Int) -> Int {
    return f(v) &+ 1
}

@inline(never)
public func c1aApplyTwice(_ f: (Int) -> Int, _ v: Int) -> Int {
    return f(v) &* 31 &+ f(v &+ 1)
}
