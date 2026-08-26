import probelib
@inline(never)
public func callIt(_ s: String) -> Int { return takeString(s) }
@inline(never)
public func callEcho(_ s: String) -> String { return echoString(s) }
