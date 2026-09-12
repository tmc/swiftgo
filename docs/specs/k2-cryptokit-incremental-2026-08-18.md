# K2 — CryptoKit, incrementally, from Go

Slice K2. The first call swiftgo makes that **computes**.

Every framework call this project had made before it *read* a value the
framework already held: `deviceArchitectureName`, `AIModelCache.default`,
`byteCount`. K1's own gate needed a family of eighteen Int-returning
declarations for exactly that reason — a compile-time constant compared against
Swift is a comparison two wrong implementations can pass together.

This one runs an algorithm over bytes Go supplied, three separate calls deep,
and the answer depends on the bytes. It is also the first gate in this
repository with an oracle **outside** the swiftgo/Swift loop: SHA-256 has
published vectors, and a published constant was not written by anything that
also wrote the binding.

Baseline: 990307f, tree clean. Toolchain: `swiftc --version` reports
`Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)`,
`Target: arm64-apple-macosx26.0`. Host: darwin/arm64, macOS 26.6.1 build 25G76,
go1.26.3. Interface: the arm64e slice, sha256
`aa317d8eec67bcc2963b89c28e2af4fc8682904be8c86e91c143075bd5ecb447`, re-hashed
on disk by `TestK1GeneratedFilesMatchTheirManifest` at every run.

## The headline

`go test -count=1 -run TestK2 -v ./internal/cryptokit/`, quoted:

```
=== RUN   TestK2SHA256FromGoAgreesWithNISTAndWithSwift
    the empty message, with no update at all   Go+CryptoKit e3b0c442…7852b855
                                               NIST         e3b0c442…7852b855
    the empty message, as one zero-length update  Go+CryptoKit e3b0c442…7852b855
    "abc", as one update                       Go+CryptoKit ba7816bf…f20015ad
                                               NIST         ba7816bf…f20015ad
    "abc", as three updates                    Go+CryptoKit ba7816bf…f20015ad
    "abc", as two uneven updates               Go+CryptoKit ba7816bf…f20015ad
    the FIPS 180-4 two-block message, as one update            Go+CryptoKit 248d6a61…19db06c1
    the FIPS 180-4 two-block message, split across the block boundary  Go+CryptoKit 248d6a61…19db06c1
    4194304 bytes of pattern, as 45 uneven updates             Go+CryptoKit 24ffe36d…de068993
--- PASS: TestK2SHA256FromGoAgreesWithNISTAndWithSwift (0.87s)
```

The digests are elided to their first and last four bytes for width; the run
prints all sixty-four hex characters of each, and the three full NIST constants
are
`e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`,
`ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad` and
`248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1`.

Every one of those eight cases is checked three ways in the same test: against
the published NIST vector where one exists, against a Swift program compiled
and run on this host in this test, and against Go's own `crypto/sha256`.

## What landed

Three declarations of CryptoKit that were refused before this slice:

```
CryptoKit.SHA256.init()
CryptoKit.SHA256.update(bufferPointer: Swift.UnsafeRawBufferPointer)
CryptoKit.SHA256.finalize() -> CryptoKit.SHA256.Digest
```

and the symbols they resolved to, which are the ones the measurements named:

```
$s9CryptoKit6SHA256VACycfC
$s9CryptoKit6SHA256V6update13bufferPointerySW_tF
$s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF
$s9CryptoKit6SHA256VMa
$s9CryptoKit12SHA256DigestVMa
```

### The generated shape

```go
s, err := lib.NewSHA256()          // init() through x8 into VWT-sized storage
defer s.Close()                    // the destroy witness; SHA256 is non-POD
err = s.Update([]byte("a"))        // self ADDRESS in x20; (start, END) in x0,x1
err = s.Update([]byte("bc"))       // and the second call sees the first
d, err := s.Finalize()             // a second resilient struct, through x8
defer d.Close()
n, err := d.Size()                 // 32, read from the value witness table
raw, err := d.StorageBytes()       // 32 bytes; see the disclosure below
```

### Five widenings, one opt-in

`swiftgen.Generator.ValueChains` is a list of type names, empty by default, and
an empty list admits no chain at all. It follows `AsyncFuncs`: **the opt-in is
the admission, not a filter over one.** The classifier still gives every
mutating method `VerdictMutatingSelf`, so no SDK-wide accounting moved and no
other framework started binding a value chain because this slice landed. The
command flag is `-valuechains`, the manifest key is `valuechains`, and the drift
gate passes it back on regeneration.

For a named type, and only for a named type:

1. **The conforming parent stops being a refusal**, for a non-frozen,
   non-generic **struct** only. `SHA256` conforms to `Swift.Sendable` and, by
   extension, `CryptoKit.HashFunction`, and `receiverRefusal` returned
   `receiver parent has inheritance or conformance` for all three declarations.
   That is a generator policy, not an ABI fact. What it was guarding — that a
   conforming type's member may be reached through a witness table rather than
   a symbol — is still decided by the symbol probe, which refuses a member with
   no direct entry point.
2. **A `mutating` method with a Void result.** Its self register carries the
   ADDRESS of the caller's storage, which for a wrapper is the buffer the
   wrapper owns; the callee stores through it, so there is nothing to copy
   back. Measured caller-side against the shipped framework: `mov x20, x0` with
   the inout address in x0.
3. **An `UnsafeRawBufferPointer` parameter**, as `[]byte`, emitted as
   **(start, END POINTER)**.
4. **A result naming a non-frozen, non-generic struct of the same module**,
   answered through the indirect-result register into storage sized from that
   type's own value witness table, handed back as an owned Go value with
   `Size`, `StorageBytes` and `Close`.
5. **Typealias resolution.** `swiftinterface.File.Typealiases` is a side table
   keyed by the qualified alias. CryptoKit prints
   `typealias Digest = CryptoKit.SHA256Digest` and
   `func finalize() -> CryptoKit.SHA256.Digest`, and a mangler handed the
   second spelling names a symbol no image exports. A typealias is still not a
   `Decl` and enters no accounting, which is why the denominator stayed 522.

`swiftmangle` gained one entry: `UnsafeRawBufferPointer` → `SW`, verified
against `swift demangle $sSW` and against the whole target symbol.

## The three facts a plausible binding gets wrong

**The buffer's second word is an END POINTER, not a count.** Nothing in the
declaration, the demangled name or the mangled `SW` says so — the type is
*documented* as a base and a count. Passing the count faults inside CryptoKit
with SIGBUS; the M3 tooth below plants exactly that and it is caught by the
fault. `emitRawBufferArg` emits `start` and `start+len`, and an empty slice as
`(0, 0)`.

**The receiver's storage is the caller's, and it must not be copied.** SHA256's
run-time layout is ONE WORD holding a class reference, and the box behind it is
copy-on-write. So a binding that copies the receiver *by value* — which for a
COW struct means retaining the box — hands the callee a non-uniquely-referenced
box, the callee copies it, and the caller's word still points at the state as it
was before the update. The generated `Update` passes
`uintptr(v.value.Pointer())`, the address of the wrapper's own pinned buffer,
and never a copy. The M1 tooth plants the retain and the gate goes red on a
number.

**A bitwise copy would NOT have caught that.** With no retain the box is still
uniquely referenced, the callee mutates it in place, and the receiver sees the
update through the alias. That is why the M1 tooth contains a `swift_retain` and
why the retain is load-bearing rather than decoration.

## Gates

Command 1, `go test -count=1 ./...`, exit 0 on this tree: 23 packages `ok`, 2
with no test files, no `FAIL` line.

| gate | where | what it establishes |
| --- | --- | --- |
| `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` | `internal/cryptokit` | eight cases, each checked against the published NIST vector (where one exists), against a Swift program compiled and run on this host in this test, and against Go's `crypto/sha256`. Covers the empty message twice (no update at all, and one zero-length update), `"abc"` three ways, FIPS 180-4's two-block message twice, and 4 MiB in 45 uneven chunks. |
| `TestK2TheSecondUpdateSeesTheFirst` | `internal/cryptokit` | the incremental claim on its own: for n = 0, 1, 55, 56, 63, 64, 65, 127, 128 and 1000, **every** split into two updates equals the one-update digest. 1,569 chained pairs. |
| `TestK2DigestStorageIsTheSizeTheFrameworkReports` | `internal/cryptokit` | the run-time assertion under `StorageBytes`: the value witness table's size equals `CryptoKit.SHA256Digest.byteCount`, which K1 binds and which the framework answers. |
| `TestK2FinalizeDoesNotConsumeTheReceiver` | `internal/cryptokit` | two finalizes on one receiver answer the same digest, and an update after a finalize continues the same accumulation and reaches SHA256("abc"). |
| `TestK2TheChainCallsTheMeasuredSymbols` | `internal/cryptokit` | the five symbols by name, plus the placements: metatype self and an indirect result for `init`, pointer self and two argument words and no indirect result for `update`, pointer self and an indirect result for `finalize`. |
| `TestK2NothingMaySkipOnAHostThatHasCryptoKit` | `internal/cryptokit` | K1's rule, extended to what K2 added: if the image opens, the chain must construct, update and answer, and `swiftc` must be present. |
| `TestK2ValueChainAdmissionIsOptIn` | `swiftgen` | without the opt-in the three members keep the pre-K2 refusal verbatim; with it, the two methods bind with the measured placements and the typealias resolved. |
| `TestK2ValueChainRefusesEveryShapeItDidNotMeasure` | `swiftgen` | eight shapes refused by name inside an admitted type. |
| `TestK2AnOptedInTypeStillNeedsToBeAResilientStruct` | `swiftgen` | naming a frozen struct, a generic one, a class or an enum admits nothing. |
| `TestK2TypealiasesAreRecordedAndResolved` | `swiftinterface` | a top-level alias, a nested one, a chain, a non-alias, a refused generic alias, and the assertion that no alias became a `Decl`. |
| `TestK1*` (all five) | `internal/cryptokit` | unchanged and still green; the family, the distinctness, the manifest, the conformance accounting and the anti-skip rule. |

## Teeth

Command 2, `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`.

`TestK2CryptoKitChainMutationTeeth` (`swiftgen/valuechain_teeth_darwin_test.go`) runs
through the existing `runTreeMutationTeeth`: a tar copy of the working tree
without `.git` — never a `git checkout` — the null control first, each mutation
read back off disk before anything is believed, and a run that never reached
`=== RUN <gate>` or that printed `[build failed]` or `--- SKIP` rejected rather
than credited.

| # | mutation | gate | outcome |
| --- | --- | --- | --- |
| M1 | the receiver copied by value between calls (a retain, which is what a COW copy is), so the second update is lost | `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` | RED, **assertion** |
| M2 | the digest read one byte short of the value's own size | `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` | RED, **assertion** |
| M3 | the buffer's second word passed as the length rather than the end pointer | `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` | RED, **fault** |
| M4 | the buffer's end pointer one byte short of the slice | `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` | RED, **assertion** |
| M5 | the update never made, so finalize answers the state before any update | `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` | RED, **assertion** |

Runner output:

```
=== RUN   TestK2CryptoKitChainMutationTeeth/the_receiver_copied_by_value_between_calls,_so_the_second_update_is_lost
    existential_teeth_darwin_test.go:189: caught by an assertion
=== RUN   TestK2CryptoKitChainMutationTeeth/the_digest_read_one_byte_short_of_the_value's_own_size
    existential_teeth_darwin_test.go:189: caught by an assertion
=== RUN   TestK2CryptoKitChainMutationTeeth/the_buffer's_second_word_passed_as_the_length_rather_than_the_end_pointer
    existential_teeth_darwin_test.go:191: caught by a fault during the gate, not by an assertion
=== RUN   TestK2CryptoKitChainMutationTeeth/the_buffer's_end_pointer_one_byte_short_of_the_slice
    existential_teeth_darwin_test.go:189: caught by an assertion
=== RUN   TestK2CryptoKitChainMutationTeeth/the_update_never_made,_so_finalize_answers_the_state_before_any_update
    existential_teeth_darwin_test.go:189: caught by an assertion
--- PASS: TestK2CryptoKitChainMutationTeeth (20.32s)
```

The numbers the four assertions failed on, captured by applying each mutation
to a tar copy by hand and running the gate there:

```
M1  "abc", as one update: Go+CryptoKit = e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855,
                          published NIST vector = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
M2  "abc", as one update: Go+CryptoKit = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015   (62 hex characters),
                          published NIST vector = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
M3  SIGBUS: bus error
    signal arrived during cgo execution
    FAIL	github.com/tmc/swiftgo/internal/cryptokit	2.813s
M4  "abc", as one update: Go+CryptoKit = fb8e20fc2e4c3f248c60c39bd652f3c1347298bb977b8b4d5903b85055620603,
                          which is SHA256("ab"),
                          published NIST vector = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
M5  "abc", as one update: Go+CryptoKit = e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855,
                          published NIST vector = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
```

Each of the four assertions also failed against the Swift oracle and against
Go's `crypto/sha256` in the same run, with the same two numbers; only the NIST
line is quoted here. M4's `fb8e20fc…20603` is SHA256("ab"), which is the message
minus its last byte, and it was read off the run rather than computed here.

M1 and M5 produce the SAME wrong digest, SHA256 of the empty message, and that
is disclosed rather than left for a reader to notice: at this gate they are
indistinguishable. They are different mechanisms — one loses the mutation to a
copy-on-write copy, the other never makes the call — and each is separately
worth a tooth, but the gate reports one number for both.

M3 is caught by a fault and not by an assertion. That is the weaker evidence and
is recorded as such; the runner logs which of the two happened, and the mutant
reached `=== RUN TestK2SHA256FromGoAgreesWithNISTAndWithSwift` and printed two
correct empty-message digests before dying, so it is not a build error being
credited.

M4 exists because of that weakness. M3 shows the second word is not a length by
dying, which says nothing about the word's VALUE; M4 moves the end pointer by
exactly one byte and requires the digest to become SHA256("ab") over the message
"abc". So the word is pinned byte-for-byte by a number, and it is the same
discriminator the measurement used.

One defect is deliberately NOT modelled: "the length passed as an element count
where bytes are wanted" cannot arise in this binding. `UnsafeRawBufferPointer`'s
count is a byte count and the Go argument is a `[]byte`, so elements and bytes
are the same number and a mutation expressing that confusion would rewrite the
code to something identical. A mutant modelling a defect the emitted code cannot
have is not evidence. What can go wrong with that word is covered instead,
twice: passing a count where the end pointer belongs (M3), and getting the end
pointer's value wrong by one byte (M4).

The five cases are registered in `swiftgen/mutationmanifest_test.go`, which is
built untagged and fails in both directions.

### A process-hygiene note, disclosed rather than left out

While iterating on the teeth this slice ran `pkill -f swiftgenmutation` three
times to stop its own backgrounded release command after the tree changed
underneath it. That pattern is NOT scoped to a worktree: it matches the tagged
suite wherever it runs, including another workflow's run in the main checkout.
Two foreign runs were observed on this host afterwards
(`go test … -timeout 9m -run 'TestB3a|…|TestB4' ./swiftgen/`, cwd
`/Volumes/tmc/go/src/github.com/tmc/swiftgo`), so an earlier one may have been
killed by this slice. Anyone stopping a backgrounded suite should match on the
worktree path or the recorded PID instead.

### Every existing tooth's span was re-checked

The whole tagged suite was re-run after this slice's changes, not only the new
cases: `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`,
which runs every registered mutation and fails a case whose `old` span is no
longer in the file it names (`does not contain … so this mutation never applied
and proves nothing`). This slice edits `swiftgen/swiftgen.go` — including the
emitted text of `TestValueOutlivesItsHandle` — and regenerates
`internal/cryptokit/cryptokit.gen.go`, both of which other cases anchor on, so this
was a real risk and not a formality. No span drifted: the run reports
`ok  github.com/tmc/swiftgo/swiftgen  1770.766s`, exit 0, with every registered
case applied and no `does not contain` failure. (An earlier run of the same
suite, before two comment-only edits to `swiftgen/doc.go` and
`swiftgen/valuechain_teeth_darwin_test.go`, reported the same verdict at 2083.286s. The
elapsed times are host-dependent and are quoted as a range, not a property.)

## The bug this slice found in already-landed code

`TestValueOutlivesItsHandle`, which the generator emits for the first receiver
of a package, constructed a value, closed the handle, asserted `ErrClosed` and
**never closed the value**. For a class receiver that is an ordinary leak of a
reference and nothing observes it. For a resilient-struct receiver the buffer is
pinned, so the next collection panics the process with

```
panic: runtime error: runtime.Pinner: found leaking pinned pointer; forgot to call Unpin()?
```

Every receiver that gate had ever been emitted for was a class — the fixture's
`AccClass` sorts first — so the omission was invisible until CryptoKit's SHA256
became the first resilient-struct receiver a package emitted it for. It found
the defect the honest way: the K2 teeth's **null control** went red, so no
mutation was credited until it was fixed. The generator now emits a deferred
`Close`.

## Changed expectations

Nothing was deleted. Every entry below changed value.

**`internal/cryptokit/family_gate_darwin_test.go`**

* `k1Accepted` `19` → `22`. The three new declarations are named below; the
  refused count moves with it, `503` → `500`, and both are asserted against the
  manifest and against `conformance.json` separately.
* `k1AcceptedIdentities` gained three entries, in the interface's own order,
  between SHA256's static getters and SHA384's:
  `CryptoKit.SHA256.init()`,
  `CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false`,
  `CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest`.
  Note the third: the identity carries the alias spelling the interface
  printed, not the resolved one. The identity is what the interface says; the
  symbol is what the mangler resolved.
* `k1TopRefusals["receiver parent has inheritance or conformance"]` `25` → `22`.
  The three came out of this bucket and nothing else moved. SHA384, SHA512,
  SHA3_256, SHA3_384 and SHA3_512 have the identical shape and are still
  refused here, because the admission is by name.

**`internal/cryptokit/swiftgen.json`** — regenerated.

* `accepted` `19` → `22`, `refused` `503` → `500`.
* New key `valuechains: ["SHA256"]`. An admission a package was built with and
  that its manifest did not name is an admission nobody could point at
  afterwards, and the drift gate would regenerate without it and report the
  committed output as stale.
* The `receiver` route is new and lists five symbols, including
  `$s9CryptoKit12SHA256DigestVMa` — the owned value's metadata accessor, which
  the package resolves and calls.
* All three file hashes changed.

**`internal/cryptokit/conformance.json`** — regenerated. Indices 100, 101 and
102 moved from `refused` (`receiver parent has inheritance or conformance`) to
`accepted`.

**`internal/cryptokit/cryptokit.gen.go` and `cryptokit_verify_test.go`** —
regenerated. The generated test gained the deferred `Close` described above and
its `TestValueOutlivesItsHandle` now names `SHA256`/`Finalize` rather than
nothing, because SHA256 is the package's first receiver.

**`swiftgen.Generator`** gained `ValueChains` and `Typealiases`;
`swiftgen.Result` gained `OwnedValues`; `swiftgen.MethodBinding` gained
`Mutating`, `ValueResult`, `ValueResultGo` and `OwnedValue`;
`swiftgen.Manifest` gained `ValueChains`. All are zero-valued for every
existing caller and no existing generated package changed.

**`swiftinterface.File`** gained `Typealiases` and the method `ResolveAlias`.
No `Decl` changed, and no declaration count anywhere moved: `TestK1*` still
reads 522.

**`swiftmangle`** — `encodeIdentifier` gained one case,
`UnsafeRawBufferPointer` → `SW`. Nothing else can reach it: `EncodeType` refuses
a bare name, and the generator only offers this spelling on an opted-in value
chain.

## What this does not do

**The digest's bytes are read out of the value's storage, and that is an
implementation detail, not a layout guarantee.** `SHA256Digest` is NOT `@frozen`
and CryptoKit is built with library evolution — the only `@frozen` type in the
whole interface is `AES.GCM.SealedBox` — so nothing in the ABI stops a future
build putting something else at offset zero. What the generated `StorageBytes`
promises is exactly two things and they are both in its doc comment: the byte
count is the one the value witness table reports on this host at this moment,
and the copy is sound, which is why it is refused for a non-trivial type. It
does **not** promise the bytes are the digest.

Three things stand behind the read instead of a guarantee: `Size()` is asserted
equal to `CryptoKit.SHA256Digest.byteCount`, which the framework answers and K1
binds; the Swift oracle reaches the same digest through `withUnsafeBytes`, the
interface-sanctioned route, so a divergence between the storage and the API
bytes reddens the gate; and the whole thing is checked against a published
constant. The counterexample is inside this same framework:
`Insecure.SHA1Digest` is 24 bytes of storage for a 20-byte digest, so "the
struct's size is its byte count" is false for a sibling type. Anyone extending
this to another digest type must keep the `Size == byteCount` assertion.

**`withUnsafeBytes` is not bound.** It is `generic: generic signature` in the
generator and needs a lent closure, a hidden metadata argument and the error
register. It runs from Go by hand — that was measured — but nothing in
`swiftgen` emits it, so the interface-sanctioned route to the bytes exists only
in the oracle, on the Swift side.

**`SHA256Digest.description` is not bound.** It is a direct nullary getter
returning `Swift.String` and would give the digest as text; `swiftgen` refuses a
String-returning property as `unsupported property type` and this slice did not
lift that.

**Only SHA256 is admitted.** SHA384, SHA512, SHA3_256, SHA3_384 and SHA3_512
declare byte-identical shapes and are still refused, by name, with
`receiver parent has inheritance or conformance`. The admission is a list and
the list has one entry. Widening it is a decision to make with the
`Size == byteCount` assertion in hand, not a consequence of this slice.
`Insecure.SHA1` and `Insecure.MD5` are refused for a different reason again —
`member of extension CryptoKit.Insecure; nested extension` — and `HMAC` for
`generic receiver parent`.

**The generated differential covers neither new method.** A mutating call
answers Void, so Swift's own expression for it has nothing to print, and the
answer of `finalize` is a resilient struct whose rendering would be exactly the
layout claim the generator refuses to make. `valueChainUndifferentiated` says so
in the generator's own source rather than leaving a reader to notice the absent
rows. Both are gated instead by `TestK2*` in `internal/cryptokit`, against a
published constant — which is a stronger oracle than the differential, not a
weaker one, but it is a different file and it is stated here.

**A mutating method that also answers a value is refused.** The store through
the self register and the answer in the result register are two effects and only
the first was measured. So is a throwing one, an async one, a static one, and a
non-mutating Void one.

**A frozen result type is refused.** A frozen struct's layout is exported and
its value travels in registers rather than through the indirect-result
register — a different convention, not a smaller one.

**Nothing here is thread-safe.** Every measurement and every gate is
single-threaded. `SHA256` is declared `Swift.Sendable`, but a copy-on-write box
mutated from two goroutines through one pinned word is a data race nothing here
addresses, and `Handle` is already documented as not safe for concurrent use.

**arm64e is unmeasured.** The interface read is the arm64e slice, because
CryptoKit ships no arm64 one, and `-arch arm64e` must still be given
explicitly. What arm64e adds is pointer authentication and this project has
measured none of it; the calls are made on arm64. That is K1's caveat,
unchanged.

**The digest's metadata accessor is resolved twice.** `$s9CryptoKit12SHA256DigestVMa`
appears in the generated symbol table under two fields:
`symMetadataCryptoKitSHA256Digest`, which the static `byteCount` getter K1 binds
needs, and `symOwnedMetadataSHA256Digest`, which the owned value needs. The two
paths reach the same accessor for different reasons and are kept separate rather
than coupled; the cost is one extra `dlsym` at `Open` and nothing at call time.
It is stated here because a reader of the table will see the duplicate.

**The `swift_retain` in the M1 tooth leaks.** It is a mutant and it is expected
to be wrong; it is named here so nobody reads it as a pattern.

## Errata — 2026-08-22, generated-file names

[CORRECTED] Generated-file citations above use names changed by `9da3690`.
See `generated-file-rename-errata-2026-08-22.md` for the complete mapping and
the status of each cited line range. The original record is preserved above.

<!-- WITHDRAWN 2026-08-28: lines 328 — asserts `internal/cryptokit/swiftgen.json`
was regenerated to `accepted` 19 -> 22, `refused` 503 -> 500, with a new key
`valuechains: ["SHA256"]`. Re-checked at 9c213c3 by reading the committed
manifest, which is this banner's own recipe and reproducible on any checkout:
`go run ./cmd/swiftgo inspect` regenerates it, and the state quoted here was read
with `python3 -c "import json;print(json.load(open('internal/cryptokit/swiftgen.json')).keys())"`.
The manifest carries no
`accepted` and no `refused` key at all, and `valuechains` holds fifteen entries.
The artifact has been regenerated repeatedly since, so nothing in the tree can
confirm the transition and no command reproduces the state described. The citing
commit 1e73811e carries a note reading model=claude-opus-5[1m]. Retracted. -->
