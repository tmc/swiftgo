// Package swiftexistential constructs, inspects, copies, and destroys Swift
// single-protocol opaque existential containers (values of protocol type
// "any P").
//
// # Container Layout and Residency
//
// On 64-bit Darwin, a single-protocol opaque existential container is
// [ContainerSize] bytes (40 bytes): a 24-byte (three-word) inline value
// buffer, the payload's dynamic type metadata pointer, and one protocol
// witness table pointer. Class-constrained protocols use a 16-byte class
// container and protocol compositions carry additional witness tables;
// [NewBuilder] and [NewBuilderForProtocol] reject both by checking the
// resolved metadata kind and size.
//
// Whether a concrete payload lives directly in the 24-byte inline buffer or in
// a separately allocated Swift heap box whose pointer occupies word 0 is
// decided at run time by the payload type's value witness flag
// ([swiftruntime.Layout.Inline]), not by its byte size alone. Two 16-byte
// structs can land on opposite sides if one is trivial and the other contains
// a non-bitwise-takable field such as a weak reference. [Value.Boxed] reports
// the runtime's decision and [Value.Payload] applies it, projecting the box
// with swift_projectBox when needed.
//
// # Constructing, Inspecting, and Destroying Containers
//
// The zero value of every type in this package is not usable. Create a
// [Builder] with [NewBuilder] (from a mangled existential type name) or
// [NewBuilderForProtocol] (from a [swiftruntime.Protocol] descriptor):
//
//   - Call [Builder.New] to allocate uninitialized storage for a container
//     returned indirectly by Swift, then call [Value.SetInitialized] once
//     Swift has written the container.
//   - Call [Builder.Pack] to construct an owned container from a concrete
//     [*swiftruntime.ManagedValue] and [swiftruntime.Protocol], copying the
//     payload inline or into a Swift heap box according to its value witness
//     flags.
//   - Inspect a container with [Value.PayloadType], [Value.WitnessTable],
//     [Value.Boxed], [Value.Payload], [Value.Words], and [Value.Unpack] (which
//     copies the concrete payload into an independent
//     [*swiftruntime.ManagedValue]).
//
// Ownership follows the existential type's own value witnesses. Every owned
// [Value] must be destroyed exactly once with [Value.Destroy]. [Value.Copy]
// produces a second owned container that must also be destroyed, and
// [Value.Take] moves the single destroy obligation without retaining.
//
// # Platform Support
//
// Container operations run on darwin/arm64 and compile on darwin/amd64 using
// register-only runtime calls. Non-Darwin targets compile cleanly and fail
// closed at run time with [swiftcall.ErrUnsupportedPlatform].
package swiftexistential
