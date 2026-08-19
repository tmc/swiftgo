// Package b3release measures B3's over-release direction: what a Swift value
// does when it is destroyed one time too many.
//
// It holds no production code. It exists because the measurement spans four
// value shapes owned by three packages -- swiftstring's heap String,
// swiftarray's Value, and swifthashed's Dictionary and Set -- and belongs to
// none of them.
//
// The balanced direction, releasing exactly once, is already gated by the
// refcount balance instruments in those packages. Balance cannot carry this
// direction: an over-release kills the process before any balance can be read.
package b3release
