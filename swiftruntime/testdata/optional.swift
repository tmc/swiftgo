// Native observers for values constructed with Go's Optional runtime APIs.
private var destroyed = 0

public final class Tracker {
    public init() {}
    deinit { destroyed += 1 }
}

public func makeTracker() -> Tracker { Tracker() }
public func destroyCount() -> Int { destroyed }

public func observeInt(_ value: UnsafePointer<Int??>) -> (Int, Int) {
    switch value.pointee {
    case .none: return (0, 0)
    case .some(.none): return (1, 0)
    case .some(.some(let number)): return (2, number)
    }
}

public func observeRef(_ value: UnsafePointer<Tracker??>) -> Int {
    switch value.pointee {
    case .none: return 0
    case .some(.none): return 1
    case .some(.some): return 2
    }
}
