import Foundation

private let localText = "swiftgo local service"

private final class ServiceFailure: Error {
	deinit {
		failureDeinits += 1
	}
}

private final class ServiceState {
	let lock = NSLock()
	var configured = false
	var progress: ((String) -> Void)?
	var pending: CheckedContinuation<Int, Never>?
	var units = 0

	func isConfigured() -> Bool {
		lock.lock()
		defer { lock.unlock() }
		return configured
	}

	func isReady() -> Int {
		lock.lock()
		defer { lock.unlock() }
		return pending == nil ? 0 : 1
	}

	func takePending() -> (CheckedContinuation<Int, Never>?, Int) {
		lock.lock()
		defer { lock.unlock() }
		let continuation = pending
		pending = nil
		return (continuation, units)
	}
}

private let state = ServiceState()
private var failureDeinits = 0
private var serviceDeinits = 0

private func result(_ units: Int) -> Int {
	localText.uppercased().utf8.reduce(units, { $0 + Int($1) })
}

private func report(_ message: String) {
	state.lock.lock()
	let progress = state.progress
	state.lock.unlock()
	progress?(message)
}

public class LocalTextService {
	public init() {}

	deinit {
		serviceDeinits += 1
	}

	public func configure(_ mode: Int) throws -> Int {
		guard mode == 1 else {
			throw ServiceFailure()
		}
		state.lock.lock()
		state.configured = true
		state.lock.unlock()
		return localText.split(separator: " ").count
	}

	public func installProgress(_ progress: @escaping (String) -> Void) -> Int {
		state.lock.lock()
		state.progress = progress
		state.lock.unlock()
		return 1
	}

	public func clearProgress() -> Int {
		state.lock.lock()
		state.progress = nil
		state.lock.unlock()
		return 1
	}
}

public func serviceFailureDeinitCount() -> Int {
	failureDeinits
}

public func localTextServiceDeinitCount() -> Int {
	serviceDeinits
}

public func serviceBegin(_ units: Int) async -> Int {
	guard state.isConfigured() else {
		return -1
	}
	report("load:SWIFTGO LOCAL SERVICE")
	return await withCheckedContinuation { continuation in
		state.lock.lock()
		state.pending = continuation
		state.units = units
		state.lock.unlock()
	}
}

public func serviceReady() async -> Int {
	state.isReady()
}

public func serviceResume() async -> Int {
	let (pending, units) = state.takePending()
	guard let pending else {
		return 0
	}
	let transformed = result(units)
	report("transform:\(transformed)")
	pending.resume(returning: transformed)
	return 1
}

public func serviceResumeAlternate() async -> Int {
	let (pending, units) = state.takePending()
	guard let pending else {
		return 0
	}
	let transformed = result(units) + 1
	report("transform:\(transformed)")
	pending.resume(returning: transformed)
	return 1
}
