// Package swiftkeypath builds Swift key paths from Go and applies them.
//
// A key path is not a field offset. It is an instance of a class — Swift.KeyPath
// and its subclasses demangle from s7KeyPathC — that the runtime instantiates
// from a pattern, and it is owned the way any class instance is: retain and
// release, not a value witness destroy. Getting that distinction wrong is
// invisible on the happy path: a leaked key path answers every call correctly,
// and so does an over-released one until the release that ends it.
//
// The pattern is built here rather than obtained by calling a compiler-emitted
// accessor. That is the whole reason this package exists: a key path handed
// over as a finished object has no operand a test can mutate, so neither a
// root/value transposition nor a changed component could be gated at all. The
// price is that the pattern's encoding is an implementation detail of the
// toolchain, and it is paid with a calibration gate — every object this package
// builds is compared word for word against the compiler's own key path for the
// same property, so an encoding change reddens a test instead of drifting into
// wrong answers.
//
// What is measured is narrow on purpose: an identity key path, and one stored
// property of a struct root, read-only or writable. A computed component would
// hand the runtime a function pointer to call back into, which is a different
// hazard entirely; a class root would need the reference-writable setter, whose
// indirection level differs from the writable one's. Both are refused by name.
package swiftkeypath
