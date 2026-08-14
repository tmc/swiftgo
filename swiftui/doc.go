// Package swiftui builds offscreen SwiftUI view trees on macOS.
//
// It currently provides only constructors whose direct Swift ABI and bridge
// differential have been measured. Run confines all SwiftUI work to the
// process main thread and is not recursive. Views belong to their App and Run
// callback and must not escape or cross App ownership boundaries.
package swiftui
