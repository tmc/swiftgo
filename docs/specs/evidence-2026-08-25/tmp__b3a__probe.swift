@frozen public enum Tri: Int { case alpha = 10, beta = 20, gamma = 30 }
@frozen public struct P2 { public var a: Int; public var b: Int
  public init(a: Int, b: Int) { self.a = a; self.b = b } }
@frozen public struct B1 { public var f: Bool
  public init(f: Bool) { self.f = f } }

@inline(never) public func takeTri(_ e: Tri) -> Int { switch e { case .alpha: return 1; case .beta: return 2; case .gamma: return 3 } }
@inline(never) public func makeTri(_ i: Int) -> Tri { i == 0 ? .alpha : (i == 1 ? .beta : .gamma) }
@inline(never) public func takeOptInt(_ v: Int64?) -> Int64 { v ?? -1 }
@inline(never) public func makeOptInt(_ v: Int64) -> Int64? { v >= 0 ? v : nil }
@inline(never) public func takeOptBool(_ v: Bool?) -> Int { v == nil ? -1 : (v! ? 1 : 0) }
@inline(never) public func makeOptBool(_ v: Int) -> Bool? { v < 0 ? nil : v > 0 }
@inline(never) public func takeOptP2(_ v: P2?) -> Int { v == nil ? -1 : v!.a + v!.b }
@inline(never) public func makeOptP2(_ a: Int) -> P2? { a < 0 ? nil : P2(a: a, b: a+1) }
@inline(never) public func takeOptB1(_ v: B1?) -> Int { v == nil ? -1 : (v!.f ? 1 : 0) }
@inline(never) public func makeOptB1(_ a: Int) -> B1? { a < 0 ? nil : B1(f: a > 0) }
@inline(never) public func takeOptTri(_ v: Tri?) -> Int { v == nil ? -1 : takeTri(v!) }
@inline(never) public func mixOpt(_ a: Int, _ v: Int64?, _ b: Int) -> Int { a + Int(v ?? 0) + b }

public func sizes() {
  print("Tri", MemoryLayout<Tri>.size, MemoryLayout<Tri>.stride, MemoryLayout<Tri>.alignment)
  print("Tri?", MemoryLayout<Tri?>.size, MemoryLayout<Tri?>.stride, MemoryLayout<Tri?>.alignment)
  print("Int64?", MemoryLayout<Int64?>.size, MemoryLayout<Int64?>.stride, MemoryLayout<Int64?>.alignment)
  print("Bool?", MemoryLayout<Bool?>.size, MemoryLayout<Bool?>.stride, MemoryLayout<Bool?>.alignment)
  print("P2?", MemoryLayout<P2?>.size, MemoryLayout<P2?>.stride, MemoryLayout<P2?>.alignment)
  print("B1?", MemoryLayout<B1?>.size, MemoryLayout<B1?>.stride, MemoryLayout<B1?>.alignment)
}
