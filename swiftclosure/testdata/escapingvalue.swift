// escapingvalue.swift is the test fixture for escaping value-returning,
// value-taking, and indirect-result (x20/x8) closures, including a resilient
// generic GenericBinding<Value> matching SwiftUI.Binding<Value>'s ABI.
//
// Built with -enable-library-evolution and zero Foundation/SwiftUI imports so
// calls traverse the public resilient ABI quickly and deterministically.
import Darwin

public struct GenericBinding<Value> {
    private let getter: () -> Value
    private let setter: (Value) -> Void

    public init(get: @escaping () -> Value, set: @escaping (Value) -> Void) {
        self.getter = get
        self.setter = set
    }

    public var wrappedValue: Value {
        get { getter() }
        nonmutating set { setter(newValue) }
    }
}

public struct ResilientItem {
    public var label: String
    public var count: Int

    public init(label: String, count: Int) {
        self.label = label
        self.count = count
    }
}

public struct TrivialPair {
    public var a: Int
    public var b: Int

    public init(a: Int, b: Int) {
        self.a = a
        self.b = b
    }
}

@inline(never)
public func makeResilientItem(_ label: String, _ count: Int) -> ResilientItem {
    ResilientItem(label: label, count: count)
}

@inline(never)
public func readResilientItemLabel(_ item: ResilientItem) -> String {
    item.label
}

@inline(never)
public func readResilientItemCount(_ item: ResilientItem) -> Int {
    item.count
}

// GenericBinding<String> foreign owner slots (for create -> install -> invoke ->
// copy -> replace -> close -> invoke revoked -> drop lifecycle).
private var bindingA: GenericBinding<String>?
private var bindingB: GenericBinding<String>?

@inline(never) public func installBindingA(_ b: GenericBinding<String>) { bindingA = b }
@inline(never) public func copyBindingAToB() { bindingB = bindingA }
@inline(never) public func replaceBindingA(_ b: GenericBinding<String>) { bindingA = b }
@inline(never) public func getBindingA() -> String { bindingA?.wrappedValue ?? "<nil>" }
@inline(never) public func getBindingB() -> String { bindingB?.wrappedValue ?? "<nil>" }
@inline(never) public func setBindingA(_ v: String) { bindingA?.wrappedValue = v }
@inline(never) public func setBindingB(_ v: String) { bindingB?.wrappedValue = v }
@inline(never) public func clearBindingA() { bindingA = nil }
@inline(never) public func clearBindingB() { bindingB = nil }

// Indirect resilient item closures: () -> ResilientItem, (ResilientItem) -> Void,
// (consuming ResilientItem) -> Void, (ResilientItem) -> ResilientItem,
// (consuming ResilientItem) -> ResilientItem.
private var itemGetA: (() -> ResilientItem)?
private var itemGetB: (() -> ResilientItem)?
private var itemSet: ((ResilientItem) -> Void)?
private var itemConsume: ((consuming ResilientItem) -> Void)?
private var itemMapA: ((ResilientItem) -> ResilientItem)?
private var itemMapB: ((ResilientItem) -> ResilientItem)?
private var itemConsumeMap: ((consuming ResilientItem) -> ResilientItem)?

@inline(never) public func installItemGetA(_ f: @escaping () -> ResilientItem) { itemGetA = f }
@inline(never) public func copyItemGetAToB() { itemGetB = itemGetA }
@inline(never) public func callItemGetA() -> ResilientItem { itemGetA?() ?? ResilientItem(label: "<nil>", count: -1) }
@inline(never) public func callItemGetB() -> ResilientItem { itemGetB?() ?? ResilientItem(label: "<nil>", count: -1) }
@inline(never) public func clearItemGetA() { itemGetA = nil }
@inline(never) public func clearItemGetB() { itemGetB = nil }

@inline(never) public func installItemSet(_ f: @escaping (ResilientItem) -> Void) { itemSet = f }
@inline(never) public func callItemSet(_ item: ResilientItem) { itemSet?(item) }
@inline(never) public func clearItemSet() { itemSet = nil }

@inline(never) public func installItemConsume(_ f: @escaping (consuming ResilientItem) -> Void) { itemConsume = f }
@inline(never) public func callItemConsume(_ item: consuming ResilientItem) { itemConsume?(item) }
@inline(never) public func clearItemConsume() { itemConsume = nil }

@inline(never) public func installItemMapA(_ f: @escaping (ResilientItem) -> ResilientItem) { itemMapA = f }
@inline(never) public func copyItemMapAToB() { itemMapB = itemMapA }
@inline(never) public func callItemMapA(_ item: ResilientItem) -> ResilientItem { itemMapA?(item) ?? ResilientItem(label: "<nil>", count: -1) }
@inline(never) public func callItemMapB(_ item: ResilientItem) -> ResilientItem { itemMapB?(item) ?? ResilientItem(label: "<nil>", count: -1) }
@inline(never) public func clearItemMapA() { itemMapA = nil }
@inline(never) public func clearItemMapB() { itemMapB = nil }

@inline(never) public func installItemConsumeMap(_ f: @escaping (consuming ResilientItem) -> ResilientItem) { itemConsumeMap = f }
@inline(never) public func callItemConsumeMap(_ item: consuming ResilientItem) -> ResilientItem { itemConsumeMap?(item) ?? ResilientItem(label: "<nil>", count: -1) }
@inline(never) public func clearItemConsumeMap() { itemConsumeMap = nil }

// Trivial indirect struct closure: () -> TrivialPair.
private var trivialGet: (() -> TrivialPair)?

@inline(never) public func installTrivialGet(_ f: @escaping () -> TrivialPair) { trivialGet = f }
@inline(never) public func callTrivialGet() -> TrivialPair { trivialGet?() ?? TrivialPair(a: -1, b: -1) }
@inline(never) public func clearTrivialGet() { trivialGet = nil }
@inline(never) public func readTrivialPairA(_ p: TrivialPair) -> Int { p.a }
@inline(never) public func readTrivialPairB(_ p: TrivialPair) -> Int { p.b }

// Direct escaping String closures (borrowed and consuming).
private var strGet: (() -> String)?
private var strSet: ((String) -> Void)?
private var strConsume: ((consuming String) -> Void)?
private var strMap: ((String) -> String)?
private var strConsumeMap: ((consuming String) -> String)?

@inline(never) public func installStrGet(_ f: @escaping () -> String) { strGet = f }
@inline(never) public func callStrGet() -> String { strGet?() ?? "<nil>" }
@inline(never) public func clearStrGet() { strGet = nil }

@inline(never) public func installStrSet(_ f: @escaping (String) -> Void) { strSet = f }
@inline(never) public func callStrSet(_ v: String) { strSet?(v) }
@inline(never) public func clearStrSet() { strSet = nil }

@inline(never) public func installStrConsume(_ f: @escaping (consuming String) -> Void) { strConsume = f }
@inline(never) public func callStrConsume(_ v: consuming String) { strConsume?(v) }
@inline(never) public func clearStrConsume() { strConsume = nil }

@inline(never) public func installStrMap(_ f: @escaping (String) -> String) { strMap = f }
@inline(never) public func callStrMap(_ v: String) -> String { strMap?(v) ?? "<nil>" }
@inline(never) public func clearStrMap() { strMap = nil }

@inline(never) public func installStrConsumeMap(_ f: @escaping (consuming String) -> String) { strConsumeMap = f }
@inline(never) public func callStrConsumeMap(_ v: consuming String) -> String { strConsumeMap?(v) ?? "<nil>" }
@inline(never) public func clearStrConsumeMap() { strConsumeMap = nil }

// General Frame float + integer escaping closure.
private var floatMix: ((Double, Int) -> Double)?

@inline(never) public func installFloatMix(_ f: @escaping (Double, Int) -> Double) { floatMix = f }
@inline(never) public func callFloatMix(_ x: Double, _ n: Int) -> Double { floatMix?(x, n) ?? -1.0 }
@inline(never) public func clearFloatMix() { floatMix = nil }

// Foreign-thread (Darwin pthread) runner with zero Foundation imports.
private final class VoidJob {
    let body: () -> Void
    init(_ body: @escaping () -> Void) { self.body = body }
}

private var threadErr: Int32 = 0

@inline(never) public func evSelfThread() -> Int {
    Int(bitPattern: UInt(bitPattern: pthread_self()))
}

@inline(never) public func evThreadError() -> Int { Int(threadErr) }

private func runOnForeignThread(_ body: @escaping () -> Void) {
    threadErr = 0
    var attrs = pthread_attr_t()
    threadErr = pthread_attr_init(&attrs)
    guard threadErr == 0 else { return }
    defer { pthread_attr_destroy(&attrs) }
    threadErr = pthread_attr_setstacksize(&attrs, 512 * 1024)
    guard threadErr == 0 else { return }

    let job = VoidJob(body)
    let rawCtx = Unmanaged.passRetained(job).toOpaque()
    var tid: pthread_t?
    threadErr = pthread_create(&tid, &attrs, { raw in
        let j = Unmanaged<VoidJob>.fromOpaque(raw).takeRetainedValue()
        j.body()
        return nil
    }, rawCtx)
    guard threadErr == 0 else {
        Unmanaged<VoidJob>.fromOpaque(rawCtx).release()
        return
    }
    threadErr = pthread_join(tid!, nil)
}

@inline(never) public func evForeignGetBindingA() -> String {
    var out = ""
    runOnForeignThread { out = bindingA?.wrappedValue ?? "<nil>" }
    return out
}

@inline(never) public func evForeignSetBindingA(_ v: String) {
    runOnForeignThread { bindingA?.wrappedValue = v }
}

@inline(never) public func evForeignCallItemMapA(_ item: ResilientItem) -> ResilientItem {
    var out = ResilientItem(label: "<nil>", count: -1)
    runOnForeignThread { out = itemMapA?(item) ?? ResilientItem(label: "<nil>", count: -1) }
    return out
}

@inline(never) public func evForeignClearBindingA() {
    runOnForeignThread { bindingA = nil }
}

@inline(never) public func evForeignClearItemMapA() {
    runOnForeignThread { itemMapA = nil }
}
