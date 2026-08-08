# Calling a property accessor

Measurement report. macOS 26.6 arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Repo `swiftgo` @ e548982.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in a file or an image, cited), or **[INFERRED]** (reasoning
from a stated premise).

This closes the gap `property-accessors-2026-08-07.md` left open. That report
read the export table and called nothing; its own "Not established" section says
so. Everything below calls.

---

## VERDICT (short)

1. The accessor suffixes are `vg`, `vs`, `vM`, `vr`, and a property's symbol
   carries its **type** where a function's carries a signature — no labels, no
   argument tuple, no trailing `F` **[PROVED]**, §1.

2. **Resilience alone decides how `self` reaches a getter, and size never
   enters.** A non-`@frozen` struct under `-enable-library-evolution` passes
   `self` as an address in `x20` at every size measured, including one word
   **[PROVED]**, §2.

3. **For a `@frozen` struct the boundary is between four words and five, and
   the small case does not use the self register at all.** `self` is *exploded
   into `x0` onwards* — not "direct in `x20`", which is what this work first
   assumed and what the compiler's own code refuted **[PROVED]**, §2.

4. A setter round-trips, for a stored and for a computed property, checked
   against Swift reading the same storage afterwards **[PROVED]**, §3.

5. **`dispatch.md` §4 is refuted for this shape.** A non-final class property's
   getter and setter thunks take their arguments in exactly the registers the
   direct entry does; the thunk touches no argument register at all
   **[PROVED]**, §4.

6. **`modify` cannot be expressed by `swiftcall`, and the gap is not small.**
   Stated plainly in §5, with what would be required. Nothing partial was
   built.

## 1. The mangling [PROVED]

`swiftmangle.MangleAccessor` and `MangleAccessorThunk` are new. The gate is
`swiftmangle.TestMangleAccessorAgainstCompiler`, which compiles a fixture with
`-enable-library-evolution`, reads `nm -gU`, and requires **string equality**
against the compiler's own export table — never a demangler round trip, because
two strings can demangle alike while only one resolves and `dlsym` takes the
string. `swift demangle` is used only to key the table by the declaration the
compiler says each symbol names; nothing is asserted about its output.

A property's accessor symbol is

    $s <context> <name> <type> v <letter>

with the same context encoding a method uses. There is no label section, no
argument tuple and no trailing `F`; the property's *type* stands where a
function's signature stands. `ap.St.a.getter : Swift.Int` is `$s2ap2StV1aSivg`.

| accessor | letter | measured symbol |
|---|---|---|
| getter | `vg` | `$s2ap2StV1aSivg` |
| setter | `vs` | `$s2ap2StV1aSivs` |
| modify | `vM` | `$s2ap2StV1aSivM` |
| read | `vr` | `$s2ap2StV4coroSivr` |

Two entry-point markers, on the same base:

| entry point | suffix | measured symbol |
|---|---|---|
| dispatch thunk | `Tj` | `$s2ap2ClC11overridableSivgTj` |
| method descriptor | `Tq` | `$s2ap2ClC11overridableSivgTq` |

The property descriptor is `vpMV` and is *not* an accessor; the gate's symbol
filter excludes it deliberately, since mangling it as one would produce a
name that resolves to something uncallable.

Three facts about which accessors exist, from the same export table:

- `public let` exports **only** `vg` **[PROVED]**. No setter, no modify.
- A property declared `{ _read _modify }` exports `vg`, `vs` **and** `vM`
  alongside `vr` **[PROVED]**. Refusing the coroutines therefore does not
  refuse the property: the synthesised getter and setter are there, and §5
  calls one.
- A non-`final` class property exports the thunk and the method descriptor and
  **no direct accessor symbol at all** **[PROVED]** — `dlsym` for the direct
  name fails, which `swiftcall.TestAccessorClassDispatchThunk` asserts. A
  generator that mangles the direct symbol for such a declaration gets nothing
  to call, which is the safe direction.

## 2. Where `self` travels [PROVED]

`swiftcall.TestAccessorGetterSelfConvention` bisects a family of structs of
one to five `Int` fields, in a resilient and a `@frozen` version, and calls
every field's getter. Field weights are distinct powers of ten, so a getter
reading a neighbouring field is a wrong number rather than a plausible one, and
none of them can be confused with an address.

The discriminator is two calls that differ only in what the argument registers
hold, both with the value's address in `x20`, so neither can dereference
anything wild. Zeroed argument registers: a getter reading `self` out of `x20`
still answers with the field, one expecting `self` in `x0` onwards answers
zero. Filled argument registers: the exploded convention answers correctly. A
getter that answers neither way fails the test rather than being guessed at.

| type | `@frozen` | words | where `self` arrives |
|---|---|---|---|
| `AccS1` | no | 1 | address in `x20` |
| `AccS2` | no | 2 | address in `x20` |
| `AccS3` | no | 3 | address in `x20` |
| `AccS4` | no | 4 | address in `x20` |
| `AccS5` | no | 5 | address in `x20` |
| `AccF1` | yes | 1 | exploded into `x0` |
| `AccF2` | yes | 2 | exploded into `x0`–`x1` |
| `AccF3` | yes | 3 | exploded into `x0`–`x2` |
| `AccF4` | yes | 4 | exploded into `x0`–`x3` |
| `AccF5` | yes | 5 | address in `x20` |

**The boundary the prior report was looking for is at four words, and only for
a `@frozen` type.** For a resilient type there is no boundary: it is indirect
at one word and stays indirect. The prior fixture was 32 bytes and resilient,
so it sat on neither side of anything — it would have measured "indirect" at
any size.

The correction that matters most is the *shape* of the small case. This work
began by assuming that a small `self` would arrive in the self register as a
value, and wrote a probe that could only distinguish "the field" from "the
pointer". `AccF1` answered neither, and the compiler's own code says why
**[READ, `otool -tV` on the fixture]**:

    _$s12swiftfixture5AccF1V1aSivg:   ret            ; self is x0; a is x0
    _$s12swiftfixture5AccS1V1aSivg:   ldr x0, [x20]  ; self is the address in x20
    _$s12swiftfixture5AccF5V1aSivg:   ldr x0, [x20]

A loadable `self` is exploded across the *ordinary argument registers* and
`x20` is not read. A generator that put a small struct's `self` in the self
register would be wrong for every `@frozen` type, and the error is silent:
`x20` would hold a value nothing reads and `x0` would hold whatever was left
there.

The layout `AccF*` is written with is not assumed. `TestAccessorFrozenLayout`
proves it out of Swift's own setters: a setter's `self` is `inout` and so is an
address whatever the getter's convention is, so each setter writes at its own
offset and the word it lands on is the field's position.

`TestAccessorAgainstSwiftsOwnValue` then compares the getter reached from Go
against the same property read by a Swift function that never touched an
accessor symbol. A Go-side constant would only prove that two pieces of Go
agree.

## 3. The setter round-trips [PROVED]

A setter takes `newValue` in `x0` and `self` as an address in `x20`, at every
size, resilient or frozen — `self` is `inout` and so is never exploded
**[PROVED]**.

`TestAccessorStoredSetterRoundTrip` sets `AccS3.c` on a resilient struct and
reads it back through `swiftaccxReadS3c`, a Swift function. It also asserts the
neighbouring fields are untouched: writing the right value to the wrong word is
the failure a single-field check misses.

`TestAccessorComputedGetterAndSetter` does the same for a computed property
whose getter is `base * 3` and whose setter is `base = newValue * 5`. The
asymmetry is the point: a setter fed the raw word, or a getter reading the
wrong field, gives a number that is not a multiple of the other's factor. The
mutation that replaces the expected `newValue*5` with `newValue` goes red.

## 4. The dispatch thunk [PROVED]

`dispatch.md` §4 says "a thunk may take arguments indirectly where the direct
entry takes them in registers ... That assumption must be measured, not
reasoned about." Measured, and **refuted for this shape**.

`TestAccessorClassDispatchThunk` constructs an `AccClass`, calls
`open.getter`'s thunk with the register convention and compares against Swift
reading the same property, then calls `open.setter`'s thunk with `newValue` in
`x0` and confirms the mutation through Swift. Both agree. The final property
`sealed`, whose direct accessor symbol does exist, is called the same way and
also agrees, so the two entry points are being compared on one class where
nothing else differs.

The image says why **[READ, `otool -tV`]**:

    _$s12swiftfixture8AccClassC4openSivgTj:
        stp x29, x30, [sp, #-0x10]!
        mov x29, sp
        ldr x8, [x20]        ; isa
        ldr x8, [x8, #0x60]  ; the vtable slot
        blr x8
        ldp x29, x30, [sp], #0x10
        ret

The thunk reads `x20`, indexes the class metadata and branches. It touches no
argument register and no result register, so it is convention-transparent by
construction for any shape whose arguments are already in registers.

Scope, honestly: this is one `Int`-typed property on one non-generic class. It
does **not** license the general claim that thunks are transparent. A thunk for
a declaration whose arguments are themselves resilient, or that needs
metadata, is unmeasured, and §4's warning stands for those.

## 5. `modify`: refused, and why [PROVED that it resolves; INFERRED that it cannot be driven]

**`swiftcall` cannot express a yield-once coroutine, and no partial
implementation was attempted.**

The `vM` symbol resolves — `TestAccessorCoroutineIsNotCallable` asserts that,
so the refusal is a decision rather than a symbol that happens to be missing.
Its continuation does not. The compiler emits the resume point as
`<symbol>.resume.0`, a **local** symbol (`nm` type `t`, not `T`) **[PROVED]**;
the test asserts `dlsym` for it fails, and will go red if a future compiler
exports it.

The entry point returns the resume address in `x0` and the yielded pointer in
`x1` **[READ, `otool -tV` on `AccCoro.r.modify`]**, so a caller could in
principle obtain the continuation without naming it. Three things stand between
that and a working call, and only the first is small:

1. `swiftcall.Result` exposes `R1`–`R3`, so the pair is readable today. This
   part is not the problem.
2. The yield-once convention (`swiftcorocc`) is not the C convention the
   trampoline implements. The callee's frame is caller-provided and lives in a
   register the trampoline neither sets nor preserves across the two calls, and
   the continuation must be entered with that state intact. The trampoline
   marshals arguments into `x0`–`x7`, `v0`–`v7`, `x20` and `x8` and returns; it
   has no notion of a call that must be resumed **[INFERRED, from the
   trampoline's own register set in `swiftcall_darwin_arm64.s` and `.go`]**.
3. The yield opens an exclusive access scope that stays open until the
   continuation runs. A Go caller that failed to resume — because a panic
   unwound, or because the goroutine was descheduled and the value mutated —
   would leave Swift's exclusivity state inconsistent, and that failure is
   silent.

**What would be required**, if it is ever wanted: a second trampoline entry
implementing the coroutine convention, a `swiftcall` type owning the
continuation and the frame between the two calls, and a discipline that
guarantees resumption — which in Go means the yielded window cannot span
anything that can panic or block. That is a subsystem, not a flag.

**Use the getter and the setter instead.** §1 establishes that they are always
emitted, including for a property declared with only `_read` and `_modify`, and
`TestAccessorCoroutineIsNotCallable` calls `AccCoro.r`'s getter and gets the
right answer. The semantic difference is real — get-modify-set copies where
`modify` yields in place — but it is expressible and the coroutine is not.

`vr` (`_read`) is the same shape and gets the same verdict; it was not called
either.

## 6. Mutation record

Every test above was mutation-tested: the code it covers was broken and the
test confirmed red. The mutation was grepped back out of the file before the
result was believed, because a botched edit that never applied makes an
untested guard look tested.

| # | mutation | result |
|---|---|---|
| 1 | `Get` letter `g` → `G` | RED |
| 2 | thunk suffix `Tj` → `Tq` | RED |
| 3 | drop the type encoding from the symbol | RED |
| 4 | `Modify` letter `M` → `m` | RED |
| 5 | `AccF4` expected exploded → indirect | RED |
| 6 | `AccF5` expected indirect → exploded | RED |
| 7 | `AccS1` expected indirect → exploded | RED |
| 8 | round trip calls the getter instead of the setter | RED |
| 9 | thunk called with a zero self register | RED |
| 10 | frozen layout probe writes only the first field | RED |
| 11 | computed setter expected to store the raw word | RED |

## 7. What remains unmeasured

- **Every property type but `Int` and `Bool`.** A property whose type is
  itself resilient, or a `String`, or an optional, has an unmeasured accessor
  convention. The `@frozen` explosion in §2 is measured only for trivial
  word-sized fields; a struct mixing integer and floating-point fields explodes
  across two register files, and that split is not measured here.
- **`self` for a `@frozen` struct larger than four words but non-trivial**, and
  more generally the interaction of the explosion with a non-trivial (retained)
  field, where ownership of the exploded copy becomes a question.
- **Thunks for anything but the shape in §4.** See the scope note there.
- **`unsafeAddress` accessors**, which the prior report found printed in a
  `.swiftinterface` and which have neither a mangling nor a verdict here.
- **Class property accessors on a generic or resilient-superclass class**,
  where the vtable slot the thunk indexes is not a fixed offset.
- **`x86_64`.** Nothing here was run on anything but arm64.
