// escapingvaluepressure.swift is the -O callee-saved-register witness for
// escapingValueTrampoline. Two heap-backed Strings and seven scalars stay live
// across two indirect-result escaping closure calls, so the optimizer keeps a
// live String object pointer in x27 across escapingValueTrampoline.

public struct PressureItem {
    public var label: String
    public var count: Int
    public init(label: String, count: Int) {
        self.label = label
        self.count = count
    }
}

@inline(never)
public func makePressureItem(_ label: String, _ count: Int) -> PressureItem {
    PressureItem(label: label, count: count)
}

private var pressureGet: (() -> PressureItem)?

@inline(never)
public func evInstallPressureGet(_ f: @escaping () -> PressureItem) {
    pressureGet = f
}

@inline(never)
public func evClearPressureGet() {
    pressureGet = nil
}

@inline(never)
public func evPressure(_ v: String, _ w: String, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
    let r = pressureGet?() ?? PressureItem(label: "", count: 0)
    var t = 0
    for u in v.utf8 { t &+= Int(u) }
    for u in w.utf8 { t &+= Int(u) }
    let s = pressureGet?() ?? PressureItem(label: "", count: 0)
    for u in v.utf8 { t &+= Int(u) }
    for u in w.utf8 { t &+= Int(u) }
    return r.count &+ s.count &+ t &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}
