import Foundation
public class Counter {
    private var count: Int = 0

    public init() {}

    public func bump(_ amount: Int, fail: Bool) throws -> Int {
        if fail {
            throw NSError(domain: "CounterError", code: 1, userInfo: nil)
        }
        count += amount
        return count
    }
}

public func add(_ a: Int, _ b: Int) -> Int {
    return a + b
}

public struct ResilientPoint {
    public var x: Int
    public var y: Int

    public init(x: Int, y: Int) {
        self.x = x
        self.y = y
    }

    public var sum: Int {
        return x + y
    }
}

public struct ResilientLargeStruct {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public var e: Int

    public init(a: Int, b: Int, c: Int, d: Int, e: Int) {
        self.a = a
        self.b = b
        self.c = c
        self.d = d
        self.e = e
    }

    public var total: Int {
        return a + b + c + d + e
    }
}

public class DestroyTracker {
    public static var destroyCount: Int = 0
    public init() {}
    deinit {
        DestroyTracker.destroyCount += 1
    }
}

public struct NonTrivialValue {
    public var tracker: DestroyTracker
    public var val: Int

    public init(val: Int) {
        self.tracker = DestroyTracker()
        self.val = val
    }
}

public func makeResilientLargeStruct(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int) -> ResilientLargeStruct {
    return ResilientLargeStruct(a: a, b: b, c: c, d: d, e: e)
}

public func makeNonTrivialValue(_ val: Int) -> NonTrivialValue {
    return NonTrivialValue(val: val)
}

public func getDestroyCount() -> Int {
    return DestroyTracker.destroyCount
}

// Priority 2 Declarations:
public func makeTwoTuple(_ a: Int, _ b: Int) -> (Int, Int) {
    return (a, b)
}

public func makeThreeTuple(_ a: Int, _ b: Int, _ c: Int) -> (Int, Int, Int) {
    return (a, b, c)
}

public func incrementScalarInout(_ val: inout Int) {
    val += 1
}

public func updatePointInout(_ p: inout ResilientPoint, dx: Int, dy: Int) {
    p.x += dx
    p.y += dy
}

public func wrapOptionalInt(_ val: Int64) -> Int64? {
    return val >= 0 ? val : nil
}

public func wrapOptionalClass(_ tracker: DestroyTracker?) -> DestroyTracker? {
    return tracker
}

@frozen
public enum SimpleEnum: Int {
    case alpha = 10
    case beta = 20
    case gamma = 30
}

public func processEnum(_ e: SimpleEnum) -> SimpleEnum {
    switch e {
    case .alpha: return .beta
    case .beta: return .gamma
    case .gamma: return .alpha
    }
}

public func sumEightArgs(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int) -> Int {
    return a + b + c + d + e + f + g + h
}

// Priority 3 Declarations:
public func mixIntDoubleFloat(_ a: Int, _ b: Double, _ c: Float) -> Double {
    return Double(a) + b + Double(c)
}

public func returnDouble(_ a: Double, _ b: Double) -> Double {
    return a * b
}

public func returnFPTuple(_ a: Double, _ b: Double) -> (Double, Double) {
    return (a + 1.0, b + 2.0)
}

public func processSIMD(_ v: SIMD4<Float>) -> SIMD4<Float> {
    return v * 2.0
}

// Priority 4 Declarations:
public protocol CustomValueProtocol {
    func getValue() -> Int
}

public struct ConcreteCustomValue: CustomValueProtocol {
    public var val: Int
    public init(val: Int) { self.val = val }
    public func getValue() -> Int { return val + 100 }
}

public func callExistential(_ item: CustomValueProtocol) -> Int {
    return item.getValue()
}

@_specialize(where T == Int64)
public func genericIdentity<T>(_ val: T) -> T {
    return val
}

public func genericUnspecialized<T>(_ val: T) -> T {
    return val
}

// MARK: - Array buffer layout
//
// makeIntArray returns an Array<Int> so that a caller can read the buffer
// header Swift itself produced, rather than one laid out by hand in Go. The
// two agreeing is the only evidence that the Go header matches the ABI.
public func makeIntArray(_ count: Int) -> [Int] {
    var out = [Int]()
    out.reserveCapacity(count)
    for i in 0..<count {
        out.append(i * 10)
    }
    return out
}

// makeTracker returns a fresh DestroyTracker at +1, so a caller that stores it
// into a value buffer and runs the type's destroy witness can observe the
// deinit through getDestroyCount. Without an observable deinit, a destroy that
// silently does nothing is indistinguishable from one that works.
public func makeTracker() -> DestroyTracker {
    return DestroyTracker()
}

// MARK: - Array construction (swiftarray)
//
// The swiftarrayx prefix marks declarations swiftarray's tests own. These
// receive an Array a caller built outside Swift, so Swift itself validates the
// buffer: a header or element the caller laid out wrongly shows up as a wrong
// sum, a crash, or a wrong count, not as a Go test agreeing with itself.

// swiftarrayxSumInts sums an Array<Int> passed at +0 (guaranteed).
public func swiftarrayxSumInts(_ a: [Int]) -> Int {
    var total = 0
    for v in a { total += v }
    return total
}

// swiftarrayxCountAndFirst returns the element count and the first element, or
// (0, -1) for an empty Array, so a caller can check the count Swift itself
// sees rather than the one it wrote into the header.
public func swiftarrayxCountAndFirst(_ a: [Int]) -> (Int, Int) {
    return (a.count, a.isEmpty ? -1 : a[0])
}

// SwiftarrayxTracker is a class whose deinit is observable, so a caller that
// stores references into an Array it allocated itself can prove the Array's
// destroy released the elements rather than only freeing the buffer. It is
// separate from DestroyTracker because it carries an id: an element that reads
// back as a plausible pointer is not evidence the right object is there.
public class SwiftarrayxTracker {
    public static var liveCount: Int = 0
    public let id: Int
    public init(id: Int) {
        self.id = id
        SwiftarrayxTracker.liveCount += 1
    }
    deinit {
        SwiftarrayxTracker.liveCount -= 1
    }
}

// swiftarrayxMakeTracker returns a SwiftarrayxTracker at +1, for a caller
// storing class references into an Array it allocated itself.
public func swiftarrayxMakeTracker(_ id: Int) -> SwiftarrayxTracker {
    return SwiftarrayxTracker(id: id)
}

// swiftarrayxLiveTrackers reports how many SwiftarrayxTrackers are alive.
public func swiftarrayxLiveTrackers() -> Int {
    return SwiftarrayxTracker.liveCount
}

// swiftarrayxSumTrackerIDs sums the ids of an Array<SwiftarrayxTracker>.
// Element access through Swift proves the elements are real class references
// at the stride the caller assumed, not integers that happen to read back.
public func swiftarrayxSumTrackerIDs(_ a: [SwiftarrayxTracker]) -> Int {
    var total = 0
    for t in a { total += t.id }
    return total
}

// MARK: - Register classification and stack spill
//
// These functions exist to be called through swiftcall's trampoline with real
// arguments, so that the register assignment it performs is checked against
// what swiftc actually compiled rather than against a hand-written expectation.
// Names are prefixed abi to keep them clear of the rest of the fixture.

// abiSumEightInts fills x0 through x7 exactly. It is the witness that x7 is an
// ordinary argument register under the Swift convention and not reserved.
public func abiSumEightInts(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int) -> Int {
    return a &* 1 &+ b &* 10 &+ c &* 100 &+ d &* 1000 &+ e &* 10000 &+ f &* 100000 &+ g &* 1000000 &+ h &* 10000000
}

// abiSumTwelveInts overflows the integer registers by four, so arguments nine
// through twelve must arrive from the stack. Each argument is weighted so that
// a misplaced one changes the result.
public func abiSumTwelveInts(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int,
                             _ g: Int, _ h: Int, _ i: Int, _ j: Int, _ k: Int, _ l: Int) -> Int {
    var t = 0
    for (n, v) in [a, b, c, d, e, f, g, h, i, j, k, l].enumerated() {
        t = t &+ v &* (n &+ 1)
    }
    return t
}

// abiEighthInt returns only the ninth argument, so a stack slot read from the
// wrong offset is visible directly rather than folded into a sum.
public func abiNinthInt(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int,
                        _ g: Int, _ h: Int, _ i: Int) -> Int {
    return i
}

public func abiReturnFloat(_ a: Float, _ b: Float) -> Float {
    return a * b
}

public func abiReturnDouble(_ a: Double, _ b: Double) -> Double {
    return a * b
}

// abiSumTenDoubles overflows the floating-point registers by two.
public func abiSumTenDoubles(_ a: Double, _ b: Double, _ c: Double, _ d: Double, _ e: Double,
                             _ f: Double, _ g: Double, _ h: Double, _ i: Double, _ j: Double) -> Double {
    var t = 0.0
    for (n, v) in [a, b, c, d, e, f, g, h, i, j].enumerated() {
        t += v * Double(n + 1)
    }
    return t
}

// abiMixIntsAndDoubles interleaves the two register files, which is where an
// implementation that packs one array positionally goes wrong.
public func abiMixIntsAndDoubles(_ a: Int, _ b: Double, _ c: Int, _ d: Float, _ e: Int, _ f: Double) -> Double {
    return Double(a) + b * 2 + Double(c) * 3 + Double(d) * 4 + Double(e) * 5 + f * 6
}

// abiSpillIntsWithDoubles exhausts the integer registers while the
// floating-point ones are still free: the two files fill independently, so the
// doubles must stay in v0 and v1 while the ninth and tenth ints go to the stack.
public func abiSpillIntsWithDoubles(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int,
                                    _ f: Int, _ g: Int, _ h: Int, _ i: Int, _ j: Int,
                                    _ x: Double, _ y: Double) -> Double {
    let ints = a &+ b &* 2 &+ c &* 3 &+ d &* 4 &+ e &* 5 &+ f &* 6 &+ g &* 7 &+ h &* 8 &+ i &* 9 &+ j &* 10
    return Double(ints) + x * 100 + y * 1000
}

public func abiScaleSIMD4(_ v: SIMD4<Float>) -> SIMD4<Float> {
    return v * 2.0 + SIMD4<Float>(1, 2, 3, 4)
}

public func abiMakeDoublePair(_ a: Double, _ b: Double) -> (Double, Double) {
    return (a + 1.0, b + 2.0)
}

// MARK: - String construction and extraction (swiftstring)
//
// The swiftstringx prefix marks declarations swiftstring's tests own. The
// count and checksum functions receive a String a caller built outside Swift,
// so Swift itself validates it: a wrong representation shows up as a wrong
// count, a wrong checksum or a crash rather than as a Go test agreeing with
// its own layout. The make functions go the other way, handing back a String
// Swift produced, which is the only evidence extraction reads a real one.

// swiftstringxUTF8Count returns the UTF-8 code unit count of a String passed
// at +0 (guaranteed).
public func swiftstringxUTF8Count(_ s: String) -> Int {
    return s.utf8.count
}

// swiftstringxChecksum sums the UTF-8 code units of a String. A count alone
// cannot tell a correct String from one whose length happens to match.
public func swiftstringxChecksum(_ s: String) -> Int {
    var total = 0
    for b in s.utf8 { total += Int(b) }
    return total
}

// swiftstringxMakeLong returns a native heap-backed String at +1, built by
// repeating a multi-byte pattern so that a caller reading it back can tell a
// byte-for-byte copy from a truncation at a rune boundary.
public func swiftstringxMakeLong(_ repeats: Int) -> String {
    var out = ""
    for i in 0..<repeats { out += "swiftgo-\(i)-café\u{1F600};" }
    return out
}

// swiftstringxMakeBridged returns a String backed by an Objective-C NSString
// rather than by native storage. Its object word carries a different
// discriminator, and its bytes are not laid out where a native String's are,
// so it is the case that separates reading a String from reading a buffer.
public func swiftstringxMakeBridged() -> String {
    return NSString(string: "bridged-café\u{1F600}-string-long-enough") as String
}

// swifterrorxNative throws a native Swift error value (a struct, not an
// NSError) so that a caller can exercise the non-pure-NSError branch of
// swift_getErrorValue. The value is a single Int at offset 0 of the box's
// tail-allocated payload, which makes the returned value pointer checkable.
public struct SwifterrorxNativeError: Error, CustomStringConvertible {
    public let code: Int
    public init(code: Int) { self.code = code }
    public var description: String { "SwifterrorxNativeError(code: \(code))" }
}

public func swifterrorxNative(_ code: Int) throws -> Int {
    if code != 0 {
        throw SwifterrorxNativeError(code: code)
    }
    return code
}

// swifterrorxLocalized throws a native Swift error that also conforms to
// LocalizedError, so that a caller can tell whether a description path it
// found reaches the LocalizedError conformance or only the default
// domain/code rendering.
public struct SwifterrorxLocalizedError: Error, LocalizedError {
    public let code: Int
    public init(code: Int) { self.code = code }
    public var errorDescription: String? { "swifterrorx failed with code \(code)" }
}

public func swifterrorxLocalized(_ code: Int) throws -> Int {
    if code != 0 {
        throw SwifterrorxLocalizedError(code: code)
    }
    return code
}

// MARK: - Witness table requirement indices (swiftwitnessx)
//
// The swiftwitnessx prefix marks declarations that exist so a caller can
// compute a protocol requirement's index in a witness table at run time, by
// subtracting the protocol's requirements base descriptor (`TL`) from a
// requirement's method descriptor (`Tq`). Three requirements are needed
// because an off-by-one or a wrong stride is invisible with only one, and each
// returns a distinct constant so that reading the wrong slot is a wrong number
// rather than a plausible one.

public protocol SwiftwitnessxThree {
    func first() -> Int
    func second() -> Int
    func third() -> Int
}

// SwiftwitnessxImpl carries a stored base so that a witness called with the
// wrong self returns a wrong number rather than a correct constant. A witness
// that ignored self entirely could not tell a right self from a wrong one.
public struct SwiftwitnessxImpl: SwiftwitnessxThree {
    public var base: Int
    public init(base: Int) { self.base = base }
    public func first() -> Int { return base + 111 }
    public func second() -> Int { return base + 222 }
    public func third() -> Int { return base + 333 }
}

// SwiftwitnessxTwo is a second protocol, conformed to by the same type, so
// that a formula that happens to work for one protocol's layout is checked
// against another. Its requirement order is deliberately not alphabetical.
public protocol SwiftwitnessxTwo {
    func zeta() -> Int
    func alpha() -> Int
}

extension SwiftwitnessxImpl: SwiftwitnessxTwo {
    public func zeta() -> Int { return base + 44 }
    public func alpha() -> Int { return base + 55 }
}

// swiftwitnessxCallThree calls each requirement through the existential, so
// Swift's own witness dispatch produces the numbers a Go-computed index must
// reproduce.
public func swiftwitnessxCallThree(_ v: SwiftwitnessxThree) -> (Int, Int, Int) {
    return (v.first(), v.second(), v.third())
}

// MARK: - Direct top-level shapes (swiftgen)
//
// The swiftgenx prefix marks declarations swiftgen's tests own. Each is a
// top-level function whose parameters and result are Int or Bool, which is the
// only shape the generator emits a call for. They exist so the generated
// binding can be run against the same declaration compiled by Swift: a Go
// result that agrees with the Swift one is the evidence, and agreeing with a
// Go-side expectation would not be. Each weights its arguments so that a
// misplaced register is a wrong number rather than a plausible one.

public func swiftgenxNoArgs() -> Int { 4242 }

public func swiftgenxAdd(_ a: Int, _ b: Int) -> Int { a &* 1 &+ b &* 1000 }

public func swiftgenxNegate(_ a: Int) -> Int { 0 &- a }

public func swiftgenxIsPositive(_ a: Int) -> Bool { a > 0 }

public func swiftgenxSelect(_ a: Int, flag: Bool) -> Int { flag ? a : 0 &- a }

public func swiftgenxBools(_ a: Bool, _ b: Bool) -> Bool { a != b }

// swiftgenxSevenInts fills x0 through x6, one short of the register file, and
// is the boundary the generator refuses just past: an eighth argument spills to
// the stack, which the direct path does not do.
public func swiftgenxSevenInts(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int) -> Int {
    a &* 1 &+ b &* 10 &+ c &* 100 &+ d &* 1000 &+ e &* 10000 &+ f &* 100000 &+ g &* 1000000
}

public func swiftgenxVoid(_ a: Int) {}
