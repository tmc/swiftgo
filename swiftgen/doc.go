// Package swiftgen turns classified declarations into a Go package that calls
// a Swift library's exported symbols directly.
//
// Generation is deliberately narrow. It binds measured top-level scalar
// functions and selected owning nominal receivers, methods, and property
// accessors. Each candidate must have types this package can lower, a symbol
// [swiftmangle] can spell, and a symbol that resolves against the real library
// at generation time. Refused declarations are written into the generated
// source as comments naming the reason; no call is emitted for them. The
// completion roadmap tracks the separate gate that accounts for every input
// declaration exactly once.
//
// An async declaration is bound only by being named in
// [Generator.AsyncFuncs], and even then only if its shape is one that was
// measured: a non-isolated top-level function of integer arguments returning
// an integer, throwing or not (A1); the same returning a resilient struct of
// this module that has a receiver wrapper, delivered through a buffer this
// package allocates and passes in x0 ahead of every declared argument (F2); a
// static member of a struct or an enum, which takes no self register at all
// (F2); and an instance member of a final class, whose receiver travels in x20
// and is held at +1 across the completion (F2). The classifier's verdict does
// not move, so nothing in the SDK-wide accounting changes and no framework
// starts emitting async bindings; every other async declaration keeps its
// refusal. The generated call takes a context.Context, blocks the calling
// goroutine, and returns the completion the Swift runtime delivered on a
// thread the caller did not create. See
// docs/specs/a1-async-completion-2026-08-17.md and
// docs/specs/f2-coreai-async-route-2026-08-17.md.
//
// Foundation.Data has a separate macOS arm64 recipe: count and repeating-byte
// construction, Count, At, Append and Close. Its constructors return two words;
// Count and At take direct value words, while Append takes inout self. Generated
// wrappers check negative counts and byte bounds, copy the borrowed append
// operand with its value witness, and support self-append. The generated Data
// differential covers inline and heap-backed contents and both close orders;
// its allocation test pairs balanced work with held-result and release controls.
// This recipe does not admit other frozen structs or Data overloads.
//
// A VALUE CHAIN is bound for every resilient struct — a non-frozen,
// non-generic struct with members written in its own body — and it is the
// shape K2 measured on CryptoKit's incremental SHA-256 and
// docs/specs/value-chain-by-shape-2026-09-02.md re-measured on Foundation.URL:
// a struct constructed into storage this package sizes from the type's own
// value witness table, mutated IN PLACE by a call whose self register carries
// the address of that storage, and answering a second resilient struct through
// the indirect-result register. The chain lifts exactly one generator policy —
// that a conforming parent is refused — and admits exactly three shapes: a
// mutating method returning Void, an UnsafeRawBufferPointer parameter, and a
// struct-valued result. Everything else inside such a type keeps its refusal,
// and the classifier's verdict does not move.
//
// Two facts about that route are not in any declaration and are the whole
// reason it is an opt-in. An UnsafeRawBufferPointer travels as (start, END
// POINTER) and not as (base, count) — passing a count faults inside the callee.
// And the answer's bytes are the value's own storage: the generated accessor
// reports the size the value witness table gives at run time and states that
// it is not a layout guarantee, because a resilient type in a
// library-evolution module promises nothing about what sits at which offset.
// See docs/specs/k2-cryptokit-incremental-2026-08-18.md.
//
// K3 says the admission is over the SHAPE and not over SHA256: naming SHA384
// and SHA512 binds the same three members for two more types, whose digests
// are 48 and 64 bytes where SHA256's is 32 and whose compression block is 128
// where SHA256's is 64. No generator code changed for it — the whole slice is
// two more names in the manifest and the gates that check them, which is the
// evidence that the chain is a measured shape rather than one type's luck. See
// docs/specs/k3-cryptokit-family-2026-08-18.md.
//
// The symbol probe is the gate of record. A mangled symbol is a candidate, and
// the specification's section 3.2 is the reason: a wrong ABI decision returns a
// plausible integer rather than faulting, so "it looked like a symbol" is not
// evidence. Generate refuses to run without a [Generator.Probe].
//
// # Tests
//
// The package's mutation teeth regenerate the fixture package and run a child
// go test over it once per case. Run serially they measure around 1300 to 1900
// seconds across the hosts on record, far past go test's ten-minute whole-binary
// default, so the timeout below is not optional. Most of that is the child
// builds: the fixture library and the Swift oracle program are cached by
// content, but the mutated package must be compiled every time, because the
// mutation is the change.
// They are built only under the swiftgenmutation tag and run by their
// own command with an explicit timeout so that neither they nor the ordinary
// suite depends on host speed.
// The release workflow requires both:
//
//	go test -count=1 ./...
//	go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
//
// The ordinary command still checks the tagged suite's topology.
// TestMutationManifestIsTheTaggedSuite parses the tagged sources and requires
// every mutation case on disk to be recorded, exactly once, with its target
// gate, its null control, and its anchor. TestChildTestingTeethAreTagged scans
// every test file in the package, tagged or not, and requires every test that
// reaches a child go test to be tagged or to be named, with a reason, in
// untaggedTeethAllowlist.
package swiftgen
