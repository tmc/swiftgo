# Bool inout storage and writeback after a Swift throw

Measured on 2026-09-13 with Swift 6.3.3, MacOSX26.5 SDK, arm64, starting
from swiftgo b379dee. This is a bookmark-initializer prerequisite, not a
claim that URL bookmark methods now bind.

## Contract

An `inout Bool` argument is one integer-register address of one initialized
byte. The caller copies false as 0 and true as 1 into a pinned byte buffer;
the callee reads and writes that byte. The generated binding copies its low
bit back into the Go `bool` once the native call finishes. Nil caller storage
is rejected before invoking Swift. Integer inout parameters continue using
pinned machine-word buffers. Resilient values continue passing their existing
owned storage in place, without duplicating their payloads.

A Swift throw does not invalidate an inout argument. The pointee was already
initialized before the call. A function can update it and then throw, and the
caller observes the update alongside the error. Therefore scalar writeback
runs after successful `Plan.Execute`, before the separate Swift-error check
can return. A call-plan failure still cannot trigger writeback.

The earlier `swiftgen/emit_shape.go` skipped copyback on a throw by treating
initialized inout storage like an uninitialized indirect result. That analogy
was false. The new native test reproduces it on the previously admitted Int
path: Swift increments 3 to 10 and throws; the old Go binding returned the
error and left 3. Its generated `TestDifferential` passed because its catch
expression rendered only `threw`. The named `TestScalarWriteback` failed.
The corrected binding preserves 10 and the error.

## Native qualification

```
TMPDIR=$HOME/tmp go test ./swiftgen -run '^(TestScalarInOutThrowWriteback|TestBoolInOutCopyback)$' -count=1 -v
TMPDIR=$HOME/tmp go test ./swiftinterface -count=1
```

`TestBoolInOutCopyback` compiles a fresh Swift library, checks the compiler IR
for a one-byte dereferenceable Bool pointee and byte stores, generates the Go
bindings, and executes three named gates without skips:

- `TestDifferential` compares generated calls with independently compiled Swift.
- `TestScalarWriteback` reads Int state after success and after mutation then throw.
- `TestBoolWriteback` covers both initial Bool states on success and on mutation
  then throw, all four assignment transitions, neighboring Bool fields, and
  two nil-storage guards.

Three disposable generated-code mutants must fail `TestBoolWriteback` by a
named semantic mismatch: omit copy-in, omit copyback, or copy back only on
success. Compiler errors and crashes do not qualify as caught semantic faults.
The scalar baseline failure and corrected run are retained separately.

Bool admission covers synchronous top-level Void calls only. Int8, Double
and Optional Bool stay refused. Owned-result compositions and receiver initializers
retain their separate inout admission boundaries; static calls stay refused.

## Bookmark stack re-derived

The SDK's `URL.writeBookmarkData(_:to:)` takes guaranteed Data directly in two
integer words and a guaranteed URL storage address, then reports a possible
Swift error. Data is not passed by the URL-style resilient-value pointer route.
The call requires a direct Data argument recipe plus plain URL argument
construction and a filesystem side-effect witness.

`URL.init(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)` takes:

- Data in two integer words;
- imported `NSURL.BookmarkResolutionOptions` in one integer word;
- the address of an initialized Optional URL buffer;
- an address to one Bool byte;
- an indirect initialized URL result on success and Swift error on failure.

The current slice qualifies the Bool storage and throw-copyback prerequisite.
It does not admit Data arguments, bookmark option values, throwing initializer
composition, or any complete URL bookmark API. Those need their own native
success/failure, stale-state, ownership and filesystem witnesses.

## Census and integration

Fresh Foundation census remains 6736 rows, 668 accepted, 6068 refused at the
b379dee baseline. No Foundation row is newly accepted by this prerequisite.
No refusal text was rewritten. Existing broad refusal descriptions remain
legacy classifier wording; the measured Bool exception is the explicit scope
entry and the native contract above.

Root integration owns regenerated packages, broad generator/census gates and
site updates. This record does not report those pending integration gates as
passed.

The binder independently restricts lowered Bool inout shapes to top-level Void calls. `TestBoolInOutBindingScope` checks a positive Void control and scalar/Bool result negatives even when classifier admission is supplied. Same-module Bool aliases currently have no parameter lowering and gain no admission.
