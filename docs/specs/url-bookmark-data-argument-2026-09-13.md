# URL bookmark Data argument

This slice admits only `Foundation.URL.writeBookmarkData(_:to:)`, as
`Handle.URLWriteBookmarkData(*Data, *URL) error`. It uses the existing measured
Foundation Data recipe and an owned URL wrapper. Other Data arguments do not
inherit the recipe.

The compiler caller establishes `@guaranteed Data`, `@in_guaranteed URL`, a thin
URL metatype, and a throwing Void result. LLVM passes Data in two integer words,
URL by address, and no live metatype value. The executable symbol is
`$s10Foundation3URLV17writeBookmarkData_2toyAA0E0V_ACtKFZ`.
`TestFoundationBookmarkWriteABI` checks current compiler SIL and IR.

The generated private argument helper allocates storage from Data metadata and
initializes it with the value-witness copy operation. Only after checking the
measured 16-byte, at-most-eight-byte-aligned layout does it read the two words.
The ABI measurement establishes the register convention; storage size alone
does not. The copy is destroyed after both native success and native failure.
Closed, zero, nil, and foreign-library arguments fail before copying or calling.
The caller's URL storage stays alive through the call.

`TestFoundationBookmarkWrite` generates a package from the current Foundation
interface and executes `TestURLBookmarkWrite`, `TestDifferential`, and the API
example with cgo disabled. The bookmark-specific test compiles ordinary Swift
ABI fixtures, not C entry points. Its native Data producer uses a counted custom
deallocator, allowing the test to observe ownership rather than infer it from
successful calls.

The test checks four exact byte-transfer cases (empty, zero, embedded NUL and
0xff, and 8,192 bytes), copy lifetime after closing the source, one successful
bookmark write, one missing-parent failure, three malformed inputs, and nine
handle guards. A separate Swift reader resolves the generated bookmark to its
original file, checks the stale flag, and checks its seven-byte file size.
Source Data bytes are unchanged. The example demonstrates malformed-data error
handling; it is not the positive file-effect witness.

Bookmark file bytes are not a byte-equality oracle: native Swift canonicalizes
input, and two native writes of identical valid input can differ in file bytes.
No byte offsets are masked. Complete input transfer is checked independently
through the same generated argument helper and a native hex renderer; the file
oracle checks the documented bookmark semantics.

Thirteen admission negatives cover other names/modules/nominals, nonthrowing,
instance, async, frozen and generic receivers, optional Data/URL, inout or
consuming Data, and changed labels. Three generated-code mutants must fail with
semantic diagnostics: omitted copy cleanup, omitted native call, and empty Data
substituted for the source.

The bookmark test is generated separately from `TestDifferential`, whose
ordinary scalar oracle cannot construct a valid bookmark or account for the
filesystem and ownership lifecycle. A ledger that records only
`TestDifferential` must not mark this call as executed from that test's pass.
The named bookmark test is the execution receipt.

Not admitted here: general Data parameters, Data setters, Data?, consuming or
inout Data, bookmark-resolving initializers, Bool copyback composition, optional
URL arguments, arbitrary Data constructors, or private Data representation
manipulation. This is one concrete static method, not a general frozen-value
lowering rule.

Integration measured 1024 retained default-zone allocations over 256 repeated failing writes despite Swift ErrorRelease. The concrete call now runs inside WithAutoreleasePool on a locked thread. The generated test measures repeated error cleanup separately from Data deallocator balance, with independent pool-removal and Swift-error-release mutants. This default-zone metric is not an all-zone leak proof.

The integrated all-zone counter reports zero growth over 256 failures. Removing the pool or Swift ErrorRelease independently triggers the named ownership failure. The five semantic mutations and 13 boundary negatives live in the opt-in swiftgenmutation file; the compiler convention test remains in the ordinary suite. The combined native, ABI and bookkeeping gate passed in 88.839s before this file-only split.

The generated native test derives URL constructor naming from the bound receiver recipe. Full Foundation generation disambiguates NewURLWithFileURLWithPath; the minimal fixture uses NewURL. Both must compile and execute rather than inferring full-package compatibility from the fixture.
