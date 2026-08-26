@frozen public struct Box1 { public var v: Int
  public init(v: Int) { self.v = v } }
@frozen public enum Tri2: Int { case a = 1, b = 2 }
@inline(never) public func takeOptBox(_ b: Box1?) -> Int { b == nil ? -1 : b!.v }
@inline(never) public func makeOptBox(_ v: Int) -> Box1? { v < 0 ? nil : Box1(v: v) }
@inline(never) public func takeOptI(_ v: Int?) -> Int { v ?? -7 }
@inline(never) public func makeOptI(_ v: Int) -> Int? { v < 0 ? nil : v }
@inline(never) public func mixOptTri(_ a: Int, _ t: Tri2?, _ b: Int) -> Int { a + (t == nil ? 100 : (t! == .a ? 1 : 2)) + b }
@inline(never) public func makeOptTri(_ i: Int) -> Tri2? { i < 0 ? nil : (i == 0 ? .a : .b) }
public func sizes2() {
  print("Box1?", MemoryLayout<Box1?>.size, MemoryLayout<Box1?>.stride)
  print("Int?", MemoryLayout<Int?>.size, MemoryLayout<Int?>.stride)
  print("Tri2?", MemoryLayout<Tri2?>.size)
  print(String(describing: makeOptI(5)), String(describing: makeOptI(-1)), String(describing: makeOptBox(3)), String(describing: makeOptTri(1)), String(describing: makeOptTri(-1)))
}
