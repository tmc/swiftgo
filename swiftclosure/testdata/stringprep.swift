// Test-only escaping getter contract. No production consumer depends on this image.
private var a: (() -> String)?
private var b: (() -> String)?
@inline(never) public func installA(_ f: @escaping () -> String) { a = f }
@inline(never) public func installB(_ f: @escaping () -> String) { b = f }
@inline(never) public func installNull() { a = { "" }; b = { "" } }
@inline(never) public func readA() -> String { a?() ?? "missing A" }
@inline(never) public func readB() -> String { b?() ?? "missing B" }
@inline(never) public func clearA() { a = nil }
@inline(never) public func clearB() { b = nil }
