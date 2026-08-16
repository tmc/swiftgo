// value.swift is the C1b witness: a closure carried across the callback
// boundary whose argument and result are values rather than scalars. It is
// built the way a resilient framework is built, so the calls below go through
// the public convention rather than a specialised one, and so C1bPair is
// address-only from outside the module -- which is the indirect shape C1b
// measures.

public struct C1bPair {
    public var a: Int
    public var b: Int
    public init(a: Int, b: Int) {
        self.a = a
        self.b = b
    }
}

@inline(never)
public func c1bApplyPair(_ f: (C1bPair) -> C1bPair, _ v: C1bPair) -> C1bPair {
    var r = f(v)
    r.a &+= 1
    return r
}

@inline(never)
public func c1bApplyString(_ f: (String) -> String, _ v: String) -> String {
    return f(v) + "!"
}

@inline(never)
public func c1bApplyArray(_ f: ([Int]) -> [Int], _ v: [Int]) -> [Int] {
    var r = f(v)
    r.append(99)
    return r
}

// c1bWrap is the reentry step. Go lends a closure whose body calls this
// function again with a different closure, so a run of it nests
// Go -> Swift -> Go -> Swift -> Go. The wrapper is asymmetric on purpose:
// it brackets the closure's answer, so a level that resumed with another
// level's context cannot produce the same text by coincidence.
@inline(never)
public func c1bWrap(_ f: (String) -> String, _ v: String) -> String {
    return "<" + f(v) + ">"
}
