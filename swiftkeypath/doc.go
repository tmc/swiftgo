// Package swiftkeypath instantiates Swift key paths from Go and applies them
// to Swift values.
//
// # Key Path Objects and Ownership
//
// A Swift key path is a reference-counted class instance (Swift.KeyPath or one
// of its subclasses) that the Swift runtime instantiates from a binary pattern
// via swift_getKeyPath. Because it is a class instance rather than a value
// type, ownership follows retain and release rather than a value witness
// destroy.
//
// Call [New] to create a [Builder] bound to a [*swiftruntime.Runtime], then
// [Builder.Identity] or [Builder.Field] to obtain an owned [*Path]. Each
// [*Path] must be released exactly once with [Path.Close]. Applying a path
// with [Path.Get] returns a newly owned [*swiftruntime.ManagedValue] that the
// caller must destroy; [Path.Set] writes a value through a [Writable] path and
// consumes the [*swiftruntime.ManagedValue].
//
// # Supported Paths
//
// This package constructs identity key paths (\Root.self via
// [Builder.Identity]) and single stored-property key paths on struct roots
// ([Builder.Field]), either [ReadOnly] or [Writable], reading field offsets
// from runtime metadata so resilient structs are handled accurately. Computed
// properties and class roots (ReferenceWritableKeyPath) are not supported and
// are rejected with an error.
//
// # Platform Support
//
// Package swiftkeypath targets darwin/arm64.
package swiftkeypath
