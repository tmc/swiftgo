// Package swiftstring converts between a Go string and Swift's 16-byte String.
//
// A String of at most 15 UTF-8 bytes is stored inline in those 16 bytes, and
// this package builds and reads that form itself. A longer one, and a String
// bridged from an NSString, is storage this package does not own the layout
// of, so it asks the Swift standard library instead: [FromUTF8] calls
// String._tryFromUTF8 and [String.GoString] calls String.utf8CString. The large
// native form is measured on macOS arm64 and amd64, and the bridged form
// is measured on macOS arm64.
//
// The storage is reference counted, so ownership is explicit. A String from
// [FromUTF8], or one Swift returned at +1, must be released exactly once with
// [String.Release]. Release on the inline form does nothing, so a caller need
// not know which form it holds. Text obtained from [String.GoString] is a copy
// and outlives the release.
//
// [String] implements [fmt.Stringer], [encoding.TextMarshaler], and
// [io.WriterTo]. [String.String] returns "" if conversion fails; use
// [String.GoString], [String.MarshalText], or [String.WriteTo] when errors
// must be observed.
package swiftstring
