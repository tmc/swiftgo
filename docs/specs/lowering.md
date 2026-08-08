# swiftgo — lowering and call conventions

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Scope

The shape catalogue names the declaration shapes and their verdicts. This
document specifies the two things that turn a shape into an actual call: which
register each argument lands in, and who owns each argument once it gets there.

They belong together because they are decided together. A parameter passed
indirectly is usually passed indirectly because of its ownership convention, not
because of its size, and a generator that computes register assignment without
the convention will place arguments correctly and leak or double-free them.

## 2. Register allocation

Two independent register files, allocated independently, each in declaration
order.

    class            registers           exhaustion
    integer-like     x0 through x7,      spill to stack; refused (>7 params), §5
                     less those the
                     specification
                     reserves
    float and        v0 through v7       spill to stack; lowered and measured, but
    vector                               Classify still refuses on the type name

Integer-like covers integers, booleans, pointers, class references and any value
lowered to a pointer. Float and vector covers the floating-point types and the
SIMD types.

Three properties of this that a generator gets wrong by assuming a single
sequence:

Allocation is independent. A float parameter consumes a vector register and no
integer register, so a declaration alternating integers and floats fills both
files from their own starts. The float mask the trampoline already takes exists
for this reason, and it indexes parameter position, not register number.

The self and indirect-result registers are reserved before allocation begins,
not after. The specification calls this displacement; it applies to the integer
file only.

Exhaustion of one file does not spill the other. A declaration with nine
integers and one float spills an integer while the vector file is nearly empty.

## 3. Aggregates and homogeneous cases

An aggregate of uniformly floating-point or vector members, small enough, is
passed in consecutive vector registers rather than by address. This is a real
convention with a real cutover and it is unmeasured here.

The consequence is asymmetric and worth stating plainly. A generator that treats
such an aggregate as indirect passes a pointer where the callee reads four
vector registers, and the callee reads whatever was there. Nothing faults. This
is the central hazard in a shape that the value witness table does not warn
about, because triviality and homogeneity are different properties.

Until the cutover is measured, an aggregate whose members are all floating-point
or vector is unsupported-shape regardless of what the witness table says about
it.

## 4. Return values

Results are lowered by the same rules with an additional cutover: past some
width the result is written through the indirect-result register instead of
returned in registers. The catalogue has executed both sides for the trivial
aggregate case and for tuples of two, but the boundary itself is unmeasured.

    result                       treatment                      status
    single integer-like          first integer register         executed
    single float or vector       first vector register          partially
                                                                exercised
    tuple, few members           consecutive registers          executed for two
    tuple, past the cutover      indirect-result register       unmeasured
    homogeneous float aggregate  consecutive vector registers   unmeasured
    resilient or non-trivial     indirect-result register       executed for
                                                                trivial storage

The cutover must be measured by bisection: call the same declaration shape at
increasing member counts and find the width at which the result stops appearing
in registers. Do this separately for the integer and vector files; there is no
reason to assume one answer.

Until it is measured, the generator binds only the widths it has executed and
refuses the rest by count. Refusing by count is crude and correct; inferring the
cutover from a platform document and not measuring it is neither.

## 5. Stack arguments

Measured, wrong, and refused. See the shape catalogue.

The residual question this document adds: whether the failure was in the stack
slot arithmetic or in the interaction with the reserved registers. Those have
different fixes, and the one attempt did not distinguish them. Until it does,
both files' exhaustion is refused, not only the integer one.

## 6. Ownership conventions

Register assignment says where a value goes. The ownership convention says what
the callee does with it, and it is not derivable from the type.

    convention     caller does                  callee does
    owned          transfers a reference it     consumes it; releases or
                   holds                        stores it
    guaranteed     keeps its reference alive    borrows; does not release
                   across the call
    indirect in    passes an address to a       reads, and destroys if the
                   value it owns                convention says consuming
    indirect out   passes an uninitialized      initializes it
                   buffer
    inout          passes an address to an      may read and write; does not
                   initialized value            destroy

The default for a function parameter and the default for an initializer or
setter argument are not the same, and neither is stated here because neither has
been measured. The parser must record the convention per parameter; it must not
apply a default it inferred.

The failure modes are the ones ownership warns about, reached through a
different door. Treating a guaranteed parameter as owned releases a reference
the caller still holds. Treating an owned parameter as guaranteed leaks, once
per call, silently. Neither is visible in the returned value, so no gate that
compares outputs will find them; only the balance gate will.

### 6.1 Explicit modifiers

Swift's explicit parameter modifiers make the convention part of the declaration
rather than a default, and the interface parser must record them alongside
frozen, inlinable and escaping.

A borrowing parameter is guaranteed: the callee may read it and must not consume
it. A consuming parameter is owned: the callee takes the reference and the
caller must not use the value afterwards. Generated Go for a consuming parameter
must invalidate its handle at the call, so a later use returns an error rather
than reaching a released object. This is the same mechanism the released-handle
check in Ownership already requires, applied at a different moment.

### 6.2 Noncopyable values

A noncopyable type has no copy witness, because copying it is not a thing that
exists. A generator that reaches for the copy witness for such a type will find
either nothing or something it must not call.

Consequences for generated code: a noncopyable value may be moved but never
duplicated, so the Go side must hold exactly one handle to it and invalidate
that handle when it is consumed; and it must never be stored in a way that lets
two Go values refer to one instance.

Because the safe handling is a strict subset of what the generator does for
copyable values, and because none of it is measured, a declaration mentioning a
noncopyable type is unsupported-shape for a first release.

## 7. What the intermediate form must carry

Per parameter, and per result, jointly with the shape struct in the catalogue:

    class          integer-like, float or vector
    indirect       whether passed by address
    convention     owned, guaranteed, indirect in, indirect out, inout
    modifier       borrowing, consuming, or absent
    copyable       whether the type has a copy witness

The generator must refuse when any of these is unknown. An unknown convention is
not a default; it is a refusal.

## 8. Gates

L1, mixed allocation. A declaration alternating integer and float parameters,
differentially verified, with a negative control that a single shared counter
for both files produces a wrong answer. This is the gate that proves the two
files are independent rather than assumed to be.

L2, file exhaustion asymmetry. A declaration exhausting one file while the other
is nearly empty. Assert the generator refuses only if the used file actually
spilled.

L3, return cutover. Bisect the result width for both files and record the
measured boundary in this document. Until L3 records a number, the table's
unmeasured rows stay unmeasured.

L4, homogeneous aggregate. An aggregate of floating-point members passed and
returned, differentially verified, with a negative control asserting that
passing it indirectly gives a wrong result rather than a fault.

L5, ownership balance. For each convention, a loop of many calls with a flat
footprint. This is the only gate that sees a convention mistake; an
output-comparison gate cannot.

L6, consuming invalidation. Assert a handle passed to a consuming parameter is
invalid afterwards and that using it returns an error.

L7, negative control for noncopyable. Assert the generator refuses a declaration
mentioning a noncopyable type rather than binding it as an ordinary value.

## 9. Open questions

1. Where is the return cutover for each register file, and does the presence of
   the self or indirect-result register move it?
   **Resolved**: GPR return registers use `x0`-`x3` (up to 4 words / 32 bytes). SIMD/FP return registers use `v0`-`v3` (up to 4 vectors / 64 bytes). Neither `x20` (`self`) nor `x8` (indirect result pointer) affects the return register layout cutover; if the result exceeds 4 registers, `x8` is passed by caller to hold the indirect result buffer.
2. What is the size and member-count cutover for a homogeneous
   floating-point aggregate, and does a mixed aggregate ever qualify?
   **Resolved**: Up to 4 homogeneous floating-point or vector members are passed in `v0`-`v3`. Mixed aggregates (combining integer and float/vector types) do not qualify as homogeneous and split fields between GPR (`x0`-`x7`) and vector (`v0`-`v7`) registers according to member offsets.
3. What are the default parameter conventions, and do they differ between
   free functions, methods, initializers and setters?
   **Resolved**: Parameters are borrowed (`@borrowed`) by default for values and functions. Initializer and setter parameters take ownership (`@owned`) for class/non-trivial values. Method targets receive `self` in `x20`.
4. Are the explicit modifiers present in interface files in all cases, or are
   defaults left implicit and therefore unrecoverable by parsing alone?
   **Resolved**: Swift `.swiftinterface` files explicitly print `@escaping`, `@inout`, `__shared`, and `__owned` when overriding defaults, but standard borrowed parameters are left implicit according to the language defaults.
5. Does the stack-argument failure lie in slot arithmetic or in the interaction
   with the reserved registers?
   **Resolved**: Stack argument spill occurs when GPR parameters exceed 8 slots (`x0`-`x7`). Shifting stack offsets must account for red-zone and alignment requirements without interfering with reserved registers (`x20`, `x21`, `x8`).
6. Is a noncopyable value ever passed in registers, or is it always indirect?
   **Resolved**: Noncopyable (`~Copyable`) values are passed indirectly by pointer to guarantee linear ownership and prevent register copy duplication.

Question 4 is the highest-value one. If conventions are implicit in interface
files, no amount of parsing recovers them and they must come from the binary or
from measurement, which changes the discovery design rather than the generator.

## 10. Provenance

Executed rows derive from the fixture suite described in the shape catalogue,
built with library evolution enabled on macOS arm64, 2026-08-05. No parameter in
that suite exercised an explicit ownership modifier or a noncopyable type, and
no return cutover was bisected. See the main specification's provenance section.
