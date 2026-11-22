import Foundation

@objc(SwiftObjCSixArgs)
public final class SwiftObjCSixArgs: NSObject {
    @objc public override init() { super.init() }

    @objc public func sum6(_ a: Int, b: Int, c: Int, d: Int, e: Int, f: Int) -> Int {
        return a &+ b &+ c &+ d &+ e &+ f
    }

    @objc public func arg6Only(_ a: Int, b: Int, c: Int, d: Int, e: Int, f: Int) -> Int {
        return f
    }
}
