// Package b3release measures B3's over-release direction: what a Swift value
// does when it is destroyed one time too many.
//
// It holds no production code. It exists because the measurement spans five
// value shapes owned by four packages -- swiftstring's heap String,
// swiftarray's Value, swifthashed's Dictionary and Set, and the fixture's
// indirect enum -- and belongs to none of them.
//
// The first four box through the standard library's own storage, which this
// repository binds by hand. The fifth is the case where the enum layout itself
// owns the box, and it is the only one that needs a Swift compiler, so it
// skips on its own rather than disarming the four that do not.
//
// The balanced direction, releasing exactly once, is already gated by the
// refcount balance instruments in those packages. Balance cannot carry this
// direction: an over-release kills the process before any balance can be read.
package b3release
