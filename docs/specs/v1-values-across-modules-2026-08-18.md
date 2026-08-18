# V1 — resilient aggregates, ownership, and default arguments

2026-08-18, DEV only. Evidence tags: `[PROVED]` = a command in this document
produces it on the named host; `[READ]`; `[INFERRED]`.

F2 classified the two CoreAI model-construction routes and found the async ABI
was no longer what blocked them. What remained was **values**: a foreign
module's types, two or four resilient aggregate arguments, and one or three
default arguments. This slice is those values.

**This record was written after the fact, by the session, not by the slice's own
Land stage — which completed its code and its release commands but never wrote
its record.** Every claim below is sourced from that stage's measured output or
re-verified locally; where I could not verify something myself it says so.

## Host and scope

`[PROVED]` DEV: macOS 26.6.1, plain arm64 (not arm64e), `swiftc` 6.3.3
(swiftlang-6.3.3.1.3), go1.26.3, SDK 26.5.

`[PROVED]` **H27 was unreachable at both ends and nothing ran on it.** Probed
twice — 03:43:31 and 03:52:41 PDT — both `ssh: connect to host 10.0.76.103 port
22: Operation timed out`. This is the **third consecutive slice** (A1, F2, V1)
in which it never answered. No CoreAI symbol was resolved, no route called, and
no CoreAI gate ran, passed, or is claimed.

## The control, reported before any result

`[PROVED]` `./driver control` prints `control sumSix(1..6)=91 oracle=91 AGREE`
— the hand-written caller and `ResLib.oracleSumSix()` agree on a declaration
with no aggregate anywhere. The **null control** in the same run prints
`null-control sumSix(6..1)=56 oracle=91 DISAGREE(good)`: the same harness with
arguments rotated produces a different number, so it can tell a right call from
a wrong one.

`[PROVED]` **A same-module fixture measures nothing.** The identical source
compiled into one module without `-enable-library-evolution` passes the same
`Res17` in x0/x1/x2 at a compile-time-constant stack offset, with no metadata
accessor, no `chkstk`, no value witness and **no destroy call**. Same
declarations, entirely different ABI. This is the trap the briefs have warned
about for several slices; it is now a measured fact rather than a warning.

## 1. Indirection is a property of resilience, not of size

`[PROVED]` A resilient aggregate argument travels as the **address of storage
the caller owns**, in exactly one ordinary integer argument register — never
the value, never a register pair.

`[PROVED]` The controlled variation is the point. `Fro17` is `@frozen` with
byte-identical fields and identical size 17 / stride 24 / align 8, and it goes
in **three registers with no allocation at all**. The compiler even merged
`takeFro17`'s body with a function taking three scalars — the sharpest possible
statement that a frozen 17-byte aggregate *is* its three scalars.

`[READ]` Returned rather than passed, the same value uses **x8**, the indirect
result register. In the async form the order is `x0` = indirect result buffer,
`x1` = the `@in_guaranteed` aggregate, `x2` = the Int — F2's "x0 leading, every
declared argument shifts up one" holds with an aggregate in the mix.

## 2. The convention comes from the declaration, not the type

`[READ]` From `-emit-sil`, verbatim: a plain parameter and a `borrowing` one
are `@in_guaranteed`; only `consuming`/`__owned` is `@in`.

`[PROVED by run]` With a deinit that counts:

| case | after call | after caller destroy |
|---|---|---|
| `@in_guaranteed` | `deinits=0` | `deinits=1` |
| `borrowing` | `deinits=0` | `deinits=1` |
| `@in` (consuming) | `deinits=1` | caller does not destroy |

**The totals are both one; only the instant distinguishes them.** A binding
that gets this wrong either double-frees or leaks, and the count is the only
thing that shows which.

`[READ]` **Storage ownership and value ownership are separate.** Even for
`@in` the caller still owns the memory: the async caller deallocates the
argument storage but never runs the destroy witness, while its
`@in_guaranteed` twin runs the witness *and then* deallocates. `consuming`
moves the value's destroy to the callee; it does not move the allocation or
the free.

`[READ]` The modifier is load-bearing in the symbol: `consuming` inserts `n`
before the `F`, so a mangler that ignores it emits a name that does not
resolve.

## 3. The mistake is loud in one direction and silent in the other

`[PROVED by run]` Passing a resilient callee three words the way a frozen one
is passed → **SIGSEGV**, rc=139. Passing a frozen callee an address the way a
resilient one is passed → **no crash and a plausible wrong answer**,
`takeFro17(addr)=4806252953600 want=123`.

`[INFERRED]` Only an oracle comparison catches the second. A gate that watched
for a fault would report the silent direction as a pass.

## 4. Foundation.URL, constructed from Go

`[PROVED]` A generated binding builds a `Foundation.URL` naming a file path and
reads a property back, checked against Swift's own answer for the same path in
the same run, with ownership balanced in both directions. Foundation is present
on DEV, so this is a real gate and not a skip — unlike every CoreAI gate this
session.

## Changed expectations

Nothing was deleted. Verified by me against `HEAD`: ledger total **unchanged at
680**, no identity added or removed, and exactly **one** verdict flip.

* `swiftgen/testdata/swiftfixture.ledger.json`: index 570,
  `swiftfixture.ext:E1xHost.e1xOverloaded:a=Swift.Int#false:s=Swift.String#false->Swift.Int`,
  moves **refused → accepted**.
* `TestE1OverloadSetBindsBothSignatures`: the assertion that the third
  `e1xOverloaded` signature is ABSENT becomes the assertion that it is PRESENT.
* The receiver-refusal count for *"method of extension E1xHost is ambiguous or
  unsupported"* goes **1 → 0**. The entry is **kept at zero rather than
  removed**, so a later change reintroducing the refusal is a diff here rather
  than a silent reappearance.
* `swiftgen/testdata/f0/f0-selection.json`: three identities lose a repeated
  module qualifier (`CryptoKit.SHA256.CryptoKit.Digest` →
  `CryptoKit.SHA256.Digest`).
* Two mutation-manifest anchors **tightened**. The old ones matched lines every
  String reader in every generated package contains, so they identified a span
  far wider than the defect they name.
* `swiftgen/drift_darwin_test.go`: the walk now skips `.claude` and `scratch`.
  See below — this one is the session's, not the slice's.
* `docs/specs/f2-coreai-async-route-2026-08-17.md`: three sentences updated in
  place with dated notes, nothing removed.

## Two latent defects found while here

`[PROVED]` The receiver emitter hardcoded an `int` result. A `Bool` method
emitted code that **did not compile**; a `Double` method would have compiled
and been **wrong**. Now per-type.

`[PROVED]` The drift gate walks the filesystem for generated packages. Once a
concurrent workflow ran in `.claude/worktrees` it found **eight** instead of
two and reported another agent's half-finished copy as this tree's drift. Both
`.claude` and `scratch` are in `.git/info/exclude`, so nothing under them can
be committed output, which is what the gate is about. This was introduced by
the session's own worktree change, not by V1, and is recorded here because it
is the first defect this repository has had that only exists while two agents
work at once.

## What this does not do

* **No fixture section was added.** The brief asked for one-aggregate and
  four-aggregate declarations and a defaults-of-every-kind section in
  `internal/fixture/fixture.swift`; the equivalents were built as
  temp-directory modules instead. The measurements stand; the fixture does not
  carry them, so they are not exercised by the standing suite.
* **No default value is materialized.** The expression is recorded and the
  refusal names the unresolvable generator symbol. For `.default` the value is
  reachable — the generator is a one-call forwarder to an exported getter — but
  nothing calls it.
* **The stride-versus-size tooth did not land, as a null result.** No admitted
  type in reach can show the confusion: `Foundation.URL` is size 16 / stride
  16, and every other candidate likewise has size equal to stride. A tooth that
  cannot distinguish the defect it names would be decoration.
* **No async aggregate was run.** The compiler's async caller allocates a
  resilient aggregate from the task allocator before the callee's frame and
  frees it LIFO in a resume funclet. That is read and never run — and it is
  exactly the shape both CoreAI routes need.
* **`swiftmangle.Init` still cannot spell a foreign-extension initializer.** It
  has no `NominalModule`. Measured, recorded as a new blocker, not fixed. This
  is what `AIModel.init(contentsOf:options:)` needs.
* **Nothing on arm64e**, and nothing on a host with CoreAI.
