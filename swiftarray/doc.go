// Package swiftarray reads, allocates, iterates, and manages Swift Array<T>
// storage buffers.
//
// # Buffer Inspection
//
// [Header], [ReadHeader], and [ElementPointer] inspect an Array storage buffer
// Swift already allocated and whose lifetime the caller manages. They allocate
// nothing and are available on all platforms.
//
// # Allocation and Managed Values
//
// [Allocator] and [Builder] construct and adopt owned Array values on
// darwin/arm64. [NewAllocator] resolves the standard library's array-literal
// allocation intrinsic rather than calling swift_allocObject directly, avoiding
// manual derivation of the element's storage class metadata. [NewBuilder]
// pairs an [Allocator] with resolved element and Array<Element> metadata for
// safe construction ([Builder.Build], [Builder.BuildObjCObjects],
// [Builder.BuildOptionalObjCObjects]) and adoption ([Builder.Wrap]).
//
// [Value] wraps a single-word Swift Array with its metadata and element
// stride. It provides [Value.Len], [Value.Count], [Value.At], [Value.Element],
// [Value.All], and [Value.Each] for [iter.Seq2] iteration over raw or decoded
// elements, plus [Value.Copy], [Value.Take], and [Value.Release] for explicit
// ownership management. Every owned [Value] must be released once with
// [Value.Release].
//
// # Platform Support
//
// [Header], [ReadHeader], and [ElementPointer] work on all platforms.
// [Allocator], [Builder], and [Value] operate on darwin/arm64; on other
// platforms, [Builder] and [Value] compile with fail-closed stubs that return
// an error.
package swiftarray
