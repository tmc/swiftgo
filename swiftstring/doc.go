// Package swiftstring converts between Go strings and Swift's 16-byte String.
//
// # Representation
//
// A Swift String of at most 15 UTF-8 bytes is stored inline in the two-word
// [String] value, and this package encodes and decodes that form directly in
// Go. Longer native strings and bridged NSString values are backed by
// runtime-managed storage whose layout is ABI-private, so [FromUTF8] delegates
// construction to String._tryFromUTF8 and [String.GoString] extracts bytes
// through String.utf8CString.
//
// # Ownership and Interfaces
//
// Heap-backed and bridged strings are reference-counted. Every [String]
// obtained from [FromUTF8] or returned by Swift at +1 must be released exactly
// once with [String.Release]. Release is a no-op on inline strings and on the
// zero [String], so callers do not need to distinguish storage forms. Strings
// returned by [String.GoString] are Go copies and outlive the release.
//
// The zero [String] is not a valid Swift string: [String.GoString],
// [String.MarshalText], and [String.WriteTo] reject it with an error.
//
// [String] implements [fmt.Stringer], [encoding.TextMarshaler], and
// [io.WriterTo]. [String.String] returns "" if conversion fails; use
// [String.GoString], [String.MarshalText], or [String.WriteTo] when errors
// must be observed.
//
// # Platform Support
//
// Inline strings (up to 15 UTF-8 bytes) work on all platforms. Heap-backed
// native UTF-8 construction, extraction, and release are supported on
// darwin/arm64 and darwin/amd64; bridged NSString extraction is supported on
// darwin/arm64. On other platforms, heap-backed and bridged operations fail
// closed with an error.
package swiftstring
