// Package swiftarray reads and builds the storage buffer of a Swift Array<T>:
// its header and the elements laid out after it.
//
// [ReadHeader] and [ElementPointer] read a buffer Swift already built and
// whose lifetime the caller manages. They allocate nothing.
//
// [Allocator] and [Builder] build and manage Array values on darwin/arm64.
// [Allocator] calls the standard library's array-literal intrinsic rather than
// swift_allocObject, because allocating storage by hand would also mean
// deriving the storage class metadata for the element type. See [NewAllocator]
// for what is resolved and why it is reachable.
//
// [Value] wraps a single-word Swift Array with its metadata and element stride,
// providing [Value.Len], [Value.At], [Value.All], and [Value.Each] for
// [iter.Seq2] iteration over raw or decoded elements.
package swiftarray
