import Darwin

private var lock = pthread_mutex_t()
private var lockInit: Bool = {
    pthread_mutex_init(&lock, nil)
    return true
}()

private func withLock<T>(_ body: () -> T) -> T {
    _ = lockInit
    pthread_mutex_lock(&lock)
    defer { pthread_mutex_unlock(&lock) }
    return body()
}

private var tokenLiveCount: Int = 0
private var tokenDeinitCount: Int = 0

public func resetTokenCounters() {
    withLock {
        tokenLiveCount = 0
        tokenDeinitCount = 0
    }
}

public func readTokenLive() -> Int { withLock { tokenLiveCount } }
public func readTokenDeinits() -> Int { withLock { tokenDeinitCount } }

// Reference-counted token carried inside resilient structs so Go tests can
// directly observe that Set and Dictionary retain on copy and release on Close.
private final class LifetimeToken {
    let tag: Int
    init(_ tag: Int) {
        self.tag = tag
        withLock { tokenLiveCount &+= 1 }
    }
    deinit {
        withLock {
            tokenLiveCount &-= 1
            tokenDeinitCount &+= 1
        }
    }
}

// CustomKey is a non-builtin, resilient, non-trivial Hashable struct holding a
// String, an Int, and a reference-counted LifetimeToken (ignored in hashing/equality
// so two distinct instances with identical (id, label) hash and compare equal).
public struct CustomKey: Hashable {
    public let id: Int
    public let label: String
    private let token: LifetimeToken

    public init(id: Int, label: String) {
        self.id = id
        self.label = label
        self.token = LifetimeToken(id)
    }

    public static func == (lhs: CustomKey, rhs: CustomKey) -> Bool {
        lhs.id == rhs.id && lhs.label == rhs.label
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(id)
        hasher.combine(label)
    }
}

// CustomVal is a non-builtin resilient struct with non-trivial ownership
// (carrying a String and LifetimeToken) used as a Dictionary value type.
public struct CustomVal {
    public let score: Int
    public let note: String
    private let token: LifetimeToken

    public init(score: Int, note: String) {
        self.score = score
        self.note = note
        self.token = LifetimeToken(score)
    }
}

// UnhashablePair does not conform to Hashable; used for negative refusal tests.
public struct UnhashablePair {
    public let a: Int
    public let b: Int
    public init(a: Int, b: Int) {
        self.a = a
        self.b = b
    }
}

public func makeCustomKey(_ id: Int, _ label: String) -> CustomKey {
    CustomKey(id: id, label: label)
}

public func makeCustomVal(_ score: Int, _ note: String) -> CustomVal {
    CustomVal(score: score, note: note)
}

public func countCustomSet(_ s: Set<CustomKey>) -> Int {
    s.count
}

public func sumCustomSetIDs(_ s: Set<CustomKey>) -> Int {
    var total = 0
    for k in s {
        total &+= k.id
    }
    return total
}

public func containsCustomKey(_ s: Set<CustomKey>, _ key: CustomKey) -> Bool {
    s.contains(key)
}

public func countCustomDict(_ d: [CustomKey: CustomVal]) -> Int {
    d.count
}

public func lookupCustomScore(_ d: [CustomKey: CustomVal], _ key: CustomKey) -> Int {
    d[key]?.score ?? -1
}

public func lookupCustomNote(_ d: [CustomKey: CustomVal], _ key: CustomKey) -> String {
    d[key]?.note ?? "absent"
}

public func sumCustomDictScores(_ d: [CustomKey: CustomVal]) -> Int {
    var total = 0
    for (_, v) in d {
        total &+= v.score
    }
    return total
}
