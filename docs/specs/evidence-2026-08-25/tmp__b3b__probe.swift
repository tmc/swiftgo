public func takeString(_ s: String) -> Int { return s.utf8.count }
public func makeString(_ n: Int) -> String { var o = ""; for i in 0..<n { o += "x\(i)" }; return o }
public func mixString(_ a: Int, _ s: String, _ b: Int) -> Int { return a &+ s.utf8.count &+ b }
public func twoStrings(_ a: String, _ b: String) -> Int { return a.utf8.count &+ b.utf8.count }
public func echoString(_ s: String) -> String { return s }
