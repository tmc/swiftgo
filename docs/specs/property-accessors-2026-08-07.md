# Stored versus computed properties in a `.swiftinterface`

Measurement report. macOS 26.6 arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Repo `swiftgo` @ 81373aa.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in the Swift sources, cited file:line), or **[INFERRED]**
(reasoning from a stated premise).

---

## VERDICT (short)

Two beliefs this project was carrying are wrong, and a third question turns out
not to matter.

1. **`_read` and `_modify` are printed into a `.swiftinterface`** **[PROVED]**.
   The standing claim that they are never printed is false. So
   `VerdictAccessorCoroutine` — declared at `swiftinterface.go:31` and never
   assigned anywhere — is not dead by construction. It describes a shape that
   really occurs, and the defect is that nothing assigns it.

2. **A `.swiftinterface` *does* separate a bare stored property from one with
   accessors** **[PROVED]**, contrary to the assumption that `AbstractAccessors`
   erases the distinction. What it erases is finer than that: see §1.

3. **The distinction has no consequence for binding, because under
   `-enable-library-evolution` a stored property is reached through the same
   accessor symbols as a computed one** **[PROVED]**. There is no direct field
   access to be had, so "is this stored?" is a question whose two answers lead
   to the same code.

The axis that *does* change the generated call is a different one:
struct-or-`final` (a plain accessor symbol) versus non-`final` class property
(a dispatch thunk plus a method descriptor) **[PROVED]**, §2.

## 1. What the interface prints [PROVED]

Compiled with `swiftc -emit-module -emit-module-interface
-enable-library-evolution`:

| declared as | printed as |
|---|---|
| `public var stored: Int` | `public var stored: Swift.Int` — bare |
| `public var computed: Int { return … }` | `{ get }` |
| `public var rw: Int { get set }` | `{ get set }` |
| `public let constant: Int` | `public let constant: Swift.Int` — bare |
| `public var observed: Int = 0 { didSet {} }` | `{ get set }` |
| `public var willObserved: Int = 0 { willSet {} }` | `{ get set }` |
| `public private(set) var restricted: Int = 0` | `{ get }` |
| `public var addr: Int { unsafeAddress {…} }` | `{ unsafeAddress }` |
| `public lazy var lazyC: Int = 42` | `{ get set }` |
| `public var coro: Int { _read {…} _modify {…} }` | `{ _read _modify }` |

Three of these are worth naming.

**`_read` and `_modify` print verbatim.** This is the correction that matters
most, because it is the one that changes what the classifier must do. A
declaration whose only accessors are coroutines is visible in the interface and
must be refused by name rather than being assumed impossible.

**`unsafeAddress` prints too**, so addressors are a third accessor family the
parser will meet and currently has no verdict for.

**The errors run in the safe direction.** `observed`, `restricted` and `lazyC`
are all *stored*, and all three print with an accessor block that makes them
look computed. Nothing in this table goes the other way: no computed property
printed bare **[PROVED, for these shapes]**. So a parser that treats "bare means
stored" will over-refuse rather than mis-accept, which is the direction spec
§3.2 asks for.

## 2. Why the distinction does not reach the generated code [PROVED]

`nm -gU` on the same module built as a resilient dylib, demangled. `T.plain` is
the bare stored property; `T.observed` is the one that printed as `{ get set }`:

```text
T qq.T.plain.getter : Swift.Int          T qq.T.observed.getter : Swift.Int
T qq.T.plain.setter : Swift.Int          T qq.T.observed.setter : Swift.Int
T qq.T.plain.modify : Swift.Int          T qq.T.observed.modify : Swift.Int
S property descriptor for qq.T.plain     S property descriptor for qq.T.observed
```

The export sets are identical in shape. A stored property in a resilient module
has no offset a caller may use; it has a getter, a setter and a `modify`
coroutine, exactly as a computed one does **[PROVED]**. Note also that `modify`
is emitted for a stored property that never mentioned a coroutine — the
coroutine accessor is not an opt-in the author makes, it is part of the
resilient lowering.

The real fork is class dispatch:

```text
T qq.C.finalC.getter : Swift.Int                       <- final: direct symbol
T dispatch thunk of qq.C.storedC.getter : Swift.Int    <- non-final: thunk
S method descriptor for qq.C.storedC.getter
```

`C.finalC` and the struct properties get a plain accessor symbol. `C.storedC`,
a non-`final` class property, gets a dispatch thunk and a method descriptor
instead, because a subclass may override the accessor **[PROVED]**. That is the
distinction a generator has to make, and it is *not* the stored/computed one.

## 3. What this licenses

**Recommended, in order:**

1. **Assign `VerdictAccessorCoroutine`.** It is currently declared and never
   used, which makes the classifier look like it handles a case it does not
   examine. A declaration printing `_read` or `_modify` as its only accessors
   must receive it. Add `unsafeAddress`/`unsafeMutableAddress` to the same
   refusal or give them their own.

2. **Stop citing "cannot distinguish stored from computed" as the reason for
   refusing `KindVar`.** The premise is false (§1) and, more importantly,
   irrelevant (§2). If `KindVar` is to be refused, the honest reason is that
   nothing yet mangles or calls an accessor symbol — which is a tooling
   statement with an expiry date, not a property of the format.

3. **When property support is built, fork on `final`-or-struct versus non-final
   class**, per §2.

**Not established:**

- **No accessor was called.** This report reads the interface and the export
  table; it does not `dlsym` an accessor and invoke it. The getter's convention
  for a resilient struct `self` (direct in registers versus indirect) is
  unmeasured, and `T` in the fixture is 32 bytes, right at the boundary where
  that choice changes.
- **`modify` was not called.** It is a coroutine with a yield-once convention
  that `swiftcall` cannot express at all.
- The §1 table is a survey of the shapes I wrote, not a proof that no computed
  property ever prints bare. The claim in §1 is scoped to these shapes.
