// Package swiftui builds offscreen SwiftUI view trees on macOS.
//
// It currently provides only constructors whose direct Swift ABI and bridge
// differential have been measured. Run confines all SwiftUI work to the
// process main thread. Views belong to their Run callback and must not escape.
package swiftui
