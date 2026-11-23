private nonisolated(unsafe) var trackedActorCount: Int = 0

public actor TrackedActor {
    public let tag: Int

    public init(tag: Int) {
        self.tag = tag
        trackedActorCount += 1
    }

    deinit {
        trackedActorCount -= 1
    }
}

public func makeTrackedActor(_ tag: Int) -> TrackedActor {
    return TrackedActor(tag: tag)
}

public func trackedActorLiveCount() -> Int {
    return trackedActorCount
}

public func isNonisolated(_ f: @isolated(any) () -> Int) -> Bool {
    return f.isolation == nil
}

public func isMainActorIsolated(_ f: @isolated(any) () -> Int) -> Bool {
    guard let iso = f.isolation else { return false }
    return iso === MainActor.shared
}

public func isTrackedActorIsolated(_ f: @isolated(any) () -> Int, _ expected: TrackedActor) -> Bool {
    guard let iso = f.isolation else { return false }
    return iso === expected
}

public func isStringGetterMainActorIsolated(_ f: @isolated(any) () -> String) -> Bool {
    guard let iso = f.isolation else { return false }
    return iso === MainActor.shared
}

public func callIsolatedAsync(_ f: @isolated(any) @Sendable () -> Int) async -> Int {
    return await f()
}

public func callIsolatedOnExpectedActor(_ f: @isolated(any) @Sendable () -> Int, _ expected: TrackedActor) async -> Int {
    guard let iso = f.isolation, iso === expected else { return -1 }
    return await f()
}

private nonisolated(unsafe) var storedIsolated: (@isolated(any) () -> Int)? = nil

public func installIsolated(_ f: @escaping @isolated(any) () -> Int) {
    storedIsolated = f
}

public func storedIsMainActorIsolated() -> Bool {
    guard let f = storedIsolated, let iso = f.isolation else { return false }
    return iso === MainActor.shared
}

public func storedIsTrackedActorIsolated(_ expected: TrackedActor) -> Bool {
    guard let f = storedIsolated, let iso = f.isolation else { return false }
    return iso === expected
}

public func clearStoredIsolated() {
    storedIsolated = nil
}
