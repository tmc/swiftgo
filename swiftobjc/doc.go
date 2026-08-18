// Package swiftobjc executes Objective-C message sends on darwin/arm64.
//
// A Swift declaration marked @objc is exported twice. One entry point is the
// Swift one, reached through a mangled symbol with the receiver in x20. The
// other is an Objective-C method, reached through objc_msgSend with the
// receiver in x0 and the selector in x1. The two are not interchangeable and
// this package will not pretend they are: it resolves a class and a selector
// by name and sends a message, and it never accepts a Swift symbol address.
//
// The measured basis for that separation is in the package's tests. Handing
// [Plan.Send]'s argument placement to the Swift dispatch thunk of the same
// method faults, because the thunk reads the caller's first argument where
// the message send put the receiver.
//
// One thing the same measurement establishes is that a Swift class's ObjC
// class object and its Swift type metadata are the SAME pointer, so a
// receiver obtained from a Swift allocating initializer is a valid message
// receiver with no conversion. The name that reaches it is not the mangled
// Swift one: an @objc class with no explicit ObjC name is spelled
// _TtC<len><module><len><class>.
//
// The package is Darwin-only. Everything in it fails on other platforms
// rather than compiling to a stub that appears to work.
package swiftobjc
