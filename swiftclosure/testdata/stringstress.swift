import Darwin

private var getterA: (() -> String)?
private var getterB: (() -> String)?
private var setterA: ((String) -> Void)?
private var setterB: ((String) -> Void)?

@inline(never) public func installGetterA(_ f: @escaping () -> String) { getterA = f }
@inline(never) public func installGetterB(_ f: @escaping () -> String) { getterB = f }
@inline(never) public func installGetterNull() { getterA = { "" }; getterB = { "" } }
@inline(never) public func installSetterA(_ f: @escaping (String) -> Void) { setterA = f }
@inline(never) public func installSetterB(_ f: @escaping (String) -> Void) { setterB = f }
@inline(never) public func installSetterNull() { setterA = { _ in }; setterB = { _ in } }
@inline(never) public func clearGetterA() { getterA = nil }
@inline(never) public func clearGetterB() { getterB = nil }
@inline(never) public func clearSetterA() { setterA = nil }
@inline(never) public func clearSetterB() { setterB = nil }

@inline(never) public func selfThread() -> Int {
	Int(bitPattern: UInt(bitPattern: pthread_self()))
}

private final class StringWork {
	let body: () -> String
	var result = ""
	init(_ body: @escaping () -> String) { self.body = body }
}

private final class VoidWork {
	let body: () -> Void
	init(_ body: @escaping () -> Void) { self.body = body }
}

private var threadError: Int32 = 0
@inline(never) public func threadStatus() -> Int { Int(threadError) }

private func joinedString(_ body: @escaping () -> String) -> String {
	threadError = 0
	var attributes = pthread_attr_t()
	threadError = pthread_attr_init(&attributes)
	guard threadError == 0 else { return "" }
	defer { pthread_attr_destroy(&attributes) }
	threadError = pthread_attr_setstacksize(&attributes, 512 * 1024)
	guard threadError == 0 else { return "" }
	let work = StringWork(body)
	let context = Unmanaged.passRetained(work).toOpaque()
	var thread: pthread_t?
	threadError = pthread_create(&thread, &attributes, { raw in
		let work = Unmanaged<StringWork>.fromOpaque(raw).takeRetainedValue()
		work.result = work.body()
		return nil
	}, context)
	guard threadError == 0 else {
		Unmanaged<StringWork>.fromOpaque(context).release()
		return ""
	}
	threadError = pthread_join(thread!, nil)
	guard threadError == 0 else { return "" }
	return work.result
}

private func joinedVoid(_ body: @escaping () -> Void) {
	threadError = 0
	var attributes = pthread_attr_t()
	threadError = pthread_attr_init(&attributes)
	guard threadError == 0 else { return }
	defer { pthread_attr_destroy(&attributes) }
	threadError = pthread_attr_setstacksize(&attributes, 512 * 1024)
	guard threadError == 0 else { return }
	let work = VoidWork(body)
	let context = Unmanaged.passRetained(work).toOpaque()
	var thread: pthread_t?
	threadError = pthread_create(&thread, &attributes, { raw in
		let work = Unmanaged<VoidWork>.fromOpaque(raw).takeRetainedValue()
		work.body()
		return nil
	}, context)
	guard threadError == 0 else {
		Unmanaged<VoidWork>.fromOpaque(context).release()
		return
	}
	threadError = pthread_join(thread!, nil)
}

@inline(never) public func foreignGetA() -> String { joinedString { getterA?() ?? "" } }
@inline(never) public func foreignGetB() -> String { joinedString { getterB?() ?? "" } }
@inline(never) public func foreignSetA(_ value: String) { joinedVoid { setterA?(value) } }
@inline(never) public func foreignSetB(_ value: String) { joinedVoid { setterB?(value) } }

@inline(never) public func getterPressure(_ v: String, _ w: String, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
	let first = getterA?() ?? ""
	var total = 0
	for byte in v.utf8 { total &+= Int(byte) }
	for byte in w.utf8 { total &+= Int(byte) }
	let second = getterB?() ?? ""
	for byte in v.utf8 { total &+= Int(byte) }
	for byte in w.utf8 { total &+= Int(byte) }
	for byte in first.utf8 { total &+= Int(byte) }
	for byte in second.utf8 { total &+= Int(byte) }
	return total &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}

@inline(never) public func setterPressure(_ v: String, _ w: String, _ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ g: Int, _ h: Int) -> Int {
	setterA?(v)
	var total = 0
	for byte in v.utf8 { total &+= Int(byte) }
	for byte in w.utf8 { total &+= Int(byte) }
	setterB?(w)
	for byte in v.utf8 { total &+= Int(byte) }
	for byte in w.utf8 { total &+= Int(byte) }
	return total &+ a &* 2 &+ b &* 3 &+ c &* 5 &+ d &* 7 &+ e &* 11 &+ g &* 13 &+ h &* 17
}
