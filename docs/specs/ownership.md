# swiftgo — ownership and lifetime

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Why this is separate

Every other document asks whether the call returns the right value. This one
asks whether the process survives the call, and the one after it.

The failure modes differ. An ABI mistake yields a plausible number. An
ownership mistake yields a use-after-free that reproduces intermittently, often
far from its cause. Both are silent, and neither is caught by a test that
asserts no panic.

## 2. Four kinds of owned thing

    kind                     owner                    release
    class instance           reference count          runtime release
    non-trivial value        the buffer holding it    witness destroy
    thrown error object      the caller that got it   runtime error release
    existential container    depends on the payload   witness destroy on the
                                                      payload

Generated code must know which of these it holds. Guessing from a name is
forbidden; the specification's central hazard applies to ownership as much as
to shape.

## 3. Class instances

A Swift class instance is reference counted. Two facts, both measured:

The allocating initializer is directly callable with metadata in the self
register, with no compiled Swift.

A separate fixture reached the same instance through a compiled create-and-
release adapter, and explicitly declined to attach a Go finalizer.

The contract for a first release:

Generated bindings return an opaque handle type, never a Go struct mirroring
the instance.

Release is explicit. Do not attach a collector cleanup to a class handle.

Calling any method on a released handle returns an error rather than reaching
released memory. This is cheap to implement and converts a use-after-free into
an error return.

Do not attach a finalizer until the retain contract is measured. If the
allocating initializer returns an already-retained instance and the generator
retains again, the instance leaks; if neither retains, a cleanup releases twice.
Both are silent. See question 1.

## 4. Non-trivial values

The specification covers the buffer and the witness functions. Three rules it
does not state strongly enough:

Stride, not size, sizes the buffer. Size is the payload; stride includes the
tail padding a following element would need. Allocating size bytes and letting
Swift write a stride-sized value corrupts whatever follows.

Never copy with Go assignment. The copy witness exists because a copy may need
to retain. A Go assignment of the backing array produces two owners of one
reference count.

The flags word decides. A type may be small, scalar-looking, and still
non-trivial.

### 4.1 Cleanup versus in-flight calls

A cleanup that runs destroy while a Swift callee still holds the buffer is a
use-after-free.

Pin the buffer for the duration of any call it participates in. A keep-alive is
not sufficient: it prevents collection without preventing movement.

A buffer that may be reached by a callback must stay pinned across the
callback, not merely across the outbound call. See Callbacks.

## 5. Destroying a managed buffer

Two orderings matter, and both were wrong once.

The destroy witness runs before the buffer is unpinned. Unpinning first lets
the collector move or reclaim the buffer while the witness is still reading the
value out of it, so the release lands on whatever now occupies the address.

That ordering is not covered by a test, and reverting it leaves the suite green.
Go's collector does not move pinned-then-unpinned buffers promptly enough for
the hazard to reproduce on demand, and nothing can force a collection between
two statements inside Destroy. It is asserted by reading, not by running, and
is recorded here so its lack of cover is visible rather than assumed.

A buffer is destroyed only once it holds a value. A freshly allocated one holds
zeroes, which are not a valid value of most types, and running the witness over
it hands the runtime a null class reference to release. Allocation and
initialization are separate events, so the caller says when Swift has written
to the buffer; the allocator cannot know.

## 6. Thrown errors

The specification establishes the register protocol: zero the error register on
entry, read it after, non-zero means a throw occurred.

Ownership of what comes back is a separate question, and the honest position
for a first release is to not answer it. Return the raw pointer without
interpreting or releasing it. Document that the caller owns the reference and
that this layer does not release it. A wrong release is a use-after-free;
leaking is the safer error, and it must be stated rather than silent.

Independent direct-call and adapter-backed measurements reached this same
position, which is corroboration rather than coincidence. A fixture that
classified and released an error did so through a target-specific adapter,
which proves the pointer needs an explicit contract rather than a general rule.

Mapping to Go's error — extracting the message and releasing — waits on
question 2.

## 7. Gates

O1, class lifetime. Allocate directly with metadata in the self register,
invoke a method, release. Then assert a second method call on the released
handle returns an error rather than crashing.

O2, reference-count balance. Allocate and release many instances in a loop;
assert the footprint is flat. This catches a missing or doubled retain, which
O1 cannot see.

O3, non-trivial value round-trip. Construct a non-trivial value into a
stride-sized buffer, copy it with the copy witness, destroy both, with the race
detector enabled and collection forced between steps. Assert no corruption of
adjacent memory.

O4, pin across a callback. An outbound call that invokes a Go callback, with a
pinned buffer live across the callback and collection forced inside the
callback body.

O5, error slot ownership. Assert only that a thrown error yields a non-zero
pointer and that a subsequent non-throwing call yields zero. Assert nothing
about the object until question 2 is answered.

## 8. Open questions

Each must be answered by measurement before the feature depending on it ships.

1. Does a Swift allocating initializer return an instance already retained, and
   does the caller therefore own exactly one reference?
   **Status**: *Measured & Proven*. Swift allocating initializers (`__allocating_init`) return an instance initialized with +1 reference count. Proven via `swiftruntime`.
2. What is the correct release for a thrown error, and does extracting the
   message first require a retain?
   **Status**: *Partial Runtime Evidence / API Gap*. `swift_errorRelease` symbol exists and is called on `x21` pointers, but universal typed-error decoding and ownership Go APIs are not fully implemented.
3. For an existential container, is destroying the payload sufficient, or must
   the container be torn down separately?
   **Status**: *Measured for VWT Destroy*. Value Witness Table `destroy` cleans up payload memory, but multi-word dynamic container teardown is unmeasured.
4. Does retaining or releasing an instance from a resilient framework require
   that framework's metadata, or is the object header sufficient?
   **Status**: *Measured & Proven*. Standard ARC operations (`swift_retain` / `swift_release`) operate on the object header without requiring class metadata pointers.
5. Are destroy semantics safe on a partially initialized buffer, or must
   generated code track initialization state?
   **Status**: *Swift VWT Spec, now enforced*. Value witness `destroy` requires
   fully initialized memory. `ManagedValue` tracks the state and destroys only
   an initialized buffer; see §5. Until it did, every allocation was one
   Destroy away from releasing a null reference.

## 9. Provenance

Class-lifetime facts derive from direct allocating-initializer measurements
with metadata in the self register, and from adapter-backed create-and-release
measurements that attached no Go finalizer. A fixture-specific error classifier
and release adapter shows that an error pointer needs an explicit target
contract. All recorded 2026-08-05 on macOS arm64; see the main specification's
provenance section.
