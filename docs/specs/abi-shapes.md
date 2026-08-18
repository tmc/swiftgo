# swiftgo — ABI shape catalogue

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Scope

The specification covers the four registers. This document catalogues the
declaration shapes that decide how arguments and results are laid out across
them, each with its measured convention and its verdict.

Every row marked executed was run against a resilient fixture library on macOS
arm64. A wrong shape decision returns a plausible value rather than faulting, so
no shape here is believed on reasoning alone; unmeasured rows are marked and
refused.

## 2. Catalogue

    shape                        convention                      status
    scalar args, seven or fewer  x0 through x6, after self       executed
                                 displacement
    scalar args, more than seven stack; argument silently lost   refused, §7
                                 in the one attempt
    tuple argument               flattened into scalar registers executed
    tuple result                 two registers                   executed
    inout scalar                 address in an ordinary          executed
                                 argument register
    frozen enum                  controlled one-byte             executed
                                 representation
    Optional of a scalar         payload plus tag                executed
    trivial aggregate result     buffer address in the           executed
                                 indirect-result register
    trivial aggregate argument   pinned by-value pointer         executed
    protocol existential         one-word container, metadata,   executed for
                                 witness table                   that fixture
                                                                 only, §4
    opaque result                written through the             executed
                                 indirect-result register
    non-trivial aggregate        requires witness copy and       direct transfer
                                 destroy                         unmeasured
    float and vector arguments   v0 through v7                   measured, §8

## 3. Indirect results

The indirect-result register is the most reusable shape here: aggregates,
opaque results and resilient values all route through it.

An independent implementation validates an equivalent raw entry point taking
the target, the self value, a result buffer address, an argument count, the
argument array and a float mask. It is arm64 only and rejects other
architectures rather than silently producing a C-shaped call. An indirect
result on an unmeasured architecture is an error, not a fallback.

The caller supplies the buffer. Its size comes from the value witness stride,
never from size and never from the size of a mirrored Go struct.

## 4. Existentials do not generalize

The executed existential probe used a known one-word container with a struct
payload conforming to a single protocol. That result does not extend to
existentials generally.

Layout varies with the payload and with the protocol requirements — boxed
payloads, class payloads, protocol compositions and associated-type
requirements each differ. A generator that treats the measured one-word case as
the existential convention will emit plausible, wrong calls for the rest.

Bind an existential parameter only when the payload is a known trivial type
conforming to a single protocol whose metadata and witness table the generator
can produce. Everything else is unsupported-shape.

## 5. Frozen types and resilience

Frozen is the annotation that makes a layout stable enough to rely on. It is
the counterpart to the resilience warning in the specification, and the
interface parser must record it alongside inlinable and escaping.

A frozen layout is fixed across library versions, so it may be baked into
generated code. A layout in a resilient module without that annotation may
change across OS versions and must be read from the value witness table at run
time, every time.

Do not infer direct passing from a small size. A resilient framework type may
report an eight-byte size and stride and still be passed indirectly. Frozen is
the signal; size is not.

## 6. Optional and extra inhabitants

The specification lists an extra-inhabitant count in the value witness table
without saying what it is for: it is how Optional encodes the absent case
without extra storage. A type with spare bit patterns represents absence as one
of them, so an Optional is often the same size as its payload.

Consequences for generated code:

Optional layout is not universally payload-plus-tag-byte. That is what the
measured scalar fixture did; a pointer-like payload will differ.

Never derive an Optional's layout from its payload's. Read the value witness
table for the Optional type itself.

The single-payload enum tag accessors in the witness table are the correct way
to read and write the tag. Generated code must use them rather than
reimplementing the encoding.

## 7. Stack arguments, refused

More than seven ordinary integer arguments must go on the stack. An attempt at
stack-argument shifting lost the ninth argument and was not shipped.

Until measured correctly this is unsupported-shape. The failure mode is an
argument silently reading garbage, which is the specification's central hazard
in its purest form, so refusing is not conservatism but the only defensible
position.

## 8. Float and vector arguments

A float, a double or a SIMD vector travels in v0 through v7.

**This section previously said the trampoline wrote general-purpose registers
and nothing else, so a float parameter was refused. That is no longer true, and
the section was stale rather than the code.** `swiftcall` lowers `KindFloat`
and `KindVector` through v0-v7 with stack spill beyond them
(`swiftcall_darwin_arm64.go`), and reads back v0-v3 as a result. It is
exercised by `registers_darwin_arm64_test.go` against a compiled Swift fixture:
float registers, float stack spill, mixed integer and float register files,
integer spill while floats stay in registers, and a float tuple result all pass
**[PROVED]**.

The hazard the old text described was real and is worth keeping in view,
because it is why this needed measuring rather than reasoning: reading a live
v-register is not a fault, and a stale double is a number, so a wrong lowering
returns a plausible answer rather than crashing.

What remains: `Classify` still refuses a float or vector parameter as
unsupported-type, on the type name. That refusal is now a *classifier* gap
rather than a `swiftcall` one, and the two should not be conflated -- the
lowering exists and is tested, but nothing has connected it to the verdict that
would let a declaration through. Reconciling them is a small, well-defined
piece of work.

## 9. Shape classification

Extending the specification's shape struct:

    type Shape struct {
        Self        SelfKind // none, instance value, instance pointer, metatype
        IndirectIn  []int    // parameter indices passed by address
        IndirectRet bool     // result returned through the result register
        Throws      bool
        Context     bool     // closure context in the self register
        StackArgs   bool     // more integer arguments than registers allow
        InOut       []int    // indices passed as addresses and written back
        TupleResult int      // result registers used; more than one for tuples
        Existential []int    // indices needing metadata and a witness table
    }

The tuple-result field is a count rather than a flag because a three-element
tuple result is a different shape from a two-element one, and the generator
must know how many registers to read.

## 10. Gates

S1, scalar and tuple. Executed calls for scalar arguments, tuple arguments and
a multi-register tuple result, each differentially verified.

S2, inout. Pinned Go storage observably mutated by the callee.

S3, enums and Optional. A frozen enum round-trip, plus Optional for a scalar
payload and for a pointer-like payload, the latter proving the extra-inhabitant
path.

S4, indirect results. An aggregate result through the result register with the
buffer sized by stride; assert the buffer is untouched past stride.

S5, existentials. An existential argument with metadata and witness table
supplied, verified against the same call from Swift.

S6, negative stack-argument test. Assert the generator refuses an
eight-argument declaration rather than emitting one.

## 11. Open questions

1. Does a tuple result ever exceed the available result registers, and where is
   the cutover to an indirect result?
   **Status**: ANSWERED by B2 (2026-08-15). Exceeding 4 GPR or 4 SIMD/FP result registers forces an indirect return through `x8`, which `swiftcall` now passes (`CallIndirect`, `Plan.IndirectResult`). Measured refinement: indirection follows RESILIENCE, not size — a frozen struct and its resilient twin, both 17 bytes, go in three registers and behind one pointer respectively.
2. What is the existential container layout for a multi-word conformance, and
   does it vary with the protocol's requirements?
   **Status**: ANSWERED by T2a (2026-08-16). The 5-word opaque container (3 inline payload words, metadata, witness table) is lowered and its ownership ledger is gated; `@objc` protocols are refused by name because their existential is an object reference, not a container.
3. Are inout aggregates handled as plain addresses, or do they involve the
   value witness table?
   **Status**: ANSWERED by B4 (2026-08-15). `inout` passes an address in a GPR and is written back; `Shape.InOut` and `Plan` carry it, and it is gated together with throws.
4. What is the float and vector argument classification for mixed parameter
   lists?
   **Status**: ANSWERED by B3b/B3c (2026-08-15). `v0`-`v7` are populated and `v0`-`v3` are read back. The integer and vector files are consumed INDEPENDENTLY and each densely in argument order, so the third argument is not in general in the third register of anything.
5. Where does the stack-argument shifting attempt actually go wrong — the
   eighth slot or the ninth — and does the answer differ when self is present?
   **Status**: ANSWERED by B3d/B3e (2026-08-15). `Invoke` provides eight integer registers, eight vector registers and eight word stack slots. A stacked argument is packed to its OWN width, not to a word, so a Float or an Int32 in a stack slot is 4 bytes. The 7-word cap survives only in the low-level `Call`/`CallIndirect` entry points.

## 12. Provenance

Executed rows derive from a fourteen-probe fixture suite built with library
evolution enabled, run on macOS arm64 on 2026-08-05. The suite exercises both
direct indirect-result calls for trivial storage and adapter-backed lifecycle
for non-trivial values. See the main specification's provenance section.
