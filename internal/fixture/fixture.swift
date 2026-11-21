import Foundation
public final class CounterNSError: NSError {
    fileprivate static var deinits = 0

    public init(code: Int) {
        super.init(domain: "CounterError", code: code, userInfo: nil)
    }

    public required init?(coder: NSCoder) {
        super.init(coder: coder)
    }

    deinit { CounterNSError.deinits += 1 }
}

public class Counter {
    private var count: Int = 0
    private static var bumpCalls: Int = 0
    private static var deinits: Int = 0

    public init() {}

    deinit { Counter.deinits += 1 }

    public func bump(_ amount: Int, fail: Bool) throws -> Int {
        Counter.bumpCalls += 1
        if fail {
            throw CounterNSError(code: 1)
        }
        count += amount
        return count
    }

    // This has the same synchronous throwing thunk shape as bump(_:fail:),
    // but a different state transition. It remains unadmitted and exists only
    // as the ABI-faithful alternate for the generated Counter thunk test.
    public func alternateBump(_ amount: Int, fail: Bool) throws -> Int {
        Counter.bumpCalls += 1
        if fail {
            throw CounterNSError(code: 2)
        }
        count += amount * 10
        return count
    }

    public static func bumpCallCount() -> Int { bumpCalls }
    public static func destroyedCount() -> Int { deinits }
}

public func counterBumpCallCount() -> Int { Counter.bumpCallCount() }
public func counterDeinitCount() -> Int { Counter.destroyedCount() }
public func counterErrorDeinitCount() -> Int { CounterNSError.deinits }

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
    // A negative count is clamped rather than trapped: the differential calls
    // every binding with a negative row, and a trap there would say nothing
    // about the Array ABI.
    let n = max(0, count)
    var out = [Int]()
    out.reserveCapacity(n)
    for i in 0..<n {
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

// swiftarrayxEchoTrackers returns the Array it was given. The parameter is
// borrowed and the result is returned at +1, so a caller that keeps both words
// holds two references to one buffer and owes two releases. The trackers make
// the balance observable: dropping either release leaves them alive.
public func swiftarrayxEchoTrackers(_ a: [SwiftarrayxTracker]) -> [SwiftarrayxTracker] {
    return a
}

// MARK: - Array values (B3c)
//
// The b3cx prefix marks the Array declarations the generator binds. Element
// types are the ones B2 and B3 measured; the three refusals below name the
// element types this slice does not measure, so that each is refused for what
// it is rather than for being an Array.

// b3cxSumDoubles sums an Array<Double>: a word-strided element whose register
// file is not the one the Array word travels in.
@inline(never)
public func b3cxSumDoubles(_ a: [Double]) -> Double {
    var total = 0.0
    for v in a { total += v }
    return total
}

// b3cxScaleFloats doubles each element of an Array<Float>. Float is a
// four-byte stride on the way in, and the result is an Array returned at +1.
@inline(never)
public func b3cxScaleFloats(_ a: [Float]) -> [Float] {
    return a.map { $0 * 2 }
}

// b3cxJoinLengths takes an Array<String>. A String element is two words with
// its own ownership, which this slice does not lower.
@inline(never)
public func b3cxJoinLengths(_ a: [String]) -> Int {
    return a.reduce(0) { $0 &+ $1.count }
}

// b3cxSumNested takes an Array of Arrays, whose elements are themselves
// reference-counted buffers.
@inline(never)
public func b3cxSumNested(_ a: [[Int]]) -> Int {
    return a.reduce(0) { $0 &+ $1.count }
}

// b3cxSumResilient takes an Array of a resilient struct, whose stride is not
// part of its ABI.
@inline(never)
public func b3cxSumResilient(_ a: [ResilientPoint]) -> Int {
    return a.reduce(0) { $0 &+ $1.x }
}

// MARK: - Copy-on-write (B3c)
//
// An Array parameter arrives at +0, so a callee that copies the value shares
// the caller's buffer. These three declarations expose both sides of the
// unique-versus-shared fork that decides whether a mutation allocates.

// b3cxAppendedCopy copies its borrowed argument, appends to the copy and
// returns it. The copy shares the caller's buffer, so the append sees a buffer
// that is not uniquely referenced. Whether the returned word differs from the
// argument's is the measurement, and it is made in Go, where the caller's
// reference is the second one.
@inline(never)
public func b3cxAppendedCopy(_ a: [Int], _ value: Int) -> [Int] {
    var b = a
    b.append(value)
    return b
}

// b3cxUniqueAppendKeepsBuffer builds an Array nobody else holds, reserves
// room for one more element and appends. It reports whether the buffer stayed
// put. The comparison is made here rather than in Go because only Swift can
// hold the sole reference to the buffer it is about to mutate.
@inline(never)
public func b3cxUniqueAppendKeepsBuffer(_ count: Int) -> Bool {
    let n = max(1, count)
    var a = [Int]()
    a.reserveCapacity(n + 1)
    for i in 0..<n {
        a.append(i)
    }
    let before = a.withUnsafeBufferPointer { UInt(bitPattern: $0.baseAddress) }
    a.append(99)
    let after = a.withUnsafeBufferPointer { UInt(bitPattern: $0.baseAddress) }
    return before == after
}

// b3cxHeldInts is the second reference b3cxSharedAppendMovesBuffer needs. A
// local copy would be optimized away; a module-level variable is not.
private var b3cxHeldInts: [Int] = []

// b3cxSharedAppendMovesBuffer is the same measurement with one more reference
// alive, and it is the control for b3cxUniqueAppendKeepsBuffer: reserved
// capacity is the same, and only the sharing differs. It reports whether the
// buffer moved.
@inline(never)
public func b3cxSharedAppendMovesBuffer(_ count: Int) -> Bool {
    let n = max(1, count)
    var a = [Int]()
    a.reserveCapacity(n + 1)
    for i in 0..<n {
        a.append(i)
    }
    b3cxHeldInts = a
    let before = a.withUnsafeBufferPointer { UInt(bitPattern: $0.baseAddress) }
    a.append(99)
    let after = a.withUnsafeBufferPointer { UInt(bitPattern: $0.baseAddress) }
    b3cxHeldInts = []
    return before != after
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
    // The count is clamped because the declaration is bound and its
    // differential rows include a negative Int; a range built from one would
    // trap before the ABI under test was reached.
    for i in 0..<max(0, repeats) { out += "swiftgo-\(i)-café\u{1F600};" }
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

// MARK: - Property accessors (swiftcall)
//
// The swiftaccx prefix marks the declarations the accessor measurements own.
// The struct family AccS1 through AccS5 is a bisection: it exists to find the
// field count at which a resilient struct's `self` stops travelling in the self
// register as a value and starts travelling as an address. AccF1 through AccF5 are
// the @frozen counterparts of the two ends, so that resilience can be varied
// independently of size.
//
// Each field is weighted by a distinct power of ten so that a getter reading
// the wrong field, or a self pointer off by a word, is a wrong number rather
// than a plausible one. The swiftaccxRead* functions are Swift's own answer
// for the same field: the test compares the Go call against them, never
// against a Go-side constant.

public struct AccS1 {
    public var a: Int
    public init(a: Int) { self.a = a }
    public func weighted(_ delta: Int) -> Int { return a * 10 + delta }
}

public struct AccS2 {
    public var a: Int
    public var b: Int
    public init(a: Int, b: Int) { self.a = a; self.b = b }
    // point and swapped are getter-only properties whose type is another
    // resilient struct of this module. Their getters answer through the
    // indirect-result register into storage the caller sizes from
    // ResilientPoint's value witness table; the two are siblings so that a
    // binding driven by the wrong sibling's symbol reads a different x.
    // Each field of the answer is a distinct weighting of a and b, so a
    // getter that returned the receiver's own storage, or a read from the
    // wrong register, is a wrong number rather than a plausible one.
    public var point: ResilientPoint { ResilientPoint(x: a &* 10 &+ b, y: a &- b) }
    public var swapped: ResilientPoint { ResilientPoint(x: b &* 10 &+ a, y: b &- a) }
}

public struct AccS3 {
    public var a: Int
    public var b: Int
    public var c: Int
    public init(a: Int, b: Int, c: Int) { self.a = a; self.b = b; self.c = c }
}

public struct AccS4 {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public init(a: Int, b: Int, c: Int, d: Int) { self.a = a; self.b = b; self.c = c; self.d = d }
}

public struct AccS5 {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public var e: Int
    public init(a: Int, b: Int, c: Int, d: Int, e: Int) {
        self.a = a; self.b = b; self.c = c; self.d = d; self.e = e
    }
    public func weighted(_ delta: Int) -> Int {
        return a * 10 + b * 100 + c * 1000 + d * 10000 + e * 100000 + delta
    }
}

@frozen public struct AccF1 {
    public var a: Int
    public init(a: Int) { self.a = a }
}

@frozen public struct AccF2 {
    public var a: Int
    public var b: Int
    public init(a: Int, b: Int) { self.a = a; self.b = b }
}

@frozen public struct AccF3 {
    public var a: Int
    public var b: Int
    public var c: Int
    public init(a: Int, b: Int, c: Int) { self.a = a; self.b = b; self.c = c }
}

@frozen public struct AccF4 {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public init(a: Int, b: Int, c: Int, d: Int) { self.a = a; self.b = b; self.c = c; self.d = d }
}

@frozen public struct AccF5 {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public var e: Int
    public init(a: Int, b: Int, c: Int, d: Int, e: Int) {
        self.a = a; self.b = b; self.c = c; self.d = d; self.e = e
    }
}

public func swiftaccxReadS1a(_ s: AccS1) -> Int { s.a }
public func swiftaccxReadS2b(_ s: AccS2) -> Int { s.b }
public func swiftaccxReadS3c(_ s: AccS3) -> Int { s.c }
public func swiftaccxReadS4d(_ s: AccS4) -> Int { s.d }
public func swiftaccxReadS5e(_ s: AccS5) -> Int { s.e }
public func swiftaccxReadF1a(_ s: AccF1) -> Int { s.a }
public func swiftaccxReadF5e(_ s: AccF5) -> Int { s.e }

// AccComputed's v is computed rather than stored, so that the getter reached
// from Go is one with a body no field offset could stand in for.
public struct AccComputed {
    public var base: Int
    public var v: Int {
        get { base &* 3 }
        set { base = newValue &* 5 }
    }
    public init(base: Int) { self.base = base }
}

public func swiftaccxReadComputedV(_ s: AccComputed) -> Int { s.v }
public func swiftaccxReadComputedBase(_ s: AccComputed) -> Int { s.base }

// AccClass.open is non-final, so its accessors are reached through a dispatch
// thunk; sealed is final and has a direct accessor symbol. Both are on the
// same class so that the two entry points differ in nothing else.
public class AccClass {
    public static var deinitCount: Int = 0
    public var open: Int
    public final var sealed: Int
    public init(open: Int, sealed: Int) { self.open = open; self.sealed = sealed }
    deinit { AccClass.deinitCount += 1 }
}

public func swiftaccxClassDeinitCount() -> Int { AccClass.deinitCount }

public func swiftaccxReadClassOpen(_ c: AccClass) -> Int { c.open }
public func swiftaccxReadClassSealed(_ c: AccClass) -> Int { c.sealed }

// AccCoro.r has only coroutine accessors, which is the shape a .swiftinterface
// prints as `{ _read _modify }`.
public struct AccCoro {
    public var storage: Int
    public var r: Int {
        _read { yield storage }
        _modify { yield &storage }
    }
    public init(storage: Int) { self.storage = storage }
}

// MARK: - Witness convention shapes (swiftruntime)
//
// The swiftwitnessy prefix marks declarations that exist so a Go caller can
// *call* a protocol witness, rather than only locate one. Every shape the
// witness_method convention distinguishes gets one requirement: a requirement
// with arguments (which is the only kind that can tell a trailing Self from a
// leading one), a mutating requirement, a throwing requirement, returns of
// increasing width so the direct-return limit can be bisected, and arities that
// reach and then pass the end of the integer register file.
//
// Each argument is weighted by a distinct power of ten so a misplaced register
// is a wrong number rather than a plausible one, and each result is offset by a
// distinct constant so reading a neighbouring witness slot is visible.

public enum SwiftwitnessyError: Error {
    case refused(Int)
}

public protocol SwiftwitnessyShapes {
    func nullary() -> Int
    func twoArgs(_ a: Int, _ b: Int) -> Int
    mutating func bump(_ a: Int)
    func fallible(_ a: Int) throws -> Int
    func ret1() -> Int
    func ret2() -> (Int, Int)
    func ret3() -> (Int, Int, Int)
    func ret4() -> (Int, Int, Int, Int)
    func ret5() -> (Int, Int, Int, Int, Int)
    func sevenArgs(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int) -> Int
    func eightArgs(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int) -> Int
    func chained(_ a: Int) -> Int
}

// chained is satisfied by this default implementation rather than by anything
// SwiftwitnessyImpl declares, so its witness is the extension's generic body,
// which re-dispatches nullary() through the Self witness table it was handed.
// Every other requirement here is witnessed by a thunk that forwards straight
// to a concrete method and never reads Self or the Self witness table, so
// nothing else in this protocol can tell the two trailing words apart.
extension SwiftwitnessyShapes {
    public func chained(_ a: Int) -> Int { nullary() &+ a &* 100000 }
}

extension SwiftwitnessyImpl {
    // chainedOnImpl is Swift computing the same answer for the same receiver,
    // so the Go side compares against Swift rather than against itself. It is a
    // static method rather than a top-level function so that swiftgen, which
    // binds every top-level Int-shaped function it sees, does not pick it up.
    public static func chainedOnImpl(_ base: Int, _ a: Int) -> Int {
        SwiftwitnessyImpl(base: base).chained(a)
    }
}

public struct SwiftwitnessyImpl: SwiftwitnessyShapes {
    public var base: Int
    public init(base: Int) { self.base = base }

    public func nullary() -> Int { base &+ 1 }
    public func twoArgs(_ a: Int, _ b: Int) -> Int { base &+ a &* 10 &+ b &* 1000 }
    public mutating func bump(_ a: Int) { base = base &+ a &* 7 }
    public func fallible(_ a: Int) throws -> Int {
        if a < 0 { throw SwiftwitnessyError.refused(a) }
        return base &+ a &* 3
    }
    public func ret1() -> Int { base &+ 10 }
    public func ret2() -> (Int, Int) { (base &+ 20, base &+ 21) }
    public func ret3() -> (Int, Int, Int) { (base &+ 30, base &+ 31, base &+ 32) }
    public func ret4() -> (Int, Int, Int, Int) { (base &+ 40, base &+ 41, base &+ 42, base &+ 43) }
    public func ret5() -> (Int, Int, Int, Int, Int) { (base &+ 50, base &+ 51, base &+ 52, base &+ 53, base &+ 54) }
    public func sevenArgs(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int) -> Int {
        base &+ a &+ b &* 10 &+ c &* 100 &+ d &* 1000 &+ e &* 10000 &+ f &* 100000 &+ g &* 1000000
    }
    public func eightArgs(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int) -> Int {
        base &+ a &+ b &* 10 &+ c &* 100 &+ d &* 1000 &+ e &* 10000 &+ f &* 100000 &+ g &* 1000000 &+ h &* 10000000
    }
}

// SwiftwitnessyBox is generic, so its conformance emits a witness table
// *pattern* rather than a table. A fully-instantiated SwiftwitnessyBox<Int> has
// a table the runtime instantiates on demand; the pattern itself is not one.
public struct SwiftwitnessyBox<T>: SwiftwitnessxTwo {
    public var base: Int
    public var value: T
    public init(base: Int, value: T) { self.base = base; self.value = value }
    public func zeta() -> Int { base &+ 44 }
    public func alpha() -> Int { base &+ 55 }
}

// SwiftwitnessyNonConformer conforms to nothing, so a conformance query for it
// has a genuinely absent answer rather than one that merely was not found.
public struct SwiftwitnessyNonConformer {
    public var base: Int
    public init(base: Int) { self.base = base }
}

// SwiftwitnessyCarrier is conformed to by SwiftwitnessyBox only when its
// element itself conforms, so SwiftwitnessyBox<SwiftwitnessxImpl> conforms and
// SwiftwitnessyBox<Int> genuinely does not. A conditional conformance also
// needs the element's witness table stored alongside its own, which is the case
// where the runtime must instantiate a table rather than hand back the pattern.
public protocol SwiftwitnessyCarrier {
    func carried() -> Int
}

extension SwiftwitnessyBox: SwiftwitnessyCarrier where T: SwiftwitnessxTwo {
    public func carried() -> Int { base &+ value.zeta() }
}

// swiftclosurexCall invokes a nonescaping thick Swift closure. It is the
// smallest fixture for measuring a Go-provided Swift function value.
public func swiftclosurexCall(_ f: () -> Int) -> Int {
    f()
}

private final class SwiftClosureBox {
    let f: () -> Int

    init(_ f: @escaping () -> Int) {
        self.f = f
    }
}

// swiftclosurexEscapingContext captures a nonnil raw context in a thick Swift
// closure, lets that closure escape into a heap box, and then invokes it.
// The callback stays C-convention; the fixture owns the reabstraction.
@inline(never)
public func swiftclosurexEscapingContext(
    _ context: UnsafeRawPointer,
    _ callback: @escaping @convention(c) (UnsafeRawPointer) -> Int
) -> Int {
    let box = SwiftClosureBox { callback(context) }
    return box.f()
}

// swiftclosurexGenericCall invokes a generic thick Swift closure. Its generic
// return ABI is deliberately left unspecialized for the E5 probe.
@inline(never)
public func swiftclosurexGenericCall<A>(_ f: () -> A) -> A {
    f()
}

// MARK: - B0 call-plan class coverage
//
// One declaration per call-plan class the B0 catalogue marks missing. B0 does
// not widen eligibility: each declaration below flows through the existing
// classifier and comes out refused, with the stable reason its class carries.

// MARK: B2 — packed sub-word aggregate
//
// PackedSubword's fields are sub-word (Int8/Int16/Int32), so no measured
// lowering can carry the value in a register. The init's parameter types also
// stop a receiver from forming, so the struct is refused rather than bound.
public struct PackedSubword {
    public var a: Int8
    public var b: Int16
    public var c: Int32
    public var d: Int
    public init(a: Int8, b: Int16, c: Int32, d: Int) {
        self.a = a; self.b = b; self.c = c; self.d = d
    }
}
public func packedSubwordSum(_ p: PackedSubword) -> Int {
    return Int(p.a) + Int(p.b) + Int(p.c) + p.d
}

// MARK: B3 — Dictionary, Set and variadic parameters
//
// Dictionary and Set are not stdlib types section 3 names, so neither is
// refused in the classifier; each reaches bind and is refused there for the
// missing lowering. A variadic parameter is refused by name in the classifier.
public func dictionaryLookup(_ d: [Int: Int], _ key: Int) -> Int {
    return d[key] ?? -1
}
public func setContains(_ s: Set<Int>, _ v: Int) -> Bool {
    return s.contains(v)
}
public func variadicSum(_ values: Int...) -> Int {
    var t = 0
    for v in values { t += v }
    return t
}

// MARK: D2 — @objc selector entry and ObjC block parameter
//
// ObjCBox is a class with a superclass, so no receiver forms around it; its
// init and its @objc method are refused as members of a non-struct parent.
// callObjCBlock takes an @convention(block) closure, which needs a fabricated
// descriptor to cross the boundary.
public class ObjCBox: NSObject {
    @objc public func objcPing(_ x: Int) -> Int { return x &+ 1 }
    override public init() { super.init() }
}
public func callObjCBlock(_ b: @escaping @convention(block) (Int) -> Int, _ x: Int) -> Int {
    return b(x)
}

// MARK: T3 — key path parameter
//
// A KeyPath is built by the runtime from a compiler-emitted pattern, and its
// accessors are local symbols. Neither half is reachable, so the parameter is
// refused by name.
public func readKeyPath(_ kp: KeyPath<AccS1, Int>, _ root: AccS1) -> Int {
    return root[keyPath: kp]
}

// MARK: C2 — native escaping closure
//
// swiftclosurexEscapingNative is the native-trampoline counterpart of
// swiftclosurexEscapingContext: an @escaping thick closure in a parameter and
// a function type in the result. A Go caller can neither construct the former
// nor invoke the latter.
public func swiftclosurexEscapingNative(_ f: @escaping () -> Int) -> () -> Int {
    return f
}

// MARK: A1 and A2 — async task and actor isolation
//
// asyncDouble crosses an executor boundary and carries the async ABI; it is
// refused for the async signature. mainActorIdentity is @MainActor-isolated
// and is refused as an actor-isolated declaration.
public func asyncDouble(_ x: Int) async -> Int {
    return x &* 2
}

@MainActor
public func mainActorIdentity(_ x: Int) -> Int {
    return x
}

// MARK: T2 — opaque result type
//
// makeOpaqueValue returns `some CustomValueProtocol`, an opaque result whose
// concrete type the caller cannot name. Dropped if the interface spelling does
// not parse as a refused declaration.
public func makeOpaqueValue(_ base: Int) -> some CustomValueProtocol {
    return ConcreteCustomValue(val: base)
}

// MARK: B2 — aggregate and packed lowering
//
// The b2x prefix marks declarations roadmap B2's slice owns. Each exercises
// one measured ABI shape: a tuple result, a homogeneous-float aggregate, a
// frozen or resilient struct value, a packed sub-word stack value, or one
// side of the register/indirect return cutover. Every declaration is a
// top-level function the generator binds and the generated differential runs
// against Swift.

// b2xPairSum takes a @frozen two-word struct by value: the fields travel in
// x0 and x1 as two consecutive integer words. The weight makes the field
// order observable, so swapping the two words is a wrong number.
//
// The name shares no word with AccF2. B2 chose it that way because the
// mangler of the time could not compress an identifier against a word already
// in the symbol. G1m models that compression, and b2xTakeF2 below is the same
// shape under the name B2 had to avoid, so the grammar cannot be evaded by
// renaming a declaration again.
@inline(never)
public func b2xPairSum(_ v: AccF2) -> Int {
    return v.a &+ v.b &* 10
}

// b2xMakeQuad returns a @frozen four-word struct in x0 through x3: four words
// is the widest register return, so this is the direct side of the
// register/indirect return cutover.
@inline(never)
public func b2xMakeQuad(_ a: Int, _ b: Int, _ c: Int, _ d: Int) -> AccF4 {
    return AccF4(a: a, b: b, c: c, d: d)
}

// b2xMakeQuint returns a @frozen five-word struct through x8: five words is
// past the register return cutoff, so this is the indirect side of the same
// cutover.
@inline(never)
public func b2xMakeQuint(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int) -> AccF5 {
    return AccF5(a: a, b: b, c: c, d: d, e: e)
}

// b2xSpillNarrow fills the eight integer registers with seven words and one
// Int8, then spills an Int16 that is packed to two bytes at the start of the
// stack area rather than to a whole word. The weights make each position
// observable.
@inline(never)
public func b2xSpillNarrow(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int8, _ i: Int16) -> Int {
    return a &+ b &* 10 &+ c &* 100 &+ d &* 1000 &+ e &* 10000 &+ f &* 100000 &+ g &* 1000000 &+ Int(h) &* 10000000 &+ Int(i) &* 100000000
}

// b2xSumNineFloats passes nine Float values. The first eight fill v0 through
// v7; the ninth is packed as four bytes at the start of the stack area.
@inline(never)
public func b2xSumNineFloats(_ a: Float, _ b: Float, _ c: Float, _ d: Float, _ e: Float, _ f: Float, _ g: Float, _ h: Float, _ i: Float) -> Float {
    var t = a
    t = t + b
    t = t + c
    t = t + d
    t = t + e
    t = t + f
    t = t + g
    t = t + h
    t = t + i
    return t
}

// b2xSumMixedOverflow stacks a word and two narrower values: the ninth Int
// occupies the first eight bytes of the stack area, the Int8 is packed at
// byte 8, and the Int16 at byte 10, where its own alignment puts it. The
// weighted sum is sensitive to each value, so a packed value at the wrong
// offset is a wrong number.
@inline(never)
public func b2xSumMixedOverflow(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int, _ f: Int, _ g: Int, _ h: Int, _ i: Int, _ j: Int8, _ k: Int16) -> Int {
    return a &+ b &* 10 &+ c &* 100 &+ d &* 1000 &+ e &* 10000 &+ f &* 100000 &+ g &* 1000000 &+ h &* 10000000 &+ i &* 100000000 &+ Int(j) &* 1000000000 &+ Int(k) &* 10000000000
}

// MARK: G1m — canonical symbol encoding
//
// The g1mx prefix marks declarations roadmap G1m's slice owns. None of them
// is here for its calling convention: each one pins one production of Swift's
// name mangling that swiftmangle previously refused, and the gate of record is
// byte equality with nm's export table, not a demangler round trip.
//
// The three b2x names below are the ones roadmap B2 had to rename around --
// b2xPairSum, b2xMakeQuad and b2xMakeQuint are the renamed spellings and stay
// where they are. Both spellings must be nameable, so that a later slice
// cannot evade the compression grammar by renaming a declaration.

// b2xTakeF2 is b2xPairSum under the name B2 could not mangle: F2 is a word of
// both the function's name and the parameter type's, so Swift writes AccF2 as
// 03AccD0, a reference to the word F2 already in the symbol.
@inline(never)
public func b2xTakeF2(_ v: AccF2) -> Int {
    return v.a &+ v.b &* 10
}

// b2xRetF4 is b2xMakeQuad under B2's original name: the shared word is F4.
@inline(never)
public func b2xRetF4(_ a: Int, _ b: Int, _ c: Int, _ d: Int) -> AccF4 {
    return AccF4(a: a, b: b, c: c, d: d)
}

// b2xRetF5 is b2xMakeQuint under B2's original name: the shared word is F5.
@inline(never)
public func b2xRetF5(_ a: Int, _ b: Int, _ c: Int, _ d: Int, _ e: Int) -> AccF5 {
    return AccF5(a: a, b: b, c: c, d: d, e: e)
}

// g1mxSumInts takes a bound generic nominal, Array<Int>, whose argument list
// swiftmangle previously could not write at all.
@inline(never)
public func g1mxSumInts(_ a: [Int]) -> Int {
    return a.reduce(0, &+)
}

// g1mxEchoInts names Array<Int> twice. The second mention is a back-reference
// to the entity index the first one took, not the type written again.
@inline(never)
public func g1mxEchoInts(_ a: [Int]) -> [Int] {
    return a
}

// g1mxThreeArrays names Array<Int> three times running, which is the
// repeat-count form of a back-reference run rather than three separate ones.
@inline(never)
public func g1mxThreeArrays(_ a: [Int], _ b: [Int], _ c: [Int]) -> Int {
    return a.count &+ b.count &* 10 &+ c.count &* 100
}

// g1mxOptionalInt is the sugared optional, which is the wrapped type followed
// by Sg rather than the general bound generic form.
@inline(never)
public func g1mxOptionalInt(_ a: Int?) -> Int? {
    return a
}

// g1mxOptionalPair wraps a module nominal in an optional, so the optional's
// entity index follows the two the nominal takes.
@inline(never)
public func g1mxOptionalPair(_ a: AccF2?) -> Int {
    return a?.a ?? -1
}

// g1mxCountPairs takes a Dictionary, whose two-argument list is the shape
// swiftmangle refused outright for its brackets.
@inline(never)
public func g1mxCountPairs(_ d: [String: Int]) -> Int {
    return d.count
}

// g1mxEchoPairs names the same Dictionary twice.
@inline(never)
public func g1mxEchoPairs(_ d: [String: Int]) -> [String: Int] {
    return d
}

// g1mxCountSet takes a Set, the third bracketed spelling.
@inline(never)
public func g1mxCountSet(_ s: Set<Int>) -> Int {
    return s.count
}

// g1mxEchoSet names the same Set twice.
@inline(never)
public func g1mxEchoSet(_ s: Set<Int>) -> Set<Int> {
    return s
}

// g1mxScaleVector takes and returns SIMD4<Float>. The base nominal is written
// in full once and the bound type is back-referenced, which is the pair of
// productions B2 measured and could not write.
@inline(never)
public func g1mxScaleVector(_ v: SIMD4<Float>) -> SIMD4<Float> {
    return v * 2.0
}

// g1mxVectorWidths names SIMD4<Float> and SIMD4<Double>. The second bound
// type back-references the base nominal alone, not the bound type.
@inline(never)
public func g1mxVectorWidths(_ v: SIMD4<Float>, _ w: SIMD4<Double>) -> Double {
    return Double(v.sum()) + w.sum()
}

// g1mxPairSumPair names AccF2 twice: the second is a back-reference.
@inline(never)
public func g1mxPairSumPair(_ a: AccF2, _ b: AccF2) -> Int {
    return a.a &+ b.b &* 10
}

// g1mxEchoPair returns the nominal it takes, so the back-reference falls
// between the result and the parameter rather than between two parameters.
@inline(never)
public func g1mxEchoPair(_ v: AccF2) -> AccF2 {
    return v
}

// g1mxMixedRun puts a back-reference next to a module context reference: the
// run is written with one A and one letter per entry.
@inline(never)
public func g1mxMixedRun(_ a: AccF2, _ b: AccF2, _ c: AccF4) -> Int {
    return a.a &+ b.b &* 10 &+ c.d &* 100
}

// g1mxArrayOfPairs nests a module nominal inside a bound generic.
@inline(never)
public func g1mxArrayOfPairs(_ a: [AccF2]) -> Int {
    return a.count
}

// g1mxThreeStrings repeats a standard substitution three times, which is the
// S3S repeat form and not a back-reference run.
@inline(never)
public func g1mxThreeStrings(_ a: String, _ b: String, _ c: String) -> Int {
    return a.count &+ b.count &* 10 &+ c.count &* 100
}

// G1mHolder carries the method shapes. A method's receiver takes entity
// indices before the signature does, so a method naming its own type or
// another module type is a different numbering from the top-level case.
public struct G1mHolder {
    public var base: Int
    public init(base: Int) { self.base = base }

    // combine names G1mHolder in a signature whose context is G1mHolder.
    @inline(never)
    public func combine(_ other: G1mHolder) -> Int {
        return base &+ other.base &* 10
    }

    // scale names a different module type from inside a nominal context.
    @inline(never)
    public func scale(_ v: AccF2) -> Int {
        return base &* v.a &+ v.b
    }
}

// b2vxMixVector interleaves a vector with scalars in the floating-point
// register file. The measured lowering puts a in d0, v whole in q1 and b in
// d2, so a vector consumes exactly one index of the shared file.
@inline(never)
public func b2vxMixVector(_ a: Double, _ v: SIMD4<Float>, _ b: Double) -> Double {
    return a * 100 + Double(v.sum()) * 10 + b
}

// b2vxScaleWithBias returns a vector after a scalar argument, so the result
// register is v0 while the vector argument sits in v1.
@inline(never)
public func b2vxScaleWithBias(_ bias: Double, _ v: SIMD4<Float>) -> SIMD4<Float> {
    return v * Float(bias)
}

// The b3ax prefix marks declarations roadmap B3a's slice owns: the two enum
// layouts the Swift ABI uses. A single-payload enum keeps its tag in the
// payload's spare bits when the payload has them, and in a tag word of its own
// when it does not, so an implementation that assumes one layout is silently
// wrong on the other half of these.

// b3axSpareTag takes an optional whose payload is a three-case no-payload
// enum. The payload occupies one byte and takes only 0, 1 and 2, so .none is
// the spare value 3 and the whole optional is one word.
@inline(never)
public func b3axSpareTag(_ e: SimpleEnum?) -> Int {
    switch e {
    case .none: return 100
    case .some(let v): return v.rawValue
    }
}

// b3axMakeSpare returns that same spare-bit optional, so the tag comes back in
// the low byte of x0 with no second register written.
@inline(never)
public func b3axMakeSpare(_ i: Int) -> SimpleEnum? {
    switch i {
    case 0: return .alpha
    case 1: return .beta
    case 2: return .gamma
    default: return nil
    }
}

// b3axOptionalBool is the other spare-bit payload: a Bool takes 0 and 1 in its
// byte, so .none is 2.
@inline(never)
public func b3axOptionalBool(_ v: Bool?) -> Bool? {
    guard let v else { return nil }
    return !v
}

// b3axMixOptional puts a tag-word optional between two Int arguments. Int64
// fills its word and has no spare bits, so the value takes x1 and its tag x2,
// and b lands in x3 rather than x2.
@inline(never)
public func b3axMixOptional(_ a: Int, _ v: Int64?, _ b: Int) -> Int {
    return a * 100 + Int(v ?? 7) * 10 + b
}

// b3axBoxOptional is an optional wrapping a frozen one-word struct, which is
// the tag-word layout again: the field in one register and the tag in the
// next. Returning it makes both halves of the convention observable.
@inline(never)
public func b3axBoxOptional(_ v: AccF1?) -> AccF1? {
    guard let v else { return nil }
    return AccF1(a: v.a &* 3)
}

// b3axEnumRoundTrip takes and returns the bare no-payload enum, so the case
// index travels both ways with no optional wrapping it.
@inline(never)
public func b3axEnumRoundTrip(_ e: SimpleEnum) -> SimpleEnum {
    switch e {
    case .alpha: return .gamma
    case .beta: return .alpha
    case .gamma: return .beta
    }
}

// B3aResilientChoice is not frozen, so a later version of this module may add
// a case and the caller is not entitled to name the tag width. Its parameter
// is refused under a reason that says so.
public enum B3aResilientChoice {
    case one
    case two
}

@inline(never)
public func b3axTakeResilient(_ e: B3aResilientChoice) -> Int {
    switch e {
    case .one: return 1
    case .two: return 2
    }
}

// B3aPayload is frozen and carries an associated value, which makes it a
// single-payload enum other than Optional. Where its tag lives depends on the
// payload's spare bits, and nothing here measures that for a module enum, so
// the parameter is refused under a reason that names the payload case.
@frozen
public enum B3aPayload {
    case empty
    case value(Int)
}

@inline(never)
public func b3axTakePayload(_ e: B3aPayload) -> Int {
    switch e {
    case .empty: return 0
    case .value(let v): return v
    }
}

// B3aEmpty is frozen and uninhabited: it has no case, so it has no tag to
// travel as. A parameter of an uninhabited type cannot be supplied, and the
// generator refuses it by name rather than emitting a binding no caller can
// use.
@frozen
public enum B3aEmpty {
}

@inline(never)
public func b3axTakeEmpty(_ e: B3aEmpty) -> Int {
    switch e {
    }
}

// MARK: - B3b: String ownership and Unicode round trip
//
// The b3bx prefix marks the String declarations the generated bindings own.
// swiftstring's own swiftstringx declarations stay as they are: they are
// called through swiftcall by hand, and these are called through a plan.
//
// A String travels in two consecutive integer registers, the count-and-flags
// word first and the object word second, and the two conventions differ by
// direction. A parameter is +0 guaranteed — a Swift caller emits no
// retain/release pair around the call and the callee releases nothing — so
// the caller keeps the storage. A result is +1: the callee retains the object
// word before returning it and the caller owes exactly one release.

// b3bxScalarCount returns the number of Unicode scalars, which differs from
// the UTF-8 byte count for every multi-byte scalar and differs again from the
// character count where a combining mark joins a base. A binding that
// truncated the text at a byte boundary would report a different number.
@inline(never)
public func b3bxScalarCount(_ s: String) -> Int {
    return s.unicodeScalars.count
}

// b3bxEcho returns its argument, which is the round trip: a String built
// outside Swift goes in at +0 and comes back out at +1 through a retain the
// callee emits. Nothing about the text is recomputed, so a wrong byte on the
// way in is a wrong byte on the way out.
@inline(never)
public func b3bxEcho(_ s: String) -> String {
    return s
}

// b3bxWrap builds a new heap-backed String around its argument, so that the
// value returned is storage Swift allocated during the call rather than the
// caller's own. The marks are multi-byte on purpose.
@inline(never)
public func b3bxWrap(_ s: String) -> String {
    return "«" + s + "»"
}

// b3bxMixString puts a String between two Ints. This is the declaration that
// makes the two-word width visible: b travels in x3, and a binding that
// counted the String as one register would deliver it to x2, on top of the
// object word.
@inline(never)
public func b3bxMixString(_ a: Int, _ s: String, _ b: Int) -> Int {
    return a &+ s.utf8.count &* 10 &+ b &* 1000
}

// b3bxTakeSubstring takes a Substring. A Substring is a String plus a range
// into it, so it neither has String's layout nor owns its own storage, and
// nothing here measures it. The parameter is refused by name.
@inline(never)
public func b3bxTakeSubstring(_ s: Substring) -> Int {
    return s.utf8.count
}

// b3bxTakeStaticString takes a StaticString, which is a pointer and a length
// into the binary's constant data rather than a String. Admitting it because
// its name ends in String is the mistake the refusal prevents.
@inline(never)
public func b3bxTakeStaticString(_ s: StaticString) -> Int {
    return s.utf8CodeUnitCount
}

// b3bxTakeOptionalString takes String?. The optional of a two-word type has a
// tag placement of its own that nothing here measures, so admitting String
// does not admit String?.
@inline(never)
public func b3bxTakeOptionalString(_ s: String?) -> Int {
    return s?.utf8.count ?? -1
}

// B3d: hashed collections, Dictionary and Set.
//
// Every declaration here returns a scalar or a String. A Dictionary and a Set
// iterate in an order that comes from a per-process hash seed, so a fixture
// that returned one, or that printed one, would compare differently on every
// run. Counting, looking a key up and summing are order-free, and that is the
// whole reason these are the shapes measured.

// b3dxCountPairs takes a Dictionary with a String key and reports its count.
@inline(never)
public func b3dxCountPairs(_ d: [String: Int]) -> Int {
    return d.count
}

// b3dxCountIntPairs takes a Dictionary with an Int key and a Double value.
@inline(never)
public func b3dxCountIntPairs(_ d: [Int: Double]) -> Int {
    return d.count
}

// b3dxValueForKey looks one key up, which is order-free. An absent key reports
// -1 rather than trapping, so a wrong build fails the comparison instead of
// the process.
@inline(never)
public func b3dxValueForKey(_ d: [String: Int], _ k: String) -> Int {
    return d[k] ?? -1
}

// b3dxTextForKey looks a String value up, so the differential moves a String
// out of a Dictionary as well as into one.
@inline(never)
public func b3dxTextForKey(_ d: [String: String], _ k: String) -> String {
    return d[k] ?? "absent"
}

// b3dxUpsertCount inserts a key that may already be present and reports the
// count afterwards. This is the declaration duplicate semantics turns on: a
// repeated key replaces the value, so the count does not grow.
@inline(never)
public func b3dxUpsertCount(_ d: [String: Int], _ k: String, _ v: Int) -> Int {
    var m = d
    m[k] = v
    return m.count
}

// b3dxUpsertValue is b3dxUpsertCount's other half: the value the key holds
// after the insert. Replacement is only observable through both.
@inline(never)
public func b3dxUpsertValue(_ d: [String: Int], _ k: String, _ v: Int) -> Int {
    var m = d
    m[k] = v
    return m[k] ?? -1
}

// b3dxMixPairs puts a Dictionary between two Int arguments, so a lowering that
// spent the wrong number of registers on it delivers the wrong b.
@inline(never)
public func b3dxMixPairs(_ a: Int, _ d: [String: Int], _ b: Int) -> Int {
    return a &+ d.count &* 10 &+ b &* 1000
}

// b3dxCountSet reports a Set's count.
@inline(never)
public func b3dxCountSet(_ s: Set<Int>) -> Int {
    return s.count
}

// b3dxSumSet sums a Set, which is order-free because addition is.
@inline(never)
public func b3dxSumSet(_ s: Set<Int>) -> Int {
    return s.reduce(0, &+)
}

// b3dxCountTexts reports the count of a Set of String.
@inline(never)
public func b3dxCountTexts(_ s: Set<String>) -> Int {
    return s.count
}

// b3dxInsertCount inserts an element that may already be present and reports
// the count. Inserting an equal element is a no-op, so the count does not grow.
@inline(never)
public func b3dxInsertCount(_ s: Set<Int>, _ e: Int) -> Int {
    var m = s
    m.insert(e)
    return m.count
}

// b3dxMixSet puts a Set between two Int arguments, for the same reason
// b3dxMixPairs does.
@inline(never)
public func b3dxMixSet(_ a: Int, _ s: Set<Int>, _ b: Int) -> Int {
    return a &+ s.count &* 10 &+ b &* 1000
}

// b3dxTakeDoubleKeys takes a Dictionary keyed by Double. Double is Hashable,
// but it is not a key this engine measured, and admitting it because the
// spelling parses would be admitting an unmeasured hash. Refused by name.
@inline(never)
public func b3dxTakeDoubleKeys(_ d: [Double: Int]) -> Int {
    return d.count
}

// b3dxTakeNestedPairs takes a Dictionary whose value is itself a Dictionary.
// The outer word is the same one word, but the inner collection is a value the
// builder here cannot make. Refused by name.
@inline(never)
public func b3dxTakeNestedPairs(_ d: [String: [String: Int]]) -> Int {
    return d.count
}

// b3dxTakeOptionalPairs takes [String: Int]?. The optional of a bridge-object
// word has a tag placement of its own that nothing here measures, so admitting
// a Dictionary does not admit an optional one.
@inline(never)
public func b3dxTakeOptionalPairs(_ d: [String: Int]?) -> Int {
    return d?.count ?? -1
}

// b3dxEchoPairs returns a Dictionary. Reading one back would mean decoding
// Swift's native hashed storage, whose bucket order comes from the per-process
// seed, so the result is refused by name rather than guessed at.
@inline(never)
public func b3dxEchoPairs(_ d: [String: Int]) -> [String: Int] {
    return d
}

// b3dxEchoSet returns a Set, refused for the same reason as b3dxEchoPairs.
@inline(never)
public func b3dxEchoSet(_ s: Set<Int>) -> Set<Int> {
    return s
}

// B3e. A Swift variadic is not a C variadic. Swift builds an Array at the call
// site and the callee takes that one Array, so these declarations are lowered
// through the Array path and differ from an Array parameter only in their
// mangled name and in how a Swift call site spells the argument.
//
// The fold is order-sensitive on purpose: a sum would agree with itself when
// the elements arrive reversed, and reversing them is one of the mutations the
// teeth apply.
@inline(never)
public func b3exFoldVariadic(_ xs: Int...) -> Int {
    var t = 17
    for x in xs { t = t &* 1000003 &+ x }
    return t
}

// b3exFoldLabelled is the same shape with a label, because a labelled variadic
// mangles differently — the parameter becomes a named tuple element — and a
// call site spells it f(values: 1, 2, 3).
@inline(never)
public func b3exFoldLabelled(values xs: Double...) -> Double {
    var t = 1.5
    for x in xs { t = t * 3.0 + x }
    return t
}

// b3exMixVariadic puts a variadic between two scalars, so that a variadic
// counted as anything other than one register moves the arguments after it.
@inline(never)
public func b3exMixVariadic(_ a: Int, _ xs: Int..., tail b: Int) -> Int {
    var t = a &* 1000 &+ b
    for x in xs { t = t &* 7 &+ x }
    return t
}

// b3exEchoVariadic returns the Array Swift built, so the result path is
// exercised for a variadic too: what comes back is an ordinary [Int] at +1.
@inline(never)
public func b3exEchoVariadic(_ xs: Int...) -> [Int] {
    return xs
}

// b3exCountBytes is refused, and refused for its element: no buffer of UInt8
// was built and compared, so UInt8 is not one of the measured element types.
// This is the shape of CoreMIDI's append(_ midiBytes: UInt8...).
@inline(never)
public func b3exCountBytes(_ bs: UInt8...) -> Int {
    return bs.count
}

// b3exJoinVariadic is refused for its element too: a String carries its own
// storage, which is unmeasured inside a buffer.
@inline(never)
public func b3exJoinVariadic(_ parts: String...) -> Int {
    return parts.count
}

// C1a. A native Swift thick closure passed out from Go: two integer words,
// the invocation function pointer and the context, with the context reaching
// the invocation function in x20. Nonescaping only — the callee below neither
// retains the closure nor keeps it past return, which is what lets the
// context word be an integer token rather than a Swift heap box.
@inline(never)
public func c1axApplyInt(_ f: (Int) -> Int, _ v: Int) -> Int {
    return f(v) &+ 1
}

// c1axMixClosure puts the closure between two scalars, so a closure counted
// as anything other than two integer words moves the arguments after it.
@inline(never)
public func c1axMixClosure(_ a: Int, _ f: (Int) -> Int, tail b: Int) -> Int {
    return f(a) &* 1000 &+ b
}

// c1axApplyTwice calls the closure more than once, so a lend that is good for
// only a single invocation, or that mixes up the two arguments, is caught.
// It is NOT a callee-saved-register witness: this build spills and reloads
// around each call, so nothing of the callee's lives in x19-x28 across the
// callback. That witness is swiftclosure/testdata/pressure.swift, built -O.
@inline(never)
public func c1axApplyTwice(_ f: (Int) -> Int, _ v: Int) -> Int {
    return f(v) &* 31 &+ f(v &+ 1)
}

// c1axStoreEscaping was refused by C1a: an escaping closure is retained by the
// callee, so its context must be a Swift heap box with a real reference count,
// and C1a lends an integer token that retaining would corrupt. C2a built the
// box, C2b measured its destruction and C2c put it behind a generated callback
// value, so this is bound now. It stores and answers 0; what invokes the
// stored closure afterwards is c2cxCall below.
@inline(never)
public func c1axStoreEscaping(_ f: @escaping (Int) -> Int) -> Int {
    c1axStored = f
    return 0
}

var c1axStored: ((Int) -> Int)? = nil

// c1axApplyString is refused for its closure's types: C1a measured scalar
// captures and a scalar result only, and a String crossing the boundary
// inside a closure is unmeasured ownership.
@inline(never)
public func c1axApplyString(_ f: (String) -> String) -> Int {
    return f("x").count
}

// MARK: C2c — generated escaping callbacks
//
// The pair below is what makes an escaping callback observable from Go.
// c2cxInstall stores the closure and returns; c2cxCall invokes whatever is
// stored from a later call, when nothing of the installing call's frame is
// live any more. A binding that lent the closure for the duration of the
// installing call, as a nonescaping one is lent, answers c2cxCall's default
// instead of the Go func's result.

private var c2cxSlot: ((Int) -> Int)?

@inline(never)
public func c2cxInstall(_ f: @escaping (Int) -> Int) -> Int {
    c2cxSlot = f
    return 0
}

// c2cxCall invokes the stored closure and answers -1 when there is none, so
// "no closure stored" and "the closure answered something" are different
// answers rather than both zero.
@inline(never)
public func c2cxCall(_ v: Int) -> Int {
    guard let f = c2cxSlot else { return -1 }
    return f(v)
}

// c2cxClear drops the stored closure, which is the callee giving up its
// reference to the context. It answers 0 rather than Void because a binding
// with no result has nothing to compare against Swift.
@inline(never)
public func c2cxClear() -> Int {
    c2cxSlot = nil
    return 0
}

// c2cxCallOnForeignThread invokes the stored closure on a thread this module
// spawns and joins -- a thread the Go runtime did not create and has never
// seen. It is the generated counterpart of the swiftclosure foreign-thread
// probe: the same delivery, reached through a binding rather than through a
// hand-written lend.
@inline(never)
public func c2cxCallOnForeignThread(_ v: Int) -> Int {
    var result = -1
    let sem = DispatchSemaphore(value: 0)
    let t = Thread {
        result = c2cxSlot?(v) ?? -1
        sem.signal()
    }
    t.stackSize = 512 * 1024
    t.start()
    sem.wait()
    return result
}

// The nullary pair. An escaping () -> Int is the other shape C2c lends, and
// it needs its own declarations: the generated callback type differs from the
// value-taking one in the trampoline it names, and a type nothing calls is a
// type nothing measured.

private var c2cxNullarySlot: (() -> Int)?

@inline(never)
public func c2cxInstallNullary(_ f: @escaping () -> Int) -> Int {
    c2cxNullarySlot = f
    return 0
}

@inline(never)
public func c2cxCallNullary() -> Int {
    guard let f = c2cxNullarySlot else { return -1 }
    return f()
}

@inline(never)
public func c2cxClearNullary() -> Int {
    c2cxNullarySlot = nil
    return 0
}

// T1b: one generic function, executed at two substitutions of different
// layout. The declaration is appended at the end of the file so that no
// existing declaration's ledger index moves.
//
// T1bxWide is three words where Int is one, so MemoryLayout<A>.size differs by
// three to one between the two substitutions. The size is read out of the value
// witness table hanging off the metadata pointer, so exchanging the two
// metadata words makes the callee read the other type's table and return the
// other substitution's answer — a plausible integer, with no fault. That is the
// specification's section 3.2 and the reason the order swap is T1b's gate.
//
// The body also reads the first byte of each value, so the answer depends on
// the two indirect value pointers as well as on the two metadata words. A swap
// of either pair changes the number.

public struct T1bxWide {
    public var a: Int
    public var b: Int
    public var c: Int
    public init(a: Int, b: Int, c: Int) { self.a = a; self.b = b; self.c = c }
}

@inline(never)
public func t1bxLayoutCode<A, B>(_ a: A, _ b: B) -> Int {
    var code = MemoryLayout<A>.size * 1000 + MemoryLayout<B>.size
    withUnsafeBytes(of: a) { code = code * 1000 + Int($0[0]) }
    withUnsafeBytes(of: b) { code = code * 1000 + Int($0[0]) }
    return code
}

// T1c: runtime metadata instantiation and conformance acquisition. These
// declarations are appended at the end of the file so that no existing
// declaration's ledger index moves.
//
// T1b passed metadata the caller already had. Here the metadata does not exist
// until it is asked for: a bound generic nominal has no static metadata symbol,
// so T1cxBox<Swift.Int> can only come from T1cxBox's accessor called with
// Swift.Int's metadata. And a conditional conformance's witness table has no
// symbol either, so it can only come from a runtime conformance query.
//
// Every conformance below is written as an extension rather than in an
// inheritance clause. An interface prints an extension's protocol and its where
// clause; an inheritance clause is printed where nothing reads it. Deciding
// whether T1cxBox<Swift.Int> conforms is what separates the presence side from
// the absence side, so the interface has to say it.
//
// The constants are chosen so that the right witness table, the wrong
// protocol's table and the element's own table each compute a DIFFERENT
// integer. SwiftwitnessyBox above cannot do that: its zeta and
// SwiftwitnessxImpl's both compute base + 44, so passing the wrong one of the
// two returns the right answer and a gate built on it would be green for the
// wrong reason.

public protocol T1cxUnit {
    static func unit() -> Int
}

// T1cxTag is a second single-requirement protocol conformed to by the same
// generic type, so a witness table for the wrong protocol is a table of the
// right shape holding the wrong function.
public protocol T1cxTag {
    static func tag() -> Int
}

// T1cxHolder has an associated type, so a requirement written on H.Element
// constrains a type no substitution spells.
public protocol T1cxHolder {
    associatedtype Element
    static func seed() -> Int
}

// T1cxElem is three words, so a box holding one has a size no other
// instantiation in this file shares.
public struct T1cxElem {
    public var base: Int
    public var extra: Int
    public var more: Int
    public init(base: Int, extra: Int, more: Int) {
        self.base = base
        self.extra = extra
        self.more = more
    }
}

extension T1cxElem: T1cxUnit {
    public static func unit() -> Int { 41 }
}

// T1cxPlain conforms to nothing, so a conformance query for it has a genuinely
// absent answer rather than one that merely was not found.
public struct T1cxPlain {
    public var base: Int
    public init(base: Int) { self.base = base }
}

public struct T1cxBox<T> {
    public var slot: Int
    public var value: T
    public init(slot: Int, value: T) {
        self.slot = slot
        self.value = value
    }
}

extension T1cxBox: T1cxTag {
    public static func tag() -> Int { 555 }
}

extension T1cxBox: T1cxUnit where T: T1cxUnit {
    public static func unit() -> Int { T.unit() &* 1000 &+ 7 }
}

extension T1cxBox: T1cxHolder {
    public typealias Element = T
    public static func seed() -> Int { 9 }
}

// T1cxPair takes two type parameters and stores the first twice, so its size
// differs between <A, B> and <B, A>. Exchanging the two generic arguments of a
// metadata accessor call is therefore an exact wrong integer rather than a
// plausible one.
public struct T1cxPair<A, B> {
    public var a: A
    public var b: B
    public var c: A
    public init(a: A, b: B, c: A) {
        self.a = a
        self.b = b
        self.c = c
    }
}

// t1cxLayoutSize reads the size out of the value witness table hanging off the
// metadata it is handed, so its answer is a property of the instantiation and
// not of the symbol called.
@inline(never)
public func t1cxLayoutSize<T>(_ t: T.Type) -> Int {
    MemoryLayout<T>.size
}

// t1cxUnit dispatches through the witness table for T : T1cxUnit, which for a
// conditional conformance the runtime instantiates and never emits.
@inline(never)
public func t1cxUnit<T>(_ t: T.Type) -> Int where T: T1cxUnit {
    T.unit()
}

// t1cxHeldUnit carries two witness tables: H's own, and one for H.Element,
// which is a type the caller never spells.
@inline(never)
public func t1cxHeldUnit<H>(_ h: H.Type) -> Int where H: T1cxHolder, H.Element: T1cxUnit {
    H.seed() &* 100000 &+ H.Element.unit()
}


// MARK: - T2ax: existential containers, inline and boxed residency (swiftgen T2a)
//
// A value of protocol type travels in an opaque existential container: three
// words of inline buffer, the payload's type metadata, and one witness table.
// Whether the payload lives in those three words or in a separately allocated
// box is decided by the payload's value witness table at run time, and the two
// residencies have different ownership. A generator that guesses wrong returns
// the box address as though it were the value, which is a plausible integer.
//
// These declarations are the pair that makes the two residencies observable
// from Go, and the counter that makes a leak and a double free observable at
// all: both return plausible answers and neither faults on the happy path.

public protocol T2axValue {
    func t2axCode() -> Int
}

// T2axTracker has its own counter rather than sharing DestroyTracker's.
// DestroyTracker's static is read by the B3a and B3c gates, and a shared
// global makes this gate's arithmetic depend on test order.
// SwiftarrayxTracker exists for the same reason.
public final class T2axTracker {
    public static var gone: Int = 0
    public let id: Int
    public init(id: Int) { self.id = id }
    deinit { T2axTracker.gone += 1 }
}

public func t2axGoneCount() -> Int {
    return T2axTracker.gone
}

// t2axResetCount returns the count it cleared, so it has a result to compare
// against Swift rather than a Void the generator would refuse.
public func t2axResetCount() -> Int {
    let n = T2axTracker.gone
    T2axTracker.gone = 0
    return n
}

// T2axInline and T2axBoxed are the controlled residency pair. Each holds
// exactly one tracker, so one destroyed value is exactly one deinit, and they
// differ only in three padding words -- therefore only in residency.
public struct T2axInline: T2axValue {
    public var code: Int
    public var t: T2axTracker
    public init(code: Int) {
        self.code = code
        self.t = T2axTracker(id: code)
    }
    public func t2axCode() -> Int { return code }
}

public struct T2axBoxed: T2axValue {
    public var code: Int
    public var t: T2axTracker
    public var p0: Int
    public var p1: Int
    public var p2: Int
    public init(code: Int) {
        self.code = code
        self.t = T2axTracker(id: code)
        self.p0 = 0
        self.p1 = 0
        self.p2 = 0
    }
    public func t2axCode() -> Int { return code }
}

// T2axAnchor exists only to give T2axWeak a class to hold weakly. It has no
// deinit, so it never moves T2axTracker.gone.
public final class T2axAnchor {
    public init() {}
}

// T2axWeak is the standing refutation of the size threshold: sixteen bytes,
// the same as T2axInline, and boxed anyway, because a weak reference is not
// bitwise takable and a value that cannot be taken bitwise cannot live in the
// container's inline buffer. A generator that sorts by size gets this one
// wrong, silently, and returns the box address as the code.
public struct T2axWeak: T2axValue {
    public var code: Int
    public weak var r: T2axAnchor?
    public init(code: Int) {
        self.code = code
        self.r = nil
    }
    public func t2axCode() -> Int { return code }
}

public func t2axMakeInline(_ code: Int) -> any T2axValue {
    return T2axInline(code: code)
}

public func t2axMakeBoxed(_ code: Int) -> any T2axValue {
    return T2axBoxed(code: code)
}

public func t2axMakeWeak(_ code: Int) -> any T2axValue {
    return T2axWeak(code: code)
}

// t2axCall weights the payload's answer so that a container holding the wrong
// payload is a wrong number rather than the same one.
public func t2axCall(_ v: any T2axValue) -> Int {
    return v.t2axCode() &* 7 &+ 3
}

// t2axMakeCustom and t2axMakeWitnessThree produce the two existentials the
// fixture already refuses at their call sites, so that Go can obtain one and
// hand it back.
public func t2axMakeCustom(_ val: Int) -> any CustomValueProtocol {
    return ConcreteCustomValue(val: val)
}

public func t2axMakeWitnessThree(_ base: Int) -> any SwiftwitnessxThree {
    return SwiftwitnessxImpl(base: base)
}

// The shapes T2a refuses. Each one exists so that its refusal string is
// produced by a real declaration rather than written for a case no input
// reaches.

public protocol T2axClassOnly: AnyObject {
    func t2axClassCode() -> Int
}

public protocol T2axOther {
    func t2axOtherCode() -> Int
}

public protocol T2axAssoc {
    associatedtype Element
    func t2axAssocCode() -> Int
}

public protocol T2axRefined: T2axValue {
    func t2axRefinedCode() -> Int
}

@_marker public protocol T2axMarker {}

@objc public protocol T2axObjC {
    func t2axObjCCode() -> Int
}

public func t2axCallClassOnly(_ v: any T2axClassOnly) -> Int {
    return v.t2axClassCode()
}

public func t2axCallComposition(_ v: any T2axValue & T2axOther) -> Int {
    return v.t2axCode() &+ v.t2axOtherCode()
}

public func t2axCallAssoc(_ v: any T2axAssoc) -> Int {
    return v.t2axAssocCode()
}

public func t2axCallRefined(_ v: any T2axRefined) -> Int {
    return v.t2axRefinedCode()
}

public func t2axCallMarker(_ v: any T2axMarker) -> Int {
    return 1
}

public func t2axCallObjC(_ v: any T2axObjC) -> Int {
    return v.t2axObjCCode()
}

public func t2axCallForeign(_ v: any Swift.Error) -> Int {
    return 1
}

// MARK: T2b -- opaque result types and erasure
//
// An opaque result type and an erasing box are the two ways an API declines to
// name its result. They are different mechanisms and the declarations below
// exist to keep them apart by measurement rather than by assertion.
//
// t2bxOpaqueDirect, t2bxOpaqueIndirect and t2bxOpaqueOwned have signatures that
// are identical apart from their names. Nothing in a signature says which
// concrete type each returns; only the opaque type descriptor does. Their
// underlying types differ in size, in residency and in triviality, so a reader
// that guessed "the module's conformer of the protocol" gets two of the three
// wrong and a reader that guessed a size gets two of the three wrong.

// T2bxWideValue is the wide side of the pair: forty bytes, so the buffer the
// caller allocates from the value witness table is not the eight bytes the
// direct side needs.
public struct T2bxWideValue: CustomValueProtocol {
    public var a: Int
    public var b: Int
    public var c: Int
    public var d: Int
    public var e: Int
    public init(base: Int) {
        self.a = base
        self.b = base &+ 1
        self.c = base &+ 2
        self.d = base &+ 3
        self.e = base &+ 4
    }
    public func getValue() -> Int { return a &+ b &+ c &+ d &+ e &+ 200 }
}

// T2bxOwnedStorage bumps T2axTracker's counter when it dies, so an opaque
// value that is dropped without running its destroy witness is a missing
// deinit rather than a wrong number.
public final class T2bxOwnedStorage {
    public let code: Int
    public init(code: Int) { self.code = code }
    deinit { T2axTracker.gone += 1 }
}

// T2bxOwnedValue is the non-trivial side: eight bytes like the direct side, so
// size does not separate them, and a destroy witness that must actually run.
public struct T2bxOwnedValue: CustomValueProtocol {
    public let storage: T2bxOwnedStorage
    public init(code: Int) { self.storage = T2bxOwnedStorage(code: code) }
    public func getValue() -> Int { return storage.code &+ 300 }
}

@inline(never)
public func t2bxOpaqueDirect(_ n: Int) -> some CustomValueProtocol {
    return ConcreteCustomValue(val: n)
}

@inline(never)
public func t2bxOpaqueIndirect(_ n: Int) -> some CustomValueProtocol {
    return T2bxWideValue(base: n)
}

@inline(never)
public func t2bxOpaqueOwned(_ n: Int) -> some CustomValueProtocol {
    return T2bxOwnedValue(code: n)
}

// t2bxOpaqueCode reads an opaque value back through the protocol, using the
// underlying type's metadata and its witness table -- the two things the
// descriptor and a conformance query supply. It is how the value's behaviour
// is observed without naming its type.
@inline(never)
public func t2bxOpaqueCode<T: CustomValueProtocol>(_ v: T) -> Int {
    return v.getValue()
}

// T2bxOrder carries a static requirement, so a witness table transposition is
// answered from the wrong type with no instance involved and no fault.
public protocol T2bxOrder {
    static var t2bxTag: Int { get }
}

public struct T2bxOrderA: T2bxOrder {
    public var a: Int
    public init(a: Int) { self.a = a }
    public static var t2bxTag: Int { return 3 }
}

public struct T2bxOrderB: T2bxOrder {
    public var a: Int
    public var b: Int
    public var c: Int
    public init(a: Int, b: Int, c: Int) {
        self.a = a
        self.b = b
        self.c = c
    }
    public static var t2bxTag: Int { return 7 }
}

// t2bxOrderCode is the argument-order operand. Its call carries every hidden
// word an opaque call can carry: three formal arguments, two type metadata
// words, two witness tables and an indirect result register. Each operand
// contributes its own decimal field, so no transposition can coincidentally
// agree with the right answer.
//
// With p0=1, p1=2, p2=3, A=T2bxOrderA (eight bytes, tag 3) and B=T2bxOrderB
// (twenty-four bytes, tag 7) the fields are
//
//	  1              p0
//	 20              p1
//	300              p2
//	  8_000          MemoryLayout<A>.size
//	  2_400_000      MemoryLayout<B>.size
//	 30_000_000      A.t2bxTag
//	700_000_000      B.t2bxTag
@inline(never)
public func t2bxOrderCode<A: T2bxOrder, B: T2bxOrder>(_ p0: Int, _ p1: Int, _ p2: Int) -> some CustomValueProtocol {
    let code = p0
        &+ p1 &* 10
        &+ p2 &* 100
        &+ MemoryLayout<A>.size &* 1_000
        &+ MemoryLayout<B>.size &* 100_000
        &+ A.t2bxTag &* 10_000_000
        &+ B.t2bxTag &* 100_000_000
    return ConcreteCustomValue(val: code)
}

// The erasing box. T2bxAnyValue is the shape SwiftUI.AnyView is: a @frozen
// one-word wrapper around a retained class reference, which is why it travels
// directly in a register even out of a resilient module. It is not an opaque
// result and not an existential container, and the erased child's type is
// genuinely gone -- no declaration here returns it and the box carries no
// metadata word to read it out of.
public final class T2bxAnyValueStorage {
    public let code: Int
    public init(code: Int) { self.code = code }
    deinit { T2axTracker.gone += 1 }
}

@frozen public struct T2bxAnyValue {
    public var storage: T2bxAnyValueStorage
    public init<T: CustomValueProtocol>(_ v: T) {
        self.storage = T2bxAnyValueStorage(code: v.getValue())
    }
}

@inline(never)
public func t2bxEraseDirect(_ n: Int) -> T2bxAnyValue {
    return T2bxAnyValue(ConcreteCustomValue(val: n))
}

@inline(never)
public func t2bxEraseWide(_ n: Int) -> T2bxAnyValue {
    return T2bxAnyValue(T2bxWideValue(base: n))
}

// t2bxAnyValueCode observes the erased child's behaviour: the code it left in
// the box. The child's type is not observable, which is the point.
@inline(never)
public func t2bxAnyValueCode(_ b: T2bxAnyValue) -> Int {
    return b.storage.code
}

// The shapes T2b refuses. Each exists so that its refusal is produced by a
// real declaration rather than written for a case no input reaches.

public protocol T2bxAssoc {
    associatedtype Element
    func t2bxAssocCode() -> Int
}

public struct T2bxAssocImpl: T2bxAssoc {
    public typealias Element = Int
    public var code: Int
    public init(code: Int) { self.code = code }
    public func t2bxAssocCode() -> Int { return code }
}

@inline(never)
public func t2bxOpaqueAssoc(_ n: Int) -> some T2bxAssoc {
    return T2bxAssocImpl(code: n)
}

public struct T2bxRefinedImpl: T2axRefined {
    public var code: Int
    public init(code: Int) { self.code = code }
    public func t2axCode() -> Int { return code }
    public func t2axRefinedCode() -> Int { return code &+ 1 }
}

@inline(never)
public func t2bxOpaqueRefined(_ n: Int) -> some T2axRefined {
    return T2bxRefinedImpl(code: n)
}

public final class T2bxClassOnlyImpl: T2axClassOnly {
    public let code: Int
    public init(code: Int) { self.code = code }
    public func t2axClassCode() -> Int { return code }
}

@inline(never)
public func t2bxOpaqueClassOnly(_ n: Int) -> some T2axClassOnly {
    return T2bxClassOnlyImpl(code: n)
}

@inline(never)
public func t2bxOpaquePair(_ n: Int) -> (some CustomValueProtocol, some CustomValueProtocol) {
    return (ConcreteCustomValue(val: n), T2bxWideValue(base: n))
}

// A protocol of another module. The interface prints no declaration for it, so
// nothing here knows what its underlying type would have to satisfy.
@inline(never)
public func t2bxOpaqueForeign(_ n: Int) -> some Swift.Hashable {
    return n
}

@_alwaysEmitIntoClient
public func t2bxOpaqueInlined(_ n: Int) -> some CustomValueProtocol {
    return ConcreteCustomValue(val: n &+ 1)
}

// MARK: - T3 subscripts and key paths
//
// The t3x prefix marks the declarations the key-path and subscript
// measurements own.
//
// A subscript's accessors are not a property's. Where a property's getter ends
// in vg and its setter in vs, a subscript's end in cig and cis, and the two
// argument lists are not a prefix of one another: the getter takes the indices,
// the setter takes the new value FIRST and then the indices. Calling one entry
// as the other therefore returns a plausible integer and, in the setter's case,
// writes one too. Every index below is weighted by a distinct power of ten so
// that a shifted or transposed argument is a recognisable decimal.

public struct T3xIndexed {
    public var base: Int
    public init(base: Int) { self.base = base }

    // Unlabelled, one index.
    public subscript(i: Int) -> Int {
        get { base &+ i &* 10 }
        set { base = newValue &- i &* 10 }
    }

    // Labelled, one index. The label is the only ABI-visible keyed axis: it
    // moves the symbol from yS2icig to 2atS2i_tcig. Array-backed versus
    // dictionary-backed storage is not an ABI distinction and is not one here.
    public subscript(at i: Int) -> Int {
        get { base &+ i &* 1000 }
        set { base = newValue &- i &* 1000 }
    }

    // Two indices, so a transposition between them is observable.
    public subscript(i: Int, j: Int) -> Int {
        get { base &+ i &* 10 &+ j &* 100 }
        set { base = newValue &- i &* 10 &- j &* 100 }
    }
}

// The oracles. Every Go-driven subscript answer is compared against Swift's
// own answer for the same operands, never against a Go-side constant.
public func t3xIndexedGet(_ base: Int, _ i: Int) -> Int {
    return T3xIndexed(base: base)[i]
}

public func t3xIndexedSet(_ base: Int, _ i: Int, _ newValue: Int) -> Int {
    var s = T3xIndexed(base: base)
    s[i] = newValue
    return s.base
}

public func t3xKeyedGet(_ base: Int, _ i: Int) -> Int {
    return T3xIndexed(base: base)[at: i]
}

public func t3xKeyedSet(_ base: Int, _ i: Int, _ newValue: Int) -> Int {
    var s = T3xIndexed(base: base)
    s[at: i] = newValue
    return s.base
}

public func t3xPairGet(_ base: Int, _ i: Int, _ j: Int) -> Int {
    return T3xIndexed(base: base)[i, j]
}

public func t3xPairSet(_ base: Int, _ i: Int, _ j: Int, _ newValue: Int) -> Int {
    var s = T3xIndexed(base: base)
    s[i, j] = newValue
    return s.base
}

// T3xCoroSub's subscript has only coroutine accessors, which is the shape a
// .swiftinterface prints as `{ _read _modify }`. swiftc still exports ordinary
// cig and cis thunks around them, so the symbol table alone does not refuse it;
// the interface is what declares no ordinary accessor to bind.
public struct T3xCoroSub {
    public var storage: Int
    public init(storage: Int) { self.storage = storage }
    public subscript(i: Int) -> Int {
        _read {
            let v = storage &+ i
            yield v
        }
        _modify { yield &storage }
    }
}

public func t3xCoroGet(_ storage: Int, _ i: Int) -> Int {
    return T3xCoroSub(storage: storage)[i]
}

// A read-only subscript exports cig and no cis at all.
public struct T3xReadOnlySub {
    public var base: Int
    public init(base: Int) { self.base = base }
    public subscript(i: Int) -> Int { base &+ i &* 7 }
}

public func t3xReadOnlyGet(_ base: Int, _ i: Int) -> Int {
    return T3xReadOnlySub(base: base)[i]
}

// A non-final class subscript exports only a dispatch thunk, so the direct
// symbol a caller would mangle does not exist.
public class T3xOpenSub {
    public var base: Int
    public init(base: Int) { self.base = base }
    public subscript(i: Int) -> Int {
        get { base &+ i &* 5 }
        set { base = newValue &- i &* 5 }
    }
}

// A generic nominal's subscript mangles its result as a type parameter and
// needs the nominal's metadata to be called at all.
public struct T3xGenSub<T> {
    public var v: T
    public init(v: T) { self.v = v }
    public subscript(i: Int) -> T { v }
}

// A variadic index is one Array parameter, not N words.
public struct T3xVariadicSub {
    public var base: Int
    public init(base: Int) { self.base = base }
    public subscript(xs: Int...) -> Int { base &+ xs.count }
}

// A String index reaches a standard library type whose construction across the
// boundary is unmeasured.
public struct T3xStringSub {
    public var base: Int
    public init(base: Int) { self.base = base }
    public subscript(k: String) -> Int { base &+ k.count }
}

// The key-path calibration oracles. Each is the compiler's own key path for a
// property a Go-built pattern also names, so a Go-built object can be compared
// against the compiler's word for word rather than trusted.
public func t3xKeyPathS1a() -> WritableKeyPath<AccS1, Int> { \AccS1.a }

public func t3xKeyPathS5e() -> WritableKeyPath<AccS5, Int> { \AccS5.e }

public func t3xKeyPathS1Identity() -> WritableKeyPath<AccS1, AccS1> { \AccS1.self }

public func t3xKeyPathTracker() -> WritableKeyPath<NonTrivialValue, DestroyTracker> {
    \NonTrivialValue.tracker
}

// Swift's own answers for a key path applied to each root.
public func t3xApplyS1(_ kp: KeyPath<AccS1, Int>, _ root: AccS1) -> Int { root[keyPath: kp] }

public func t3xApplyS5(_ kp: KeyPath<AccS5, Int>, _ root: AccS5) -> Int { root[keyPath: kp] }

public func t3xWriteS5(_ kp: WritableKeyPath<AccS5, Int>, _ root: AccS5, _ v: Int) -> Int {
    var r = root
    r[keyPath: kp] = v
    return r.e
}

// T3xBox is a class root, so its key path is a ReferenceWritableKeyPath and its
// component is a class-offset one rather than a struct-offset one.
public final class T3xBox {
    public var v: Int
    public init(v: Int) { self.v = v }
}

public func t3xRefWritableKeyPath(_ kp: ReferenceWritableKeyPath<T3xBox, Int>, _ b: T3xBox) -> Int {
    return b[keyPath: kp]
}

// The erased key paths. Neither carries its root or value type in its own type,
// so nothing in the signature says what a caller would have to build.
public func t3xPartialKeyPath(_ kp: PartialKeyPath<AccS1>, _ root: AccS1) -> Int {
    return root[keyPath: kp] as? Int ?? 0
}

public func t3xAnyKeyPath(_ kp: AnyKeyPath) -> Int { return kp.hashValue }

// A key path whose Value is a dependent member. Deriving it needs the
// associated-type walk, which is not built.
public protocol T3xRooted {
    associatedtype Element
}

public func t3xDependentKeyPath<H: T3xRooted>(_ kp: KeyPath<H, H.Element>, _ h: H) -> Int {
    _ = h[keyPath: kp]
    return 0
}

// T3xPacked is the third key-path root, and the one whose stored properties are
// not at the field index times eight: two Bools and an Int lay out at 0, 1 and
// 8. A key path builder that computed the offset from the index instead of
// reading the root's field-offset vector is right about every root whose fields
// are all words and wrong here, silently.
public struct T3xPacked {
    public var lo: Bool
    public var hi: Bool
    public var n: Int
    // The initializer takes Ints rather than Bools so that the generated
    // differential, which samples every receiver initializer with integer
    // literals, can build one. The properties stay Bool: what this type is
    // here for is the byte offset, not the initializer's spelling.
    public init(lo: Int, hi: Int, n: Int) {
        self.lo = lo != 0
        self.hi = hi != 0
        self.n = n
    }
}

public func t3xKeyPathPackedHi() -> WritableKeyPath<T3xPacked, Bool> { \T3xPacked.hi }

public func t3xApplyPacked(_ kp: KeyPath<T3xPacked, Swift.Bool>, _ root: T3xPacked) -> Bool {
    return root[keyPath: kp]
}

// MARK: - B4: inout and throws (swiftinoutx, swifterrorx)
//
// B4 needs four cells and the fixture already had two of them: the trivial
// inout is incrementScalarInout above, and the value-returning throw is
// swifterrorxNative above. The two added here are the ones that were missing.
//
// swiftinoutxReplaceTracker is the NON-TRIVIAL inout. NonTrivialValue holds a
// DestroyTracker class reference, so it carries the IsNonPOD value-witness
// flag and an assignment through the inout address must destroy the old
// tracker. Assigning a whole new value rather than mutating .val is what makes
// the destroy happen: the caller can read DestroyTracker.destroyCount before
// and after and see exactly one. The trivial inout above has nothing to
// destroy, so it cannot witness that at all.
public func swiftinoutxReplaceTracker(_ v: inout NonTrivialValue, val: Int) {
    v = NonTrivialValue(val: val)
}

// swiftinoutxAddTo is a second trivial inout: unlike incrementScalarInout it
// takes a second, ordinary parameter, so the plan has to place an address in
// x0 and a value in x1 rather than one word. A binding that passed the value
// where the address goes still produces a plausible number with one argument.
public func swiftinoutxAddTo(_ val: inout Int, amount: Int) {
    val &+= amount
}

// swifterrorxVoid is the VOID throw. Every other throwing declaration in this
// fixture returns -> Int, so on the success path x0 carries a result and a
// caller that read x0 instead of x21 would still look right. Here there is no
// result at all: threw versus did-not-throw is the entire observable, and it
// lives only in x21.
public func swifterrorxVoid(_ code: Int) throws {
    if code < 0 {
        throw SwifterrorxNativeError(code: code)
    }
}

// swifterrorxVoidCount records how many times swifterrorxVoidCounted ran to
// completion, so a caller can tell "the call did not throw" from "the call did
// not happen".
public private(set) var swifterrorxVoidCount: Int = 0

public func swifterrorxVoidCounted(_ code: Int) throws {
    if code < 0 {
        throw SwifterrorxNativeError(code: code)
    }
    swifterrorxVoidCount &+= 1
}

// swifterrorxBoxed throws a CLASS conforming to Error, so that the error box's
// payload has a deinit and a caller can count destructions. The struct errors
// above have no deinit at all: with them a binding that never released the box
// and a binding that released it once are indistinguishable, and a binding that
// released it twice is indistinguishable from either until the process dies.
//
// Measured contract for an untyped throw: the box arrives at +1 owned by the
// caller and exactly one swift_errorRelease destroys it. Both neighbours are
// observably wrong — zero releases leaves deinitCount at 0 and leaks the
// payload, two releases segfault.
public final class SwifterrorxBoxed: Error, CustomStringConvertible {
    public static var deinitCount: Int = 0
    public let code: Int
    public init(code: Int) { self.code = code }
    deinit { SwifterrorxBoxed.deinitCount &+= 1 }
    public var description: String { "SwifterrorxBoxed(code: \(code))" }
}

public func swifterrorxBoxed(_ code: Int) throws -> Int {
    if code < 0 {
        throw SwifterrorxBoxed(code: code)
    }
    return code &* 2
}

public func swifterrorxBoxedDeinits() -> Int {
    return SwifterrorxBoxed.deinitCount
}

// MARK: - E1x — extension members, qualified subjects and @_originallyDefinedIn
//
// @_originallyDefinedIn does not swap a module string into the extension
// context. It changes the module the extension is mangled in, and the
// extension-context component exists only when that module differs from the
// extended type's own module. Both directions are here, because an
// implementation that always removes the component and one that always
// substitutes it are each right about half of these and silently wrong about
// the other half. Measured symbols are in the comment above each block.

public struct E1xHost {
    public var n: Swift.Int
    public init(n: Swift.Int) { self.n = n }
}

// Same-module extension member, no override:
//   $s12swiftfixture7E1xHostV13e1xSameModuleSiyF
// The member of a same-module extension carries no extension context at all,
// so a binding that emitted one for every extension member would be wrong here
// before any override is involved.
extension E1xHost {
    public func e1xSameModule() -> Swift.Int { return n &* 2 }
}

// The subject written module-qualified, which is how a 27.0 SDK interface
// prints every extension subject. Swift 6.3.3 prints it back as
// "extension swiftfixture.E1xHost" with a dot, not "swiftfixture::E1xHost".
extension swiftfixture.E1xHost {
    public func e1xQualifiedSubject() -> Swift.Int { return n &* 3 }
}

// Two overloads of one base name differing only in a later parameter:
//   $s12swiftfixture7E1xHostV13e1xOverloaded1aS2i_tF
//   $s12swiftfixture7E1xHostV13e1xOverloaded1a1bS2i_SitF
// Resolution by base name alone picks an arbitrary one.
// A third overload takes a parameter with no measured Go lowering as a
// receiver argument, so it is refused while its two siblings bind. It is the
// accounting witness for the set: a member credited to a receiver by base name
// rather than by signature reports this one accepted and emits nothing for it,
// and every overload set in the SDK is a place that can happen.
//   $s12swiftfixture7E1xHostV13e1xOverloaded1a1sS2i_SStF
extension E1xHost {
    public func e1xOverloaded(a: Swift.Int) -> Swift.Int { return n &+ a }
    public func e1xOverloaded(a: Swift.Int, b: Swift.Int) -> Swift.Int { return n &+ a &+ b }
    public func e1xOverloaded(a: Swift.Int, s: Swift.String) -> Swift.Int { return n &+ a &+ s.count }
}

// Override on an extension of a LOCAL type. The extended type stays in
// swiftfixture and the extension moves to E1xMoved, so the two differ and the
// extension context is present, holding the override's module:
//   $s12swiftfixture7E1xHostV0B5MovedE03e1xD6MemberSiyF   -> resolves
//   $s12swiftfixture7E1xHostV14e1xMovedMemberSiyF         -> 0x0
// Attribute run is two lines, not five.
@available(macOS 15.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
extension E1xHost {
    public func e1xMovedMember() -> Swift.Int { return n &+ 1 }
}

// Override on an extension of a FOREIGN type, retargeted to that type's own
// module. This is the CoreAI shape: the extension's module becomes the
// extended type's module, so the extension context disappears entirely and the
// member mangles as if it were declared inline in Foundation.
//   $s10Foundation4UUIDV12swiftfixtureE15e1xForeignPlainSiyF -> resolves
//   $s10Foundation4UUIDV15e1xForeignMovedSiyF                -> resolves
//   $s10Foundation4UUIDV10FoundationE15e1xForeignMovedSiyF   -> 0x0
extension Foundation.UUID {
    public func e1xForeignPlain() -> Swift.Int { return 1 }
}

@available(macOS 15.0, *)
@_originallyDefinedIn(module: "Foundation", macOS 15.0)
extension Foundation.UUID {
    public func e1xForeignMoved() -> Swift.Int { return 2 }
}

// Override on a NON-extension subject. A public struct is the modal case in
// the 27.0 SDK: of 2160 override blocks, ~944 are not extensions. The struct's
// metadata, initializer and every member move to E1xMoved:
//   $s8E1xMoved0aB6StructVN
//   $s8E1xMoved0aB6StructV1vACSi_tcfC
//   $s8E1xMoved0aB6StructV03e1xB5TwiceSiyF
//   $s12swiftfixture14E1xMovedStructV13e1xMovedTwiceSiyF -> 0x0
// Attribute run is four lines, not five.
@available(macOS 15.0, iOS 18.0, tvOS 18.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
@_originallyDefinedIn(module: "E1xMoved", iOS 18.0)
@_originallyDefinedIn(module: "E1xMoved", tvOS 18.0)
public struct E1xMovedStruct {
    public var v: Swift.Int
    public init(v: Swift.Int) { self.v = v }
    public func e1xMovedTwice() -> Swift.Int { return v &* 2 }
}

// Override on a top-level function, the simplest non-extension subject:
//   $s8E1xMoved03e1xB4FreeyS2iF                -> resolves
//   $s12swiftfixture12e1xMovedFreeyS2iF        -> 0x0
@available(macOS 15.0, *)
@_originallyDefinedIn(module: "E1xMoved", macOS 15.0)
public func e1xMovedFree(_ x: Swift.Int) -> Swift.Int { return x &+ 3 }

// MARK: - D1 dispatch closure (swiftdispatch)
//
// The Swiftwitnessy family already measures a witness call's nullary, argument,
// mutating, throwing and stack-spill shapes against a struct conformer. What it
// does not contain is: an inout parameter in a requirement, a parameter whose
// type is the protocol's own associated type, a static requirement whose self
// is type metadata, a requirement whose witness reads the Self metadata and the
// Self witness table it was handed, and a class conformer — whose self on the
// witness path is the address of the reference rather than the reference. Nor
// does it contain a matched pair of a final-class method, whose direct symbol
// is exported, and a non-final one, whose direct symbol is local and whose only
// exported entry is the dispatch thunk.
//
// Every argument is weighted by a distinct power of ten and every result offset
// by a distinct constant, so a misplaced register or a neighbouring witness
// slot is a wrong number rather than a plausible one.

public enum D1xError: Error {
    case refused(Int)
}

public protocol D1xInputs {
    associatedtype Element

    // The inout requirement. B4 measured inout on a direct call; nothing
    // measured it through a witness, where the address travels in an ordinary
    // argument register that the trailing metadata and witness table follow.
    mutating func exchange(_ a: inout Int) -> Int

    // The associated-type input. No requirement anywhere else in this file
    // mentions its protocol's associated type in a parameter or a result, so
    // nothing else forces the callee to reach for the associated type's layout.
    func fromElement(_ e: Element) -> Int

    // The static requirement: self is type metadata, not a value.
    static func origin() -> Int

    // Throwing, so the error register is measured on the witness path for this
    // protocol too rather than borrowed from Swiftwitnessy's.
    func fallible(_ a: Int) throws -> Int

    // chained has no witness of its own in either conformer; it is satisfied by
    // the default implementation below, whose body reads the Self metadata and
    // the Self witness table it was handed. It is the one requirement here that
    // can tell those two trailing words apart.
    func chained(_ a: Int) -> Int
}

extension D1xInputs {
    public func chained(_ a: Int) -> Int { Self.origin() &+ a &* 100000 }
}

// D1xStructImpl is the resilient-struct conformer: self on the witness path is
// the address of the struct.
public struct D1xStructImpl: D1xInputs {
    public typealias Element = Int
    public var base: Int
    public init(base: Int) { self.base = base }

    public mutating func exchange(_ a: inout Int) -> Int {
        let old = a
        a = a &+ base &* 10
        return old &* 3 &+ base
    }
    public func fromElement(_ e: Int) -> Int { base &+ e &* 9 }
    public static func origin() -> Int { 7770 }
    public func fallible(_ a: Int) throws -> Int {
        if a < 0 { throw D1xError.refused(a) }
        return base &+ a &* 5
    }
}

extension D1xStructImpl {
    // The Swift oracles. They are static methods rather than top-level
    // functions so that swiftgen, which binds every top-level Int-shaped
    // function it sees, does not pick them up and so that the numbers a Go
    // dispatch produces are compared against Swift's own dispatch rather than
    // against a Go-side constant.
    public static func oracleExchange(_ base: Int, _ a: Int) -> (Int, Int) {
        var v = D1xStructImpl(base: base)
        var arg = a
        let r = v.exchange(&arg)
        return (r, arg)
    }
    public static func oracleFromElement(_ base: Int, _ e: Int) -> Int {
        D1xStructImpl(base: base).fromElement(e)
    }
    public static func oracleChained(_ base: Int, _ a: Int) -> Int {
        D1xStructImpl(base: base).chained(a)
    }
    public static func oracleFallible(_ base: Int, _ a: Int) -> Int {
        (try? D1xStructImpl(base: base).fallible(a)) ?? -1
    }
}

// D1xClassImpl is the class conformer of the same, unconstrained protocol.
// Measured: the witness thunk for a class conformer of a protocol that is not
// AnyObject-constrained begins with an extra load, because self arrives as the
// address of the class reference rather than as the reference. A generator
// tested only against D1xStructImpl cannot see that indirection.
public final class D1xClassImpl: D1xInputs {
    public typealias Element = Int
    public var base: Int
    public init(base: Int) { self.base = base }

    public func exchange(_ a: inout Int) -> Int {
        let old = a
        a = a &+ base &* 10
        return old &* 3 &+ base &+ 1
    }
    public func fromElement(_ e: Int) -> Int { base &+ e &* 9 &+ 1 }
    public static func origin() -> Int { 8880 }
    public func fallible(_ a: Int) throws -> Int {
        if a < 0 { throw D1xError.refused(a) }
        return base &+ a &* 5 &+ 1
    }
}

extension D1xClassImpl {
    public static func oracleFromElement(_ base: Int, _ e: Int) -> Int {
        D1xClassImpl(base: base).fromElement(e)
    }
    public static func oracleChained(_ base: Int, _ a: Int) -> Int {
        D1xClassImpl(base: base).chained(a)
    }
}

// D1xFinalBox is the direct route: a final class, so its method exports its own
// direct symbol globally and no dispatch thunk exists for it.
public final class D1xFinalBox {
    public var seed: Int
    public init(seed: Int) { self.seed = seed }
    public func code(_ a: Int) -> Int { seed &+ a &* 100 }
    // A static method of a final class: the direct symbol exists and self is
    // not read at all, which is what distinguishes it from an overridable
    // class func.
    public static func stamp(_ a: Int) -> Int { a &* 11 &+ 4 }
}

// D1xThunkBase and D1xThunkSub are the pair the direct route answers wrongly
// for. Under library evolution the compiler emits a dispatch thunk for every
// non-final class method whether or not the class is declared open and whether
// or not an override exists, and the direct body is a local symbol. Calling
// that local symbol on a D1xThunkSub returns D1xThunkBase's answer, with no
// fault and no diagnostic.
public class D1xThunkBase {
    public var seed: Int
    public init(seed: Int) { self.seed = seed }
    public func code(_ a: Int) -> Int { seed &+ a &* 100 }
    // An overridable class func: self is type metadata in the same register an
    // instance method takes the receiver in, and the metatype selects the
    // override.
    public class func make(_ a: Int) -> Int { a &+ 2000 }
}

public class D1xThunkSub: D1xThunkBase {
    public override func code(_ a: Int) -> Int { seed &+ a &* 100 &+ 100000 }
    public override class func make(_ a: Int) -> Int { a &+ 8000 }
}

extension D1xThunkBase {
    public static func oracleCode(_ seed: Int, _ a: Int) -> Int {
        D1xThunkBase(seed: seed).code(a)
    }
    public static func oracleSubCode(_ seed: Int, _ a: Int) -> Int {
        D1xThunkSub(seed: seed).code(a)
    }
    public static func oracleMake(_ a: Int) -> Int {
        D1xThunkBase.make(a)
    }
    public static func oracleSubMake(_ a: Int) -> Int {
        D1xThunkSub.make(a)
    }
}

extension D1xFinalBox {
    public static func oracleCode(_ seed: Int, _ a: Int) -> Int {
        D1xFinalBox(seed: seed).code(a)
    }
}

// MARK: - A1x — async completion
//
// The a1x prefix marks roadmap A1's slice. Every declaration is a top-level,
// non-isolated async function: nothing here is an actor member, nothing is
// @MainActor, and nothing is a class or protocol requirement, because the
// dispatch-thunk async function pointer (TjTu) carries a different frame size
// from the direct one and no measurement in this slice covers it.
//
// The set is chosen so that each of the five shapes the slice claims has one
// declaration that can show the mistake, and so that the two halves of the
// suspension question are both present. Measured on DEV, arm64, Swift 6.3.3:
// whether an async callee tail-calls swift_task_switch at entry, and so needs
// a live AsyncTask, is a property of its BODY and is invisible in its
// declaration. a1xWrap is written with the wrapping operator and takes the
// no-task path; a1xYield genuinely suspends. A binding correct for one and
// not the other would pass a suite containing only the other.

// a1xWrap is the async callee that CANNOT suspend: a call-free body written
// with &+, which the compiler lowers to a single funclet with a two-word
// frame and no runtime call at all. It is the async ABI with nothing else in
// the way, so a wrong context register faults here and nowhere earlier.
public func a1xWrap(_ x: Int) async -> Int {
    return x &+ 1
}

// a1xYield genuinely suspends: Task.yield enqueues the continuation on the
// global executor and returns, so the completion arrives on a thread the
// caller did not create. The weight makes a dropped or duplicated resume a
// wrong number rather than the same one.
public func a1xYield(_ x: Int) async -> Int {
    await Task.yield()
    return x &* 3 &+ 1
}

// a1xVoidCount records how many times a1xVoid ran to completion. With no
// result register to read, ran-or-did-not-run is a1xVoid's entire observable,
// exactly as swifterrorxVoidCount is for B4's void throw.
public private(set) var a1xVoidCount: Int = 0

public func a1xVoid(_ x: Int) async {
    await Task.yield()
    a1xVoidCount &+= x
}

public func a1xReadVoidCount() -> Int {
    return a1xVoidCount
}

// A1xBoxed is the thrown error with a deinit, for the reason SwifterrorxBoxed
// is: a leaked error box and a released one print the same string, and only a
// counter tells them apart. The async throw is a separate register from the
// synchronous one — x20, not x21 — so B4's counter cannot stand in for this.
public final class A1xBoxed: Error, CustomStringConvertible {
    public static var deinitCount: Int = 0
    public let code: Int
    public init(code: Int) { self.code = code }
    deinit { A1xBoxed.deinitCount &+= 1 }
    public var description: String { "A1xBoxed(code: \(code))" }
}

// a1xThrows suspends and then throws, so the error travels out of a resume
// funclet rather than out of the entry. On the thrown path x0 is meaningless:
// measured, it held a text-segment address at -O and 1 at -Onone for the same
// declaration, so a binding that reported x0 as the answer would print a
// plausible integer.
public func a1xThrows(_ x: Int) async throws -> Int {
    await Task.yield()
    if x < 0 {
        throw A1xBoxed(code: x)
    }
    return x &* 5 &+ 1
}

public func a1xBoxedDeinits() -> Int {
    return A1xBoxed.deinitCount
}

// a1xCancelPoll is the cooperative-cancellation case. It suspends once and
// then asks, so a cancellation delivered before the task is enqueued is
// observed after the resume and answered with a value the caller can check.
// Cancellation never severs the completion: the call still completes, with a
// different answer.
public func a1xCancelPoll(_ x: Int) async -> Int {
    await Task.yield()
    if Task.isCancelled {
        return -1
    }
    return x &+ 2
}

// a1xCurrentThread is INTERNAL, not public. A public declaration returning a
// raw thread identity would be bound and then compared against Swift's own
// answer in a different process, where the number is necessarily different;
// the two questions below are asked instead, and both answer the same in any
// fresh process, so the differential compares them without a special case.
func a1xCurrentThread() -> Int {
    var tid: UInt64 = 0
    pthread_threadid_np(nil, &tid)
    return Int(tid)
}

// a1xLastBodyThread is the thread a1xYieldThread's body ran on AFTER its
// suspension. The resume funclet is tail-branched to by the body on the body's
// own thread, so this is also the thread the completion is delivered on. It is
// zero until a1xYieldThread has run, which is what tells "the body ran
// somewhere else" from "the body did not run".
public private(set) var a1xLastBodyThread: Int = 0

public func a1xYieldThread(_ x: Int) async -> Int {
    await Task.yield()
    a1xLastBodyThread = a1xCurrentThread()
    return x &+ 1
}

public func a1xReadLastBodyThread() -> Int {
    return a1xLastBodyThread
}

// a1xBodyRanOnThisThread answers, from Swift, whether the thread the caller is
// on right now is the thread a1xYieldThread's resumed body ran on. Asking
// Swift is what makes it a measurement rather than a comparison of two numbers
// Go produced.
public func a1xBodyRanOnThisThread() -> Bool {
    return a1xLastBodyThread != 0 && a1xLastBodyThread == a1xCurrentThread()
}

// MARK: - F2x — the async indirect result, the specialize shape, and a
// receiver held across a suspension
//
// The f2x prefix marks roadmap F2's slice. A1 landed an async call whose
// every value is one integer word. F2 is the shapes A1 refused BY NAME and
// which the two CoreAI routes need:
//
//     AIModel.init(contentsOf:options:) async throws
//     AIModel.specialize(contentsOf:options:cache:cachePolicy:) async throws
//         -> AIModel
//
// Both are `async throws` returning a RESILIENT STRUCT, and specialize is a
// STATIC member of an extension. Measured on DEV, arm64, Swift 6.3.3: the
// async indirect result arrives in x0 as a LEADING argument, so every formal
// parameter shifts up one register, and on the thrown path the callee writes
// nothing at all into the result area — a binding that reads it before
// checking x20 reports a plausible value with no diagnostic.
//
// The fixture is built with -enable-library-evolution, so every struct below
// is resilient: its size is not part of its ABI and a caller that does not
// read the value witness table cannot allocate the buffer the callee writes
// through. That is what makes these declarations measure the mechanism rather
// than a constant the compiler folded.

// F2xPoint is the resilient struct an async callee returns indirectly. It has
// an initializer and one computed property, so a binding can construct one and
// read it back; the property is what a differential row compares, because a
// resilient struct has no layout Go is entitled to decode.
public struct F2xPoint {
    public var x: Int
    public var y: Int
    public init(x: Int, y: Int) {
        self.x = x
        self.y = y
    }
    public var code: Int { x &* 1000 &+ y }
}

// f2xPoint returns indirectly and cannot suspend, so it is the async indirect
// result with nothing else in the way: a caller that put the buffer in x8, the
// way the synchronous path does, hands the callee its first Int argument as
// the result address.
public func f2xPoint(_ x: Int, _ y: Int) async -> F2xPoint {
    return F2xPoint(x: x, y: y)
}

// f2xPointYield writes the same buffer across a real suspension. The buffer is
// the CALLER's, allocated before the task ran and written after it resumed on
// another thread, so this is the declaration that says whether it survives.
public func f2xPointYield(_ x: Int, _ y: Int) async -> F2xPoint {
    await Task.yield()
    return F2xPoint(x: x &+ 1, y: y &+ 1)
}

// f2xPointThrows composes the two shapes the CoreAI routes compose. On the
// thrown path the callee writes NOTHING into the result area: measured over
// 0xAA poison, all sixteen bytes come back unchanged, and over a plausible
// pre-filled value a binding that reads the buffer before x20 reports that
// value confidently. It suspends first, so the error travels out of a resume
// funclet rather than out of the entry.
public func f2xPointThrows(_ x: Int, _ y: Int) async throws -> F2xPoint {
    await Task.yield()
    if x < 0 {
        throw A1xBoxed(code: x)
    }
    return F2xPoint(x: x &* 2, y: y &* 2)
}

// f2xPointOpt is the Optional of a resilient struct. It is declared here and
// bound by nothing: the tag byte of Optional<F2xPoint> lives PAST the payload
// because the payload has no extra inhabitants, while Optional of a class
// reference spends the null pointer, so the same all-zero bytes read .some for
// one and .none for the other. That opposite-polarity trap is measured and the
// decode is not landed, so the generator refuses this by name rather than
// guessing a rule that serves one shape and fabricates a value for the other.
public func f2xPointOpt(_ x: Int, _ nilIt: Int) async -> F2xPoint? {
    await Task.yield()
    if nilIt != 0 {
        return nil
    }
    return F2xPoint(x: x, y: x &+ 1)
}

// F2xModel and its extension are specialize's shape: a static async throws
// member of an extension of a resilient struct, returning that struct. The
// mangling adds one character over the instance form — a trailing Z after the
// F — and swiftmangle produced the Z-less symbol with a nil error until this
// slice, which demangles as a well-formed INSTANCE method that does not exist.
public struct F2xModel {
    public var code: Int
    public init(code: Int) {
        self.code = code
    }
    public var value: Int { code }
}

extension F2xModel {
    public static func specialize(seed: Int, scale: Int) async throws -> F2xModel {
        await Task.yield()
        if seed < 0 {
            throw A1xBoxed(code: seed)
        }
        return F2xModel(code: seed &* scale)
    }
}

// f2xDefaults has a defaulted argument. Measured: the default-argument
// generator "...fA0_" is a LOCAL symbol of the declaring library and dlsym
// does not resolve it, at -O and at -Onone and under library evolution, so
// there is nothing in a shipped framework for a binding to call. The value
// crosses the module boundary as a literal printed in the .swiftinterface and
// swiftc re-emits a generator into every calling image. swiftgo does neither:
// it requires every argument explicitly, and the number below is distinctive
// so that a binding which omitted it answers something no correct call can.
public func f2xDefaults(_ a: Int, b: Int = 424242) async -> Int {
    await Task.yield()
    return a &* 1000000 &+ b
}

// F2xBox is the receiver held across a suspension: a final class with a deinit
// that counts. Measured: NOBODY on the async call path retains the receiver —
// the defining module imports no swift_retain at all — so the caller's single
// reference is the entire lifetime guarantee, and it must span the whole call
// and not merely the enqueue. A binding that released at the suspension is a
// use-after-free, and it presents as a segfault in some runs and as a wrong
// answer read out of reused memory in others, which is why the gate keys on
// the deinit count and not on the crash.
public final class F2xBox {
    public static var deinitCount: Int = 0
    public static var entered: Int = 0
    // gate is OPEN by default, so a call that asks to be held but arrives
    // without anyone having closed it proceeds rather than waiting out the
    // spin below. A test suite whose runtime depends on a handshake nobody
    // performed is a suite that hangs rather than fails.
    private static var gate: Int = 1
    private let v: Int
    public init(v: Int) { self.v = v }
    deinit { F2xBox.deinitCount &+= 1 }
    public var value: Int { v }

    // step suspends once and reads self afterwards. The read is what a dead
    // receiver corrupts.
    public func step(_ x: Int) async -> Int {
        F2xBox.entered &+= 1
        await Task.yield()
        return v &* 10 &+ x
    }

    // hold is the argument that asks to be held. Only a call that
    // passes it waits on the handshake, and that is not decoration: this
    // member is bound like any other, so the generated differential calls it
    // six times before the ownership gate ever runs. A member whose every
    // call waited on a shared flag would make those six rows wait too --
    // measured, four minutes of one test run -- and a suite that slow is a
    // suite nobody runs.
    public static let hold = -999

    // stepGated is step with a handshake instead of a duration. A caller that
    // wants to hold the call open closes the gate and passes F2xBox.hold; every
    // other caller proceeds at once. The waiting is bounded, and the timeout
    // path returns WITHOUT touching self: a probe that faulted on its way out
    // would replace the assertion this exists to make.
    public func stepGated(_ x: Int) async -> Int {
        if x != F2xBox.hold {
            await Task.yield()
            return v &* 100 &+ x
        }
        F2xBox.entered &+= 1
        var spins = 0
        while F2xBox.gate == 0 && spins < 20000 {
            spins &+= 1
            try? await Task.sleep(nanoseconds: 1_000_000)
        }
        if F2xBox.gate == 0 {
            return -1
        }
        return v &* 100 &+ x
    }
}

// f2xBoxOpenGate lets a held call proceed; f2xBoxCloseGate is what holds the
// next one. Neither is a timer: the caller decides the order.
//
// Each returns the value it set rather than Void, because a Void call is
// refused by this generator — its only evidence would be that it did not
// crash — and a gate that cannot be operated from Go could not drive the
// ownership case at all.
public func f2xBoxOpenGate() -> Int { F2xBoxGate.open(); return 1 }
public func f2xBoxCloseGate() -> Int { F2xBoxGate.close(); return 0 }
public func f2xBoxEntered() -> Int { return F2xBox.entered }
public func f2xBoxResetEntered() -> Int { F2xBox.entered = 0; return 0 }
public func f2xBoxDeinits() -> Int { return F2xBox.deinitCount }

// F2xBoxGate reaches F2xBox's private gate. It is a separate enum only so the
// gate itself stays private to the class that waits on it.
public enum F2xBoxGate {
    public static func open() { F2xBox.setGate(1) }
    public static func close() { F2xBox.setGate(0) }
}

extension F2xBox {
    fileprivate static func setGate(_ v: Int) { F2xBox.gate = v }
}

// f2xBoxStepBySwift is Swift's own awaited answer for F2xBox.step, delivered
// synchronously so that a Go gate can compare against it. Swift creates the
// receiver, awaits the member itself, and returns what it got; the Go side
// arrives at the same number through a task it created, a frame it allocated
// from the callee's own async function pointer, a receiver it put in x20 and a
// resume funclet it wrote.
public func f2xBoxStepBySwift(_ v: Int, _ x: Int) -> Int {
    let sem = DispatchSemaphore(value: 0)
    var out = 0
    Task {
        let box = F2xBox(v: v)
        out = await box.step(x)
        sem.signal()
    }
    sem.wait()
    return out
}

// MARK: D2b — a labeled @objc method
//
// D2bxObjCBox carries the declaration D2b-1 selects. It is appended at the end
// of this file on purpose: the ledger's index order follows the file, so an
// append adds entries without moving any that exist.
//
// The argument label is what makes the measurement possible. Swift folds the
// first argument label into the base name of the inferred selector, so this
// method's selector is d2bxAddTo:by: and not d2bxAdd:by:. ObjCBox.objcPing
// cannot serve here: its first parameter is unlabeled, so the fold is the
// identity and a selector a generator derived is indistinguishable from one it
// echoed out of the source name.
//
// The class is deliberately NOT final, matching ObjCBox. A final class would
// side-step the non-final class method refusal rather than arbitrate it, and
// arbitrating it is the point: the Objective-C entry is reached by selector
// through the class's method list, which does not care whether the Swift
// dispatch thunk is the only exported entry.
public class D2bxObjCBox: NSObject {
    @objc public func d2bxAdd(to x: Int, by y: Int) -> Int { return x &+ y }
    override public init() { super.init() }
}

// MARK: B3f — the indirect enum
//
// The b3fx prefix marks the fifth over-release shape B3's row names. It is
// appended for the reason D2b is: the ledger's index order follows the file,
// so an append adds entries without moving any that exist.
//
// B3's four measured shapes -- String, Array, Dictionary and Set -- all box
// through the standard library's own storage, and the box is a detail of a
// type this repository binds by hand. B3fList is the first whose box the enum
// layout itself owns: `indirect` means the payload does not live inline in the
// value, it lives in a heap box the value holds one refcounted pointer to. So
// a B3fList is one word, destroying it releases that box, and destroying it
// twice releases the box twice. Until this declaration existed the shape had
// no referent in the fixture and the row recorded a fixture gap.
//
// The recursion is not decoration. `indirect` exists because a case cannot
// contain its own type inline, so a recursive payload is the shape that forces
// the box rather than merely permitting it: a compiler free to flatten this
// would have to give the type infinite size.
//
// @frozen so the layout is the caller's to name. It does not make the payload
// inline -- nothing can -- it only fixes the case list, which is what lets a
// gate say one word and mean it.
@frozen
public indirect enum B3fList {
    case end
    case node(Int, B3fList)
}

// b3fxMakeList builds a chain of n nodes, so the value returned owns a box
// that owns a box, n deep. One node would prove the box exists; a chain proves
// the release is recursive, which is what makes a second release fault rather
// than merely leak.
@inline(never)
public func b3fxMakeList(_ n: Int) -> B3fList {
    var out = B3fList.end
    var i = 0
    while i < n {
        out = .node(i, out)
        i &+= 1
    }
    return out
}

// b3fxSum walks the chain. It is the reader that proves a value handed back
// across the binding still holds its payload, as distinct from being a
// well-formed word that points at nothing.
@inline(never)
public func b3fxSum(_ l: B3fList) -> Int {
    var total = 0
    var cur = l
    while case .node(let v, let next) = cur {
        total &+= v
        cur = next
    }
    return total
}

// b3fxDepth is the same walk counting nodes rather than summing them, so a
// gate can state the chain's length without depending on the values in it.
@inline(never)
public func b3fxDepth(_ l: B3fList) -> Int {
    var n = 0
    var cur = l
    while case .node(_, let next) = cur {
        n &+= 1
        cur = next
    }
    return n
}

// MARK: - A2x — actors and the main actor.
//
// The a2x prefix marks roadmap A2's slice. Two isolations are exercised and
// they are not the same mechanism: an ACTOR instance, whose executor is
// created with the instance and whose methods are reached through a dispatch
// thunk, and the MAIN ACTOR, whose executor is libdispatch's main queue and
// whose methods are ordinary top-level functions.
//
// Every counter below is a module-scope var mutated from inside isolated
// bodies and read from Go with an ordinary synchronous call. That is
// deliberate: an isolated body that returned its own view of the world could
// not report an overlap, because an overlap is a statement about two bodies.
// The reads are unsynchronised on purpose too — if the isolation this slice
// claims did not hold, these counters are exactly where the race would show.

// a2xInside is how many actor bodies are between their entry and their first
// suspension right now. a2xOverlaps counts every time that exceeded one, which
// is the observation an actor is supposed to make impossible.
public private(set) var a2xInside: Int = 0
public private(set) var a2xOverlaps: Int = 0

// a2xSuspended is how many actor bodies are parked at a suspension point.
// a2xReenters counts every entry that happened while at least one was, which
// is the observation an actor is supposed to make POSSIBLE: Swift actors are
// reentrant, and a binding that serialised across suspensions would be more
// exclusive than Swift and would deadlock a body that awaited its own actor.
public private(set) var a2xSuspended: Int = 0
public private(set) var a2xReenters: Int = 0

// a2xCompleted counts bodies that ran to their return, so a gate can tell
// "no overlap" from "nothing ran".
public private(set) var a2xCompleted: Int = 0

// a2xOrderLog is an order-sensitive fold of the arguments in the order the
// actor ran them. Two different serial orders give two different numbers. It
// is NOT compared against a fixed value: Swift does not define the order in
// which independently enqueued jobs run, so a gate that pinned one number
// would be asserting something Swift does not promise. It exists so that
// "some serial order happened" is a number and not a phrase.
public private(set) var a2xOrderLog: Int = 0

// a2xMainRuns and a2xOffMainRuns count main-actor bodies by the thread they
// ran on. Asking Swift, on Swift's own side of the call, is what makes this a
// measurement: a Go-side answer would be about the goroutine that waited, not
// about the thread the body ran on.
public private(set) var a2xMainRuns: Int = 0
public private(set) var a2xOffMainRuns: Int = 0

// a2xMainResumedOnMain and a2xMainResumedOffMain are the same question asked
// AFTER a suspension. The main actor must still be the main thread on resume;
// a body that started on the main thread and finished somewhere else would
// pass a gate that only looked at entry.
public private(set) var a2xMainResumedOnMain: Int = 0
public private(set) var a2xMainResumedOffMain: Int = 0

func a2xOnMainThread() -> Bool {
    return pthread_main_np() != 0
}

public func a2xReset() {
    a2xInside = 0
    a2xOverlaps = 0
    a2xSuspended = 0
    a2xReenters = 0
    a2xCompleted = 0
    a2xOrderLog = 0
    a2xMainRuns = 0
    a2xOffMainRuns = 0
    a2xMainResumedOnMain = 0
    a2xMainResumedOffMain = 0
}

public func a2xReadOverlaps() -> Int { return a2xOverlaps }
public func a2xReadReenters() -> Int { return a2xReenters }
public func a2xReadCompleted() -> Int { return a2xCompleted }
public func a2xReadOrderLog() -> Int { return a2xOrderLog }
public func a2xReadMainRuns() -> Int { return a2xMainRuns }
public func a2xReadOffMainRuns() -> Int { return a2xOffMainRuns }
public func a2xReadMainResumedOnMain() -> Int { return a2xMainResumedOnMain }
public func a2xReadMainResumedOffMain() -> Int { return a2xMainResumedOffMain }

// a2xSpin is work with a data dependency the optimiser cannot delete, so that
// two bodies that really did run at the same time have time to observe each
// other. Without it a non-exclusive execution could still interleave so
// briefly that a2xOverlaps stayed zero, and the gate would pass by being fast
// rather than by being exclusive.
@inline(never)
func a2xSpin(_ n: Int) -> Int {
    var acc = 1
    var i = 0
    while i < n {
        acc = (acc &* 1103515245 &+ 12345) & 0x3fffffff
        i &+= 1
    }
    return acc
}

public actor A2xActor {
    public init() {}

    // step does not suspend. From entry to return it is one uninterrupted
    // run, so two of these overlapping is a failure of isolation and nothing
    // else.
    public func step(_ x: Int) async -> Int {
        a2xInside &+= 1
        if a2xInside > 1 { a2xOverlaps &+= 1 }
        if a2xSuspended > 0 { a2xReenters &+= 1 }
        let junk = a2xSpin(40_000)
        a2xOrderLog = a2xOrderLog &* 131 &+ x &+ (junk & 0)
        a2xInside &-= 1
        a2xCompleted &+= 1
        return x &+ 1
    }

    // stepYield suspends in the middle. Its two halves must each be exclusive
    // and another call must be able to enter between them.
    public func stepYield(_ x: Int) async -> Int {
        a2xInside &+= 1
        if a2xInside > 1 { a2xOverlaps &+= 1 }
        if a2xSuspended > 0 { a2xReenters &+= 1 }
        _ = a2xSpin(20_000)
        a2xInside &-= 1
        a2xSuspended &+= 1
        await Task.yield()
        a2xSuspended &-= 1
        a2xInside &+= 1
        if a2xInside > 1 { a2xOverlaps &+= 1 }
        _ = a2xSpin(20_000)
        a2xOrderLog = a2xOrderLog &* 131 &+ x
        a2xInside &-= 1
        a2xCompleted &+= 1
        return x &+ 1
    }

    // stepCancelPoll reports whether the task was cancelled before it ran.
    // A1 established that only a cancellation delivered BEFORE the enqueue is
    // deterministic, and this slice does not widen that.
    public func stepCancelPoll(_ x: Int) async -> Int {
        if Task.isCancelled {
            return -1
        }
        await Task.yield()
        return x &+ 2
    }
}

// a2xActorNew hands Go a reference to an actor instance without Go knowing
// anything about actor allocation. The reference is returned at +1 and the
// caller owes a release.
public func a2xActorNew() -> A2xActor {
    return A2xActor()
}

// a2xMainStep is the main-actor call that does not suspend.
@MainActor
public func a2xMainStep(_ x: Int) async -> Int {
    if a2xOnMainThread() {
        a2xMainRuns &+= 1
    } else {
        a2xOffMainRuns &+= 1
    }
    return x &+ 1
}

// a2xMainYield suspends and asks the thread question again after the
// suspension, which is where a hop that happened once and was then lost would
// show.
@MainActor
public func a2xMainYield(_ x: Int) async -> Int {
    if a2xOnMainThread() {
        a2xMainRuns &+= 1
    } else {
        a2xOffMainRuns &+= 1
    }
    await Task.yield()
    if a2xOnMainThread() {
        a2xMainResumedOnMain &+= 1
    } else {
        a2xMainResumedOffMain &+= 1
    }
    return x &+ 1
}

// a2xMainCancelPoll is the main-actor cancellation case.
@MainActor
public func a2xMainCancelPoll(_ x: Int) async -> Int {
    if Task.isCancelled {
        return -1
    }
    await Task.yield()
    return x &+ 2
}

// a2xVerifyActor and a2xVerifyMain are the SWIFT side of the differential.
// Each runs the same load Go drives, from Swift, with Swift's own await, and
// reports the same counters. What is compared is the PROPERTY — no overlap,
// reentry admitted, every call completed — and not a particular interleaving,
// because Swift does not define the order in which independently enqueued
// jobs run and a gate that pinned one would be asserting a promise nobody
// made.
public func a2xVerifyActor(_ n: Int) async -> String {
    a2xReset()
    let a = A2xActor()
    await withTaskGroup(of: Int.self) { group in
        for i in 0..<n {
            group.addTask { await a.stepYield(i) }
        }
        for await _ in group {}
    }
    return "overlaps:\(a2xOverlaps) completed:\(a2xCompleted) reentryPossible:\(a2xReenters > 0)"
}

public func a2xVerifyMain(_ n: Int) async -> String {
    a2xReset()
    await withTaskGroup(of: Int.self) { group in
        for i in 0..<n {
            group.addTask { await a2xMainYield(i) }
        }
        for await _ in group {}
    }
    return "onMain:\(a2xMainRuns == n) offMain:\(a2xOffMainRuns) resumedOnMain:\(a2xMainResumedOnMain == n) resumedOffMain:\(a2xMainResumedOffMain)"
}

// a2xUnisolatedStep is A2xActor.step's body with the isolation removed and
// nothing else changed. It is the negative control for the overlap counter: if
// concurrent calls of THIS report no overlap either, then a2xOverlaps is an
// instrument that cannot fire and the actor gate's zero means nothing.
//
// It is not a mutation of the binding. Both are compiled into one module and
// both are driven by the same Go harness; what differs is one keyword.
public func a2xUnisolatedStep(_ x: Int) async -> Int {
    a2xInside &+= 1
    if a2xInside > 1 { a2xOverlaps &+= 1 }
    if a2xSuspended > 0 { a2xReenters &+= 1 }
    let junk = a2xSpin(40_000)
    a2xOrderLog = a2xOrderLog &* 131 &+ x &+ (junk & 0)
    a2xInside &-= 1
    a2xCompleted &+= 1
    return x &+ 1
}

// A2xJobActor is a CUSTOM global actor. It exists because "actor-isolated" and
// "main-actor-isolated" are two different things and a slice that only ran the
// second would be claiming the first. A declaration isolated to this one hops
// to an ordinary actor's serial executor — not to the main queue — and it is a
// TOP-LEVEL function, so its callable pair is the direct symbol and its Tu,
// the same pair A1 already runs. An actor's INSTANCE method is a third thing
// again, reached only through its dispatch thunk.
@globalActor
public struct A2xJobActor {
    public actor Impl {
        public init() {}
    }
    public static let shared = Impl()
}

@A2xJobActor
public func a2xJobStep(_ x: Int) async -> Int {
    a2xInside &+= 1
    if a2xInside > 1 { a2xOverlaps &+= 1 }
    if a2xSuspended > 0 { a2xReenters &+= 1 }
    let junk = a2xSpin(40_000)
    a2xOrderLog = a2xOrderLog &* 131 &+ x &+ (junk & 0)
    a2xInside &-= 1
    a2xCompleted &+= 1
    return x &+ 1
}

@A2xJobActor
public func a2xJobYield(_ x: Int) async -> Int {
    a2xInside &+= 1
    if a2xInside > 1 { a2xOverlaps &+= 1 }
    if a2xSuspended > 0 { a2xReenters &+= 1 }
    a2xInside &-= 1
    a2xSuspended &+= 1
    await Task.yield()
    a2xSuspended &-= 1
    a2xInside &+= 1
    if a2xInside > 1 { a2xOverlaps &+= 1 }
    a2xOrderLog = a2xOrderLog &* 131 &+ x
    a2xInside &-= 1
    a2xCompleted &+= 1
    return x &+ 1
}

// MARK: - TL: type-lowering long tail (receiver property types)
//
// Each struct here answers one property type the SDK census refused as
// "unsupported property type", on a receiver the generator already wraps.
// The properties are computed from the one Int the initializer takes so the
// differential rows (a = 3 and a = -3) reach both directions of every
// optional, and the fixture gate (swiftgen/testdata/typelower) asserts the
// exact value each direction reads back.

// TlxOptInt answers Int?, a tag-word optional: the payload fills x0 and a tag
// in x1 is 1 for .none.
public struct TlxOptInt {
    public var a: Int
    public var always: Int? { a &* 7 }
    public var never: Int? { nil }
    public var signed: Int? { a > 0 ? a &* 7 : nil }
    public init(a: Int) { self.a = a }
}

// TlxOptBool answers Bool?, a spare-bit optional: one word whose low byte is
// 0 or 1 for .some and 2 for .none. `falsy` is the row that separates
// .some(false) (byte 0) from .none (byte 2); a reader that took .none from a
// tag word in x1 would answer Optional(false) for `never`.
public struct TlxOptBool {
    public var a: Int
    public var always: Bool? { a > 0 }
    public var never: Bool? { nil }
    public var falsy: Bool? { false }
    public var signed: Bool? { a > 0 ? true : nil }
    public init(a: Int) { self.a = a }
}

// TlxOptFloat answers Double? and Float?. A Double? is a tag-word optional
// whose payload word is the Double's BITS: .some answers `fmov x0, d0; mov
// w1, #0`, .none `mov x0, #0; mov w1, #1`, and d0 carries nothing. A Float?
// is five bytes packed in one word: the Float's bits in the low four and the
// tag in byte 4, so .none is x0 = 0x1_0000_0000. `zero` is the row that
// separates .some(0.0) (x0 = 0, w1 = 0) from .none (x0 = 0, w1 = 1), and
// `halfZero` the packed equivalent (x0 = 0 against x0 = 1<<32). CGFloat? and
// TimeInterval? are Double? under other names; `interval` compiles to a
// branch to `cg`.
public struct TlxOptFloat {
    public var a: Int
    public var always: Double? { Double(a) * 1.5 }
    public var never: Double? { nil }
    public var zero: Double? { 0 }
    public var signed: Double? { a > 0 ? Double(a) * 1.5 : nil }
    public var halfAlways: Float? { Float(a) * 0.5 }
    public var halfNever: Float? { nil }
    public var halfZero: Float? { 0 }
    public var halfSigned: Float? { a > 0 ? Float(a) * 0.5 : nil }
    public var interval: TimeInterval? { a > 0 ? TimeInterval(a) : nil }
    public var cg: CGFloat? { a > 0 ? CGFloat(a) : nil }
    public init(a: Int) { self.a = a }
}

// TlxOptFloatStatic takes the same optionals as parameters through the
// static-member path, where a Double? or Float? argument was measured to
// travel as its result does: takeOptDouble tests the tag with `and w8, w1,
// #0xff; cmp w8, #1` and reads the payload with `fmov d0, x0`; takeOptFloat
// tests `and x8, x0, #0xff00000000; cmp x8, #0x100000000`. Each echo hands
// the argument back, so a word built in the wrong place reads back wrong.
public struct TlxOptFloatStatic {
    public static func echoDouble(_ a: Double?) -> Double? { a }
    public static func echoFloat(_ a: Float?) -> Float? { a }
    public static func tagDouble(_ a: Double?) -> Int { a == nil ? -1 : 1 }
    public static func tagFloat(_ a: Float?) -> Int { a == nil ? -1 : 1 }
}

/// TlxOptString measures a String? getter: .some answers the String's two
/// words, .none answers two zero words. `long` is a heap String, so its
/// object word is a real reference the reader has to release.
public struct TlxOptString {
    public var a: Int
    public var always: String? { "n\(a)" }
    public var never: String? { nil }
    public var signed: String? { a > 0 ? "p\(a)" : nil }
    public var empty: String? { "" }
    public var long: String? { String(repeating: "x", count: 20) + "\(a)" }
    public init(a: Int) { self.a = a }
}

/// TlxFloat measures a stored Float property in both directions: the getter
/// answers in s0 and the setter takes s0. `ratioTimes4` is the Swift-side
/// witness that a written value landed as a Float and not as its bits in
/// x0 or as a widened Double.
public struct TlxFloat {
    public var ratio: Float
    public init(a: Int) { ratio = Float(a) / 4 }
    public func ratioTimes4() -> Int { Int(ratio * 4) }
}

// MARK: - EP: frozen no-payload enum receiver properties (epx)
//
// A getter whose type is a frozen no-payload enum of this module answers the
// case's DECLARATION INDEX in the low byte of x0, never its raw value:
// SimpleEnum's raw values are 10, 20 and 30, so a reader that took the word
// for the raw value would name no case at all. The optional is the spare-bit
// layout enumShape/optionalShape record for a top-level SimpleEnum?: one
// word whose low byte is the case index for .some and 3, the first value
// the payload cannot take, for .none. Measured with swiftc -O
// -emit-assembly (mov w0, #2 for .gamma, mov w0, #3 for nil) and read in
// both directions by TestEnumPropProperties.
public struct EpxEnum {
    public var a: Int
    public var kind: SimpleEnum { a > 0 ? .gamma : .alpha }
    public var fixed: SimpleEnum { .beta }
    public var maybe: SimpleEnum? { a > 0 ? .gamma : nil }
    public var never: SimpleEnum? { nil }
    public init(a: Int) { self.a = a }
}

// MARK: - ABI edge 1: throwing receiver methods (aex)
//
// The refusal this family lifts said that x20 self and x21 error were two
// separate measurements and only the second had been made. Each method below
// reads self AND throws conditionally, so one call measures both registers
// at once: the success branch is a number only the receiver's own storage can
// produce, and the throw branch is a box in x21 that the caller must release.
// The weights are distinct powers of ten so that a self pointer off by a word
// or an argument in the wrong register is a wrong number, not a plausible one.

public enum AexError: Error {
    case refused(Int)
}

// AexThrower is the resilient-struct receiver: self is the ADDRESS of the
// wrapper's own storage in x20.
public struct AexThrower {
    public var base: Int
    public init(base: Int) { self.base = base }

    public func fallible(_ a: Int) throws -> Int {
        if a < 0 { throw AexError.refused(a) }
        return base &* 10 &+ a &* 3
    }
}

// AexThrowerBox is the final-class receiver: self is the object reference
// in x20, and the method's direct symbol is exported because the class is
// final.
public final class AexThrowerBox {
    public var base: Int
    public init(base: Int) { self.base = base }
    public func fallible(_ a: Int) throws -> Int {
        if a < 0 { throw AexError.refused(a) }
        return base &* 100 &+ a &* 7
    }
}

// Staticx measures the static surface: a static method of a struct or an enum
// (docs/specs/static-surface-by-metadata-2026-09-02.md). Measured against the
// compiler's own caller, neither takes a self register -- the metatype is thin
// -- and a static factory answering the struct itself comes back through the
// indirect-result register into a buffer the caller sizes from the type's
// metadata accessor. Every body reads Self, so a compiler that did pass the
// metatype would have a reason to; every answer weights its arguments, so a
// swapped or dropped register is a different number rather than the same one.
public struct StaticxPoint {
    public var x: Int
    public var y: Int
    public init(x: Int, y: Int) { self.x = x; self.y = y }
    public static var bias: Int { 11 }
    // A factory: the result is the struct itself, returned indirectly.
    public static func make(_ x: Int, _ y: Int) -> StaticxPoint {
        StaticxPoint(x: x &* 3 &+ Self.bias, y: y &* 5 &- Self.bias)
    }
    // A scalar result from two arguments.
    public static func dot(_ a: Int, _ b: Int) -> Int { a &* 7 &+ b &* 1000 &+ Self.bias }
    // A Bool result, which is the low byte of x0.
    public static func above(_ a: Int) -> Bool { a > Self.bias }
    // A Double parameter and result, which travel in the float register file.
    public static func scale(_ a: Double) -> Double { a * 2.5 + Double(Self.bias) }
}

public enum StaticxKind {
    case low
    case high
    public static var pivot: Int { 5 }
    public static func rank(_ a: Int) -> Int { a &* 13 &+ Self.pivot }
    public static func isHigh(_ a: Int) -> Bool { a > Self.pivot }
}

extension StaticxPoint {
    // A static method written in an extension of the same module mangles
    // like one written in the body.
    public static func origin(_ bias: Int) -> StaticxPoint { StaticxPoint(x: bias, y: bias &* 2) }
}

// Symbol resolution slice (docs/specs/symbol-resolution-2026-09-02.md).
//
// Two nested-extension shapes the parser now lifts to the parent's own
// scope, and two foreign scalar spellings the mangler now writes.
//
// SrxHost.Mode is an enum declared in a same-module extension of a top-level
// struct; SrxHost.Inner is a struct declared beside it, and SrxHost.Inner.Deep
// is a struct declared in an extension whose target is itself nested. The
// compiler mangles every one of them as if written in the parent's body:
//   $s12swiftfixture7SrxHostV5InnerV4DeepV10quadrupledSivg
//   $s12swiftfixture7SrxHostV4ModeO7doubledSivg
// Mode's members stay refused (enum receivers are out of scope); Inner's and
// Deep's bind through the value chain.
public struct SrxHost {
    public var n: Swift.Int
    public init(n: Swift.Int) { self.n = n }
}

extension swiftfixture.SrxHost {
    public enum Mode: Swift.Int {
        case slow = 3
        case fast = 7
        public var doubled: Swift.Int { return rawValue &* 2 }
        public static var count: Swift.Int { return 2 }
    }
    public struct Inner {
        public var n: Swift.Int
        public init(n: Swift.Int) { self.n = n }
        public var tripled: Swift.Int { return n &* 3 }
    }
}

extension swiftfixture.SrxHost.Inner {
    public struct Deep {
        public var n: Swift.Int
        public init(n: Swift.Int) { self.n = n }
        public var quadrupled: Swift.Int { return n &* 4 }
        public var label: Swift.String { return "deep\(n)" }
    }
}

// SrxTimed carries the two spellings the SDK census refused for want of a
// nominal kind: Foundation.TimeInterval (a typealias of Swift.Double, mangled
// Sd) and CoreFoundation.CGFloat (a struct of CoreGraphics, mangled
// 12CoreGraphics7CGFloatV). The interface prints CGFloat as
// CoreFoundation.CGFloat; the symbol names CoreGraphics:
//   $s12swiftfixture8SrxTimedV7elapsedSdvg
//   $s12swiftfixture8SrxTimedV5width12CoreGraphics7CGFloatVvg
public struct SrxTimed {
    public var elapsed: Foundation.TimeInterval
    public var width: CGFloat
    public init(n: Swift.Int) { self.elapsed = Foundation.TimeInterval(n) / 4; self.width = CGFloat(n) * 1.5 }
    public var halfElapsed: Foundation.TimeInterval { return elapsed / 2 }
    public var doubleWidth: CGFloat { return width * 2 }
}

// MARK: - ABI edge 2: throwing initializers (aex)
//
// The classifier refused a throwing initializer because only a throwing
// FUNCTION's error register had been measured. An initializer has more live
// on the call than a function: x20 carries the metatype, a resilient struct's
// result buffer travels in x8, and x21 is the error register. The two types
// below make all of that on one call. Each initializer stores its argument
// when it is non-negative and throws otherwise, so the success rows read a
// word only the initializer wrote into the buffer (or the object), and the
// throw rows have no value at all.

// AexThrowingInit is the resilient-struct receiver: the initializer writes
// its result through x8 into the caller's buffer, and after a throw that
// buffer holds no value.
public struct AexThrowingInit {
    public var base: Int
    public init(base: Int) throws {
        if base < 0 { throw AexError.refused(base) }
        self.base = base
    }
    public func value() -> Int { base &* 5 &+ 1 }
}

// AexThrowingInitBox is the final-class receiver: the allocating initializer
// returns the object in x0, and after a throw it has already released the
// instance it allocated.
public final class AexThrowingInitBox {
    public var base: Int
    public init(base: Int) throws {
        if base < 0 { throw AexError.refused(base) }
        self.base = base
    }
    public func value() -> Int { base &* 9 &+ 2 }
}

// The String-argument pair below is the ownership half of the same edge.
// An initializer's argument ownership is per parameter and spelled in the
// interface: a plain parameter is consumed by the callee, a __shared one is
// borrowed and stays the caller's to release. The two initializers throw on
// the same rows (a path ending in .dat), so both the success and the throw
// path of each convention are rows of the differential, and the balance
// gate the teeth add reads the heap after a loop of each.

// AexThrowingInitText takes its String plain: the initializer owns the
// argument, stores it, and releases it itself on the throw path. A
// constructor that released it too would destroy the value's own storage.
public struct AexThrowingInitText {
    public var text: String
    public init(text: String) throws {
        if text.hasSuffix(".dat") { throw AexError.refused(text.utf8.count) }
        self.text = text
    }
    public var length: Int { text.utf8.count }
}

// AexSharedInitText takes its String __shared: the initializer borrows the
// argument and copies what it keeps, so the storage the constructor built
// is still the constructor's to release, on the throw path as well.
public struct AexSharedInitText {
    public var text: String
    public init(text: __shared String) throws {
        if text.hasSuffix(".dat") { throw AexError.refused(text.utf8.count) }
        self.text = text
    }
    public var length: Int { text.utf8.count }
}

// OvxReport is an init-less resilient struct: no public initializer, so the
// only way a caller holds one is the value ovxMakeReport hands back. The
// generator binds such a type as an OwnedValue, and K8 binds its scalar and
// String getters through the same getter plan a receiver property uses. Each
// getter is a distinct function of the seed so that a getter reading the
// wrong field, driven by a sibling's symbol, or handed a self pointer off by
// a word, is a wrong answer rather than a plausible one. The differential's
// Swift side reads the same getters on the same value; no Go-side constant
// stands in for Swift's answer.
public struct OvxReport {
    var seed: Int
    var pad: Int
    init(seed: Int) { self.seed = seed; self.pad = seed &* 1000 &+ 7 }
    public var total: Int { seed &* 10 &+ 3 }
    public var label: String { "report-\(seed)" }
    public var odd: Bool { seed & 1 == 1 }
    public var scaled: Double { Double(seed) * 1.5 }
}

public func ovxMakeReport(_ seed: Int) -> OvxReport { OvxReport(seed: seed) }

// MARK: - hasher-inout: hash(into: inout Swift.Hasher) on a bound receiver

// hasherxSize, hasherxAlignment and hasherxStride are the stdlib's own
// answer for the storage a Hasher needs. The generator carries the same
// three numbers as constants, and the hasher gate compares the two: the
// constant is what the generated Go allocates before it calls
// Hasher.init(), so a constant smaller than this answer is a buffer the
// callee overruns.
public func hasherxSize() -> Int { MemoryLayout<Hasher>.size }
public func hasherxAlignment() -> Int { MemoryLayout<Hasher>.alignment }
public func hasherxStride() -> Int { MemoryLayout<Hasher>.stride }

// HasherxPair declares hash(into:) explicitly, which is the shape the SDK
// census counts: a synthesized conformance prints no hash(into:) line in a
// .swiftinterface, so the 379 census rows are all explicit declarations.
// The body combines the two fields asymmetrically so that a binding that
// hashed only the first, or hashed them in the other order, answers a
// different Int from Swift's own.
public struct HasherxPair: Hashable {
    public var a: Int
    public var b: Int

    public init(a: Int, b: Int) {
        self.a = a
        self.b = b
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(a)
        hasher.combine(b &* 31)
    }
}

// hasherxFinalizeMatchesHashValue is the Swift-side statement of what the
// Go binding reproduces: Hasher.init(), hash(into:), Hasher.finalize() is
// exactly hashValue. Its answer does not depend on the per-process Hasher
// seed, so a plain differential against a separate Swift process can read
// it; the seed-dependent Int itself is compared by the generated
// TestHashIntoDifferential under SWIFT_DETERMINISTIC_HASHING.
public func hasherxFinalizeMatchesHashValue(_ a: Int, _ b: Int) -> Bool {
    var hasher = Hasher()
    let pair = HasherxPair(a: a, b: b)
    pair.hash(into: &hasher)
    return hasher.finalize() == pair.hashValue
}

// MARK: - receiver-member-widen (rmw)
//
// The receiver path admitted an initializer or method parameter only when it
// was an Int, Int64, String, Bool or Double, and a method only when it
// answered one value. The three shapes below are the ones this slice widens
// it by, each with a witness only the correct placement produces:
//
//   - RmwFloatInit.init(scale: Float, bias: Int): a Float travels in s0 and
//     the Int in x0. `scaled` reads the Float back through arithmetic, so a
//     Float delivered as its bits in an x register, or widened to a Double
//     in d0, is a different number rather than the same one.
//   - RmwOptionalInit.init(limit: Int?, bias: Int): an Int? is two integer
//     words, the payload in x0 and a tag in x1 (0 = .some, 1 = .none), and
//     the Int that follows it is in x2. `limited` folds both cases into one
//     Int and `resolved` echoes the optional, so a tag word that was
//     omitted (the Int lands in x1 and reads as a tag) or a payload that was
//     swapped with the tag is a different answer.
//   - RmwFloatInit.bump(_:) is a non-mutating Void method with an observable
//     effect: the count it advances lives in a class box the struct holds,
//     so the same value reads it back through `count`. A binding whose call
//     plan never reaches the symbol leaves the count where it was.
//
// The weights are distinct so that a self pointer off by a word, or an
// argument in a neighbouring register, is a wrong number and not a plausible
// one.

final class RmwCounter {
    var count: Int = 0
}

public struct RmwFloatInit {
    let counter = RmwCounter()
    public var scale: Float
    public var bias: Int
    public init(scale: Float, bias: Int) {
        self.scale = scale
        self.bias = bias
    }
    // scaled is the Float witness of the initializer.
    public var scaled: Float { scale * 4 + Float(bias) }
    // count observes what bump did to the shared box.
    public var count: Int { counter.count }
    // bump advances the box: a Void answer, a visible effect.
    public func bump(_ n: Int) { counter.count &+= n &* 3 &+ bias }
}

public struct RmwOptionalInit {
    public var limit: Int?
    public var bias: Int
    public init(limit: Int?, bias: Int) {
        self.limit = limit
        self.bias = bias
    }
    // limited folds .some and .none into one Int the differential prints.
    public var limited: Int { (limit ?? -1000) &* 7 &+ bias }
    // resolved echoes the optional through the tag-word result path.
    public var resolved: Int? { limit.map { $0 &+ bias } }
}

// G3: a generic value result. The result travels through the opaque indirect
// result register, while its parameters remain indirect and its metadata trails
// them. first and second are semantic alternates; identity composes one
// returned managed value into a second generic-result call.
@inline(never)
public func g3xFirst<T>(_ a: T, _ b: T) -> T { a }

@inline(never)
public func g3xSecond<T>(_ a: T, _ b: T) -> T { b }

@inline(never)
public func g3xIdentity<T>(_ value: T) -> T { value }

// g3xRender is deliberately concrete-result: it observes a managed generic
// value after a returned value was fed into another generic-result call.
@inline(never)
public func g3xRender<T>(_ value: T) -> String { String(describing: value) }

// g3xTrackedCode makes the selected tracked value observable without exposing
// its storage to Go. The generic call still receives T indirectly; only this
// fixture-side projection knows the concrete test type.
@inline(never)
public func g3xTrackedCode<T>(_ value: T) -> Int {
    (value as? T2axInline)?.code ?? -1
}

// G4: constrained generic results. Both conformances supply a real selection
// operation, so the generic function must use the witness it receives.
public protocol G4xSelectable {
    static func g4xLesser(_ a: Self, _ b: Self) -> Self
}

extension Int: G4xSelectable {
    public static func g4xLesser(_ a: Int, _ b: Int) -> Int {
        a < b ? a : b
    }
}

extension T2axInline: G4xSelectable {
    public static func g4xLesser(_ a: T2axInline, _ b: T2axInline) -> T2axInline {
        a.code < b.code ? a : b
    }
}

public func g4xLesser<T>(_ a: T, _ b: T) -> T where T: G4xSelectable {
    T.g4xLesser(a, b)
}


// g4xFirst has the same constrained generic ABI but deliberately does not
// select. It is used only as the semantic-control alternate.
public func g4xFirst<T>(_ a: T, _ b: T) -> T where T: G4xSelectable {
    a
}

// Use an imported Objective-C protocol with a Swift-owned deinit counter.
private final class ArrayLock: NSObject, NSLocking {
    nonisolated(unsafe) static var live = 0
    nonisolated(unsafe) static var calls = 0

    override init() {
        super.init()
        Self.live += 1
    }

    deinit { Self.live -= 1 }

    func lock() { Self.calls += 1 }
    func unlock() { Self.calls += 1 }
}

@_cdecl("swiftarray_lock_new")
public func swiftarrayLockNew() -> UnsafeMutableRawPointer {
    Unmanaged.passRetained(ArrayLock()).toOpaque()
}

@_cdecl("swiftarray_lock_release")
public func swiftarrayLockRelease(_ p: UnsafeMutableRawPointer) {
    Unmanaged<ArrayLock>.fromOpaque(p).release()
}

@_cdecl("swiftarray_lock_live")
public func swiftarrayLockLive() -> Int {
    ArrayLock.live
}

public func swiftarrayLockCheck(_ locks: [any NSLocking], _ first: UInt, _ second: UInt) -> Bool {
    if first == 0 { return locks.isEmpty }
    guard locks.count == 3 else { return false }
    let expected = [first, second, first]
    let before = ArrayLock.calls
    for (lock, identity) in zip(locks, expected) {
        if UInt(bitPattern: Unmanaged.passUnretained(lock as AnyObject).toOpaque()) != identity {
            return false
        }
        lock.lock()
        lock.unlock()
    }
    return ArrayLock.calls - before == 6
}

public func swiftarrayOptionalLockCheck(_ locks: [(any NSLocking)?], _ first: UInt, _ second: UInt) -> Bool {
    let expected: [UInt] = first == 0 ? [] : [0, first, second, 0, first, 0]
    guard locks.count == expected.count else { return false }
    let before = ArrayLock.calls
    for (lock, identity) in zip(locks, expected) {
        guard let lock else {
            if identity != 0 { return false }
            continue
        }
        if UInt(bitPattern: Unmanaged.passUnretained(lock as AnyObject).toOpaque()) != identity {
            return false
        }
        lock.lock()
        lock.unlock()
    }
    return ArrayLock.calls - before == (first == 0 ? 0 : 6)
}
