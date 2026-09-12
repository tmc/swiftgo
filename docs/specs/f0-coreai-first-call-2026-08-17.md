# F0: the first CoreAI call

2026-08-17. Evidence tags: `[PROVED]` = a command in this document produces it
on the named host; `[READ]`; `[INFERRED]`.

Hosts. **DEV** = macOS 26.6.1 (`25G76`), arm64, `go1.26.3 darwin/arm64`,
`swiftc` 6.3.3 (`swiftlang-6.3.3.1.3`), **no CoreAI**. **H27** =
`tmc2@10.0.76.103`, macOS 27.0 (`26A5406e`), arm64, `swiftc` 6.4
(`swiftlang-6.4.0.30.4`), CoreAI present, **no Go toolchain**.

Policy: measure remote, land local. Nothing was checked out or edited on H27.
Two binaries crossed — the `swiftgo` generator and a `go test -c` test binary,
both built on DEV, both `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64` — and only
generated output and test output came back.

## The result

`[PROVED]` **A binding swiftgo generated from CoreAI's own `.swiftinterface`
called a CoreAI function on H27, and its answer equals Swift's answer for the
same property on the same host in the same test run.**

H27, `./coreai.test -test.v -test.run TestF0`:

```
=== RUN   TestF0CoreAIFirstCall
    firstcall_gate_darwin_test.go:104: Go    coreaidelegates.Handle.AIModelDeviceArchitectureName() = "h16s"
    firstcall_gate_darwin_test.go:105: Swift print(CoreAIRuntime.AIModel.deviceArchitectureName) = "h16s"
--- PASS: TestF0CoreAIFirstCall (0.43s)
=== RUN   TestF0ResultStorageFormIsRecorded
    firstcall_gate_darwin_test.go:185: metadata = 0x2ee56b920, result registers = 0x73363168 0xe400000000000000, text = "h16s" (4 bytes)
    firstcall_gate_darwin_test.go:192: the result is a small-form String, so its release is a no-op and no ownership mistake on this call is observable here
--- PASS: TestF0ResultStorageFormIsRecorded (0.00s)
=== RUN   TestF0SkipIsGatedByTheFrameworkItNames
    firstcall_gate_darwin_test.go:208: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is present on this host, so nothing skipped
--- PASS: TestF0SkipIsGatedByTheFrameworkItNames (0.00s)
PASS
```

`[PROVED]` The whole generated package, same command without `-test.run`:
`TestDifferential`, `TestStringOwnershipBalance`, `TestImportOpensNothing`,
`TestOpenMissingImage`, `TestOpenMissingSymbol`, `TestHandlesAreIndependent`,
`TestCallAfterClose`, `TestDoubleClose` and the three F0 tests all PASS.

The oracle is Swift's, never a literal. `deviceArchitectureName` names the
machine's neural-engine architecture, so `"h16s"` is a property of that machine
and appears in this document as a transcript rather than as an expectation. The
gate compiles and runs the Swift program itself, in the same test, and fails
hard rather than skipping if `swiftc` is absent — a host with CoreAI and no
Swift compiler would leave a literal as the only expectation, which is the one
expectation this gate must not have.

## The CoreAI build identity

`[PROVED]` H27, `sw_vers`: macOS 27.0, build `26A5406e`.

`[PROVED]` The image called, `dyld_info -uuid
/System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates`:

```
/System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates [arm64e]:
    -uuid:
        A682309A-CA7D-35C4-9EE1-6F29306B633D
```

The bundle has no binary on disk — `ls
/System/Library/SubFrameworks/CoreAIDelegates.framework/Versions/A/` shows only
`_CodeSignature` and `Resources` — so the image lives in the dyld shared cache
and `dlopen` of that path is what reaches it. `[PROVED]` The only cache on the
host is `dyld_shared_cache_arm64e`; `ls
/System/Volumes/Preboot/Cryptexes/OS/System/Library/dyld/` lists no arm64 one.

`[PROVED]` `plutil` of the bundle's `Info.plist`: `CFBundleVersion` =
`3600.83.2.14.1`.

`[PROVED]` The interface generated from, and its sibling read only for nominal
kinds, both under
`/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk/System/Library/SubFrameworks/`
(`shasum -a 256`):

| file | sha256 |
|---|---|
| `CoreAIDelegates.framework/…/CoreAIDelegates.swiftmodule/arm64e-apple-macos.swiftinterface` | `431ecb7736a25fecd87f7083bad60bae52e9ddfd39573ea0b2324b1c31df823a` |
| `CoreAIRuntime.framework/…/CoreAIRuntime.swiftmodule/arm64e-apple-macos.swiftinterface`   | `3faecadaacf4205a06d918a4ef23ab8d1cb60557014b0629e31318829db9d634` |

`[PROVED]` **Two different copies of this interface are on H27 and this document
uses the newer one.** `md5 -q` gives `911449a0b3aa9bf88d2513284897a207` for the
CommandLineTools copy and `6aceefb7473e01c166b65f1e9da32fdd` for
`/Applications/Xcode-beta.app/…/MacOSX.sdk/…`, which is the copy earlier
documents read and the one mirrored to DEV. `diff` between them is six lines and
touches only the header: `swiftlang-6.4.0.31.4` against `swiftlang-6.4.0.23.102`,
and `-user-module-version 3600.83.2.14.1` against `3600.73.1`. Every declaration
is byte-identical. The CommandLineTools copy is used because its
`-user-module-version` is the shipped framework's `CFBundleVersion` and the
Xcode-beta copy's is older, and because it is the SDK `xcrun swiftc` selects, so
the interface generated from and the interface the oracle compiles against are
the same one.

`[PROVED]` The two symbols, resolved by `dlsym` after `dlopen` of the framework
path: `$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ`
→ `0x2c3c12520`, `$s13CoreAIRuntime7AIModelVMa` → `0x2c3c4dbd8`. The metadata
accessor answered `0x2ee56b920`.

## The arm64e question, which this slice settles for this path

`[PROVED]` The caller is arm64 and the callee is arm64e. `file` of the test
binary built on DEV reports `Mach-O 64-bit executable arm64`; `dyld_info` of the
image reports `[arm64e]`, and the host ships no arm64 shared cache for it to
have loaded instead. The call returned the correct string and the process exited
0.

`[INFERRED]` So on this path pointer authentication costs the caller nothing.
The reason is mechanical rather than lucky: `dlsym` returns an unauthenticated
function pointer and the trampoline reaches it with an ordinary indirect branch,
while the signing arm64e does is internal to the callee — its own vtables,
function pointers and returns — which an arm64 caller neither produces nor
verifies.

`[INFERRED]` **What this does not settle.** It settles a direct call to an
exported function whose address came from `dlsym`, returning a value in
registers. It says nothing about a signed function pointer handed across the
boundary — a Swift closure context, a class vtable entry loaded by the caller, a
witness table entry, an `objc_msgSend` IMP — each of which is a place where an
arm64 caller would have to produce or strip a PAC signature and where nothing
here has been measured. The class-dispatch path in particular loads a code
pointer out of metadata, and that pointer is signed on arm64e.

## What was built

Four packages changed and one is new. Each change is small and each is
refused-by-default except where a measurement says otherwise.

`[READ]` **swiftmangle** — `Property` gains `NominalModule` and `Static`, and
`manglePropertyBase` now assembles the symbol with the same `symbol` builder
`MangleFunc` uses instead of concatenating three separately encoded pieces. That
is what lets an accessor carry the extension-context component, which
`symbol.appendReceiver` writes from the comparison of two modules, and the `Z`
that marks a static entry point.

`[PROVED]` DEV, `go test -run TestCoreAILoadFunctionAgainstCompiler ./swiftmangle/`:
a two-module reproduction compiled on DEV exports

```
$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ
$s13CoreAIRuntime7AIModelV0A11AIDelegatesE15deviceLaneCountSivgZ
```

which the test reads out of `nm -gU` and requires `MangleAccessor` to equal. The
first of those is, byte for byte, the symbol that resolves in the shipped
CoreAIDelegates on H27, so a host with no CoreAI on it holds the mangling to the
compiler's own answer for the exact declaration the gate calls.

`[READ]` **swiftinterface** — three changes.

1. `Decl.ExtensionNested` is read from the nesting the declaration stands in
   rather than from the stack after its own line was consumed. A property opens
   a brace on its declaration line, so every property of every extension used to
   report itself as nested and was refused for a property of the parser. The
   control that keeps the flag meaningful is in
   `TestF0PropertyInAnExtensionIsNotNested`: a genuinely nested extension still
   reports `true`.
2. `Nominals` and `ResolveImportedExtensions` are new, and they are a second
   pass rather than a widening of the first. With no imported facts a caller
   gets exactly the answers it got before. With them, an extension of another
   module's type resolves *only* when that module's own interface says the type
   is public and is a struct or a final class — the nominal kind is the letter
   the symbol carries after the type name, and it is read, never guessed.
   `Decl.ExtensionNominalKind` records what was read.
3. `Classify` admits one static shape and names the refusal for each neighbour:
   the getter of a get-only static property of a non-generic struct. A static
   method, a settable or stored static property, a static property of a class or
   an enum, and one of a generic type each keep a refusal that says which
   mechanism stopped it.

`[READ]` **swiftgen** — `swiftgen/static.go` binds that shape at top level,
because a static member has no receiver value to wrap. The binding resolves the
type's metadata accessor beside the getter, calls it first, and puts its answer
in the self register; a host where the accessor does not resolve is a refusal
rather than a call with a zero word. `Binding.SelfMetatype` and
`Binding.SwiftReceiver` are new, and the differential writes
`CoreAIRuntime.AIModel.deviceArchitectureName` rather than a call.

`[READ]` **swiftgen, the generated test file** — an absent image is now a loud
per-test skip instead of `os.Exit(1)` in `TestMain`. A generated package for a
module this host does not have must not report a broken package, and must not
report a pass either; `requireImage` skips the tests that need the image and
names it. `swiftgo gen` gains `-arch`, `-imports` and `-swiftimports`.

`[PROVED]` `-arch arm64e` is opt-in and the default is unchanged. DEV, the same
interface three ways:

```
$ go run ./cmd/swiftgo gen -macos 27.0 $I CoreAIDelegates /nonexistent.dylib -o /tmp/nope
swiftgo: …/CoreAIDelegates.arm64e-apple-macos.swiftinterface: interface header: target "arm64e-apple-macos27.0" is arm64e; swiftgo generates for arm64 only
$ go run ./cmd/swiftgo gen -macos 27.0 -arch x86_64 …
swiftgo: architecture "x86_64": swiftgo reads arm64 and arm64e interfaces only
$ go run ./cmd/swiftgo gen -macos 27.0 -arch arm64e …
swiftgo: probe image: open image: dlopen /nonexistent.dylib: … (no such file)
```

The third line is the one that says the flag did what it says: with `-arch
arm64e` the header stops being the objection and the missing image becomes it.

## Generation, verbatim

`[PROVED]` H27, from a `swiftgo` binary cross-built on DEV:

```
$ SDK=/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk
$ ./swiftgo.bin gen -macos 27.0 -arch arm64e \
    -imports "CoreAIRuntime=$SDK/System/Library/SubFrameworks/CoreAIRuntime.framework/Versions/A/Modules/CoreAIRuntime.swiftmodule/arm64e-apple-macos.swiftinterface" \
    -swiftimports CoreAI \
    "$SDK/System/Library/SubFrameworks/CoreAIDelegates.framework/Versions/A/Modules/CoreAIDelegates.swiftmodule/arm64e-apple-macos.swiftinterface" \
    CoreAIDelegates /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates -o out
1 accepted, 34 refused
```

**Superseded by F1**, which regenerated this package on the same host from the
same interface and printed `2 accepted, 41 refused` over 43 declarations: it
binds `AIModelCache.default` as well, and its parser reads the eight `let`
declarations this one could not see. The four files it wrote were checked in
unmodified under `internal/coreaidelegates/`, beside one hand-written file: the
gate. F1 checked in the regenerated four beside two. The binding:

```go
func (lib *Handle) AIModelDeviceArchitectureName() (string, error) {
	if err := lib.check(); err != nil { ... }
	m0, err := planMetadataCoreAIRuntimeAIModel.Execute(lib.symMetadataCoreAIRuntimeAIModel, 0, 0, nil)
	...
	result, err := planAIModelDeviceArchitectureName.Execute(lib.symAIModelDeviceArchitectureName, m0.R1, 0, args)
	...
	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	...
	if err := ret.Release(); err != nil { ... }
	return text, nil
}
```

`[READ]` `-swiftimports CoreAI` exists because of a refusal read off `swiftc` on
H27: *module 'CoreAIDelegates' is an implementation detail of 'CoreAI'; import
'CoreAI' instead*. The module the interface describes is not a module a client
may import, so the oracle imports the umbrella that re-exports it.

## The skip, and the gate over the skip

`[PROVED]` DEV, `go test -count=1 -v -run TestF0 ./internal/coreaidelegates/`:

```
=== RUN   TestF0CoreAIFirstCall
    firstcall_gate_darwin_test.go:74: SKIP, which is not a pass: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is not on this host, so no CoreAI function can be called here: open image: dlopen /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates: dlopen(..., 0x000A): tried: ... (no such file, not in dyld cache)
--- SKIP: TestF0CoreAIFirstCall (0.00s)
=== RUN   TestF0ResultStorageFormIsRecorded
    firstcall_gate_darwin_test.go:160: SKIP, which is not a pass: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is not on this host: ...
--- SKIP: TestF0ResultStorageFormIsRecorded (0.00s)
=== RUN   TestF0SkipIsGatedByTheFrameworkItNames
    firstcall_gate_darwin_test.go:248: the gate skipped, naming /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates
--- PASS: TestF0SkipIsGatedByTheFrameworkItNames (0.28s)
```

`[PROVED]` The generated package's own tests skip the same way and for the same
reason: `TestDifferential`, `TestStringOwnershipBalance`,
`TestImportOpensNothing`, `TestHandlesAreIndependent`, `TestCallAfterClose` and
`TestDoubleClose` all report `--- SKIP` on DEV, each naming the framework, while
`TestOpenMissingImage` and `TestOpenMissingSymbol` still run and pass because
neither needs it.

`[READ]` The skip is decided by the **image**, not by the generated handle, and
that is what gives the teeth below anything to bite. `Open` resolves the image
*and every symbol*, so a handle that fails to open means either "no CoreAI here"
or "CoreAI is here and a symbol this package names is not in it" — a skip and a
failure. A gate that could not tell them apart would turn every symbol mutation
into a silent skip.

`[READ]` `TestF0SkipIsGatedByTheFrameworkItNames` gates the skip in both
directions: on a host with the framework it requires that nothing skipped; on a
host without it, it requires the reason to name that framework, the bundle to be
genuinely absent from disk, and then runs the gate as a subprocess and requires
both `=== RUN   TestF0CoreAIFirstCall` and `--- SKIP: TestF0CoreAIFirstCall` in
its output. Requiring the RUN line is what tells a skipped gate from a gate that
never compiled.

## Teeth

`[PROVED]` DEV + H27,
`SWIFTGO_COREAI_HOST=tmc2@10.0.76.103 go test -count=1 -tags swiftgenmutation -run TestF0CoreAIMutationTeeth -v -timeout 60m ./swiftgen/`.
Each case tar-copies the working tree — never a checkout — mutates one file in
the copy, **re-reads the file off disk** to confirm the mutation landed, builds
that copy into a test binary on DEV, ships the binary to H27 and runs the gate
there. A run that does not contain `=== RUN   TestF0CoreAIFirstCall`, or that
contains `[build failed]` or `--- SKIP`, is rejected as a transport or build
failure rather than credited as a caught mutation. The null control runs first:

```
    coreaifirstcall_teeth_darwin_test.go:48: null control GREEN on tmc2@10.0.76.103
    --- PASS: .../tooth/the_extension-context_component_dropped_from_the_mangled_name (2.33s)
    --- PASS: .../tooth/the_static_Z_dropped_from_the_mangled_name (2.30s)
    --- PASS: .../tooth/the_module_written_whole_instead_of_word-substituted (2.42s)
    --- PASS: .../tooth/the_call_declared_to_write_no_self_register (2.21s)
    --- PASS: .../measurement/a_zero_metatype_in_the_self_register (2.71s)
    --- PASS: .../measurement/another_type's_metatype_in_the_self_register (2.66s)
    --- PASS: .../measurement/the_String_release_dropped (2.51s)
```

**Four teeth, all caught by an assertion and none by a fault.** The
extension-context tooth, verbatim from H27:

```
=== RUN   TestF0CoreAIFirstCall
    firstcall_gate_darwin_test.go:81: /System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates is present on this host and the generated package did not open against it: coreaidelegates: resolve $s13CoreAIRuntime7AIModelV22deviceArchitectureNameSSvgZ: dlsym ...: symbol not found
--- FAIL: TestF0CoreAIFirstCall (0.00s)
```

The other two symbol teeth are the same shape with `…SSvg` and with
`15CoreAIDelegatesE`; the self-kind tooth is caught by the gate's assertion that
the plan still says `SelfMetatype`.

**Three measurements, not teeth, and the distinction is the point.** Each of
these rewrites a word the callee provably does not read on this shape, so each
must still **PASS**, and the runner fails if one goes red — a measurement that
started failing would mean the register had become live and the admission needed
revisiting.

* `[PROVED]` **A zero metatype in the self register** still returns `"h16s"`.
* `[PROVED]` **Another type's metatype** — `CoreAIDelegates.SpecializationOptions`,
  whose accessor `$s15CoreAIDelegates21SpecializationOptionsVMa` resolves on
  H27 — still returns `"h16s"`.
* `[PROVED]` **The String release dropped** changes nothing observable, and the
  reason is the value rather than the code:
  `TestF0ResultStorageFormIsRecorded` reads the raw registers and finds
  `x1 = 0xe400000000000000`, a small-form String with no object at all, so the
  release is a no-op. That test asserts the form, so if a future OS or another
  machine returns a name past the fifteen-byte inline limit it fails and says
  the release path has become observable here.

`[READ]` The axis with real teeth for ownership is therefore not this call. It
is B3b's `release of the +1 result dropped`, against a fixture String that is
heap-allocated on purpose; and the self-register axis has real teeth in D1's `a
static member called with a zero self register`, against a class var whose
dispatch thunk loads a vtable word out of the register and faults at `PC=0x8`.
Both are landed and both stay green.

## The release commands

`[PROVED]` DEV, on the tree this document describes:

```
$ go test -count=1 ./...
ok  	github.com/tmc/swiftgo/internal/coreaidelegates	0.659s
...
ok  	github.com/tmc/swiftgo/swiftui	7.194s
(exit 0, every package ok)

$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	1237.411s
(exit 0)
```

`[READ]` The tagged run **skips** `TestF0CoreAIMutationTeeth`, because
`SWIFTGO_COREAI_HOST` is unset and nothing below CoreAI can be established on a
host without it. The skip says so in those words. The teeth above were run
separately with that variable set, which is the only way they can run at all.

## Changed expectations

Nothing was deleted. Four checked-in expectations changed value, each because
two fixture declarations that were refused are now bound.

`[PROVED]` The two declarations are `swiftfixture.T2bxOrderA.t2bxTag.getter` and
`swiftfixture.T2bxOrderB.t2bxTag.getter`, at indices 445 and 446. They are
get-only static properties of non-generic structs, which is the shape this slice
admits. A diff of the whole conformance report against the frozen ledger finds
these two and nothing else: no third declaration changed verdict, and no refusal
reason changed text.

1. `swiftgen/testdata/swiftfixture.ledger.json`: 231 accepted → **233**, 389
   refused → **387**, over the same 620 declarations. Regenerated with
   `swiftgo ledger write -conformance <fresh>/conformance.json -o
   swiftgen/testdata/swiftfixture.ledger.json` and re-checked with `ledger
   check`, which reports *620 declarations, 233 accepted, 387 refused*.
2. The same file's `reason_histogram`: `static receiver property is
   unsupported` 8 → **6**. The remaining six are stored static properties, which
   print `{ get set }` and export a setter and a modify coroutine this does not
   call.
3. `swiftgen/swiftgen_darwin_test.go`, `wantIdentities`: the two identities
   above are added, in index order, after
   `swiftfixture..t2bxOpaqueOwned:…`.
4. `swiftgen/swiftgen_darwin_test.go`, the bound-name list and the refusal
   histogram: `T2bxOrderAT2bxTag` and `T2bxOrderBT2bxTag` are added, and the
   same `static receiver property is unsupported` count goes 8 → **6**.

`[PROVED]` Those two bindings are not merely counted. They are compared against
Swift by the fixture's own generated differential on DEV, so the static-getter
path has a witness that does not depend on having CoreAI.

## What this does not do

`[INFERRED]` A first call does not make CoreAI usable, and the numerator says
so: **1 accepted, 34 refused** in CoreAIDelegates — **2 accepted, 41 refused**
over 43 declarations after F1. It does not load a model, run inference, or reach
`loadFunction`, and neither does F1: 301 compiled-model directories on H27 were
driven through `model(for:options:)` in Swift itself and none loaded. Every route to an `AIModel` receiver is
still refused — two are `async`, one needs a bookmark of a real model, one needs
a model file — and reaching them needs an async slice or a model asset.

`[READ]` It binds **one** static shape. A static *method* keeps
`VerdictMetatypeSelf` by name, and so does a static property of a class, of an
enum, or of a generic type. The measurement behind the admission is about a
non-generic struct and nothing wider; the fixture's class var is the control
that shows why.

`[READ]` It does not authenticate or sign a pointer. See the arm64e section: one
direct call through a `dlsym` address is settled and every signed-pointer path
is not.

`[READ]` `deviceArchitectureName`'s own `@available(macOS 27.0, …)` is written
on its extension header, and this parser does not carry an extension header's
availability to its members, so the generated binding carries no macOS-27 gate.
It is harmless here — the package was generated with `-macos 27.0` and its
symbol resolves only on 27 — and it is a real defect for any future declaration
whose availability is stated only on the block. Recorded, not fixed.

`[READ]` The generated differential imports `CoreAI` because `CoreAIDelegates`
is not importable, and the resulting Swift program therefore compiles against
whatever the umbrella re-exports rather than against the exact interface the
binding was generated from. The two agreed here; nothing checks that they must.

`[READ]` The drift gate cannot regenerate `internal/coreaidelegates` on DEV,
because the library it names is not there. It reports that as a loud skip, and a
skip is not evidence that the committed output is current. Only a run on H27
would be.
