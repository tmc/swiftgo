import SwiftUI

@inline(never)
func make(_ first: Bool) -> _ConditionalContent<AnyView, AnyView> {
    if first {
        return ViewBuilder.buildEither(first: AnyView(Text("first")))
    }
    return ViewBuilder.buildEither(second: AnyView(Text("second")))
}

var first = make(true)
var second = make(false)
print(MemoryLayout<_ConditionalContent<AnyView, AnyView>>.size)
print(MemoryLayout<_ConditionalContent<AnyView, AnyView>>.stride)
withUnsafeBytes(of: &first) { print($0.map { String(format: "%02x", $0) }.joined(separator: " ")) }
withUnsafeBytes(of: &second) { print($0.map { String(format: "%02x", $0) }.joined(separator: " ")) }
