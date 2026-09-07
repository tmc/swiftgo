private actor Gate {
    private var pending: CheckedContinuation<Int, Never>?
    private var input = 0

    func wait(_ value: Int) async -> Int {
        await withCheckedContinuation { continuation in
            input = value
            pending = continuation
        }
    }
    func ready() -> Int { pending == nil ? 0 : 1 }
    func resume() -> Int {
        guard let continuation = pending else { return 0 }
        pending = nil
        continuation.resume(returning: input &* 10 &+ 3)
        return 1
    }
}
private let gate = Gate()
public func suspended(_ input: Int) async -> Int { await gate.wait(input) }
public func ready() async -> Int { await gate.ready() }
public func resume() async -> Int { await gate.resume() }
