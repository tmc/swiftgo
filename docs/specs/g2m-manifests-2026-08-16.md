# G2m — the generated-output transaction and route manifests

Status: implemented-dirty (2026-08-16, branch main-pi-session, on top of
fa1000110e4ed6cd18634f97d01e4a22bab1354b). Not committed.

This is the repaired G2m. The first attempt was refuted for three defects — a
gate that planted the evidence it claimed to measure, and two product bugs the
slice itself introduced. What was repaired, and how each repair is proved, is
in "The refutation and the repair" below.

G2m is the other half of the old G2a. G2h gave the generated package an explicit
handle; G2m gives the generated *directory* a contract. It lands before the
first SwiftUI row so that S work is generated into a described, transactional
directory rather than hand-written and regenerated into one later.

## What was there before

`cmd/swiftgo gen` wrote its output the way a shell script does
[READ: cmd/swiftgo/main.go at e7a6fb9]:

    os.MkdirAll(outdir, 0o755)
    for name, content := range res.Files {
        os.WriteFile(filepath.Join(outdir, name), content, 0o644)
    }

Three consequences, all of them unacceptable in output a repository commits:

- nothing recorded what the output was produced against, so a package generated
  from one interface against one library was indistinguishable from one
  generated against another;
- nothing recorded which files the generator owned, so a file the generator
  stopped emitting stayed forever, and a file a person put in the directory was
  indistinguishable from one the generator wrote;
- a failure partway through left the directory holding some of the new
  generation and some of the old, with no way to tell which was which.

The one manifest that existed, `swiftgen.json`, was a *test-local* struct
declared in the drift gate and written by hand [READ: swiftgen/drift_darwin_test.go
at e7a6fb9, type `genManifest`]. The generator never produced one, so the gate's
input was a document nobody's tooling emitted.

## What changed

`swiftgen/manifest.go` (new) owns three things.

### 1. The manifest

One JSON document, `swiftgen.json`, written beside the output as part of the
same transaction. It carries the regeneration arguments (module, minimum macOS,
interface, library, swiftflags, swiftenv, optional SDK) and three records:

- **compatibility** — what the output was produced against: the target triple
  the interface header names, the interface format and compiler version,
  whether the module was built with library evolution, the SHA-256 of the
  interface file's bytes, and the declaration accounting (considered, accepted,
  refused). Every field is read off the inputs, never off the host.
- **owned output** — each file the generator wrote and the SHA-256 of its
  bytes. This is what makes "stale" and "unowned" different words.
- **routes** — for each capability the generated package actually uses, the
  runtime package it goes through and the Swift symbols it resolves.

Measured on the repository fixture at this tip [PROVED: `go run ./cmd/swiftgo
gen -macos 26.0 -swiftflags -language-mode,5 $F/swiftfixture.swiftinterface
swiftfixture $F/libswiftfixture.dylib -o $F/out`, where `$F` holds the fixture
built by the same `swiftc` line `buildFixture` uses; 2026-08-16, this host]:

    compatibility: target arm64-apple-macosx26.0, format 1.0,
                   library_evolution true, 344 declarations, 157 accepted, 187 refused
    files:  conformance.json, swiftfixture.go, swiftfixture_verify_test.go
    routes: array    github.com/tmc/swiftgo/swiftarray     0 symbols
            call     github.com/tmc/swiftgo/swiftcall    113 symbols
            closure  github.com/tmc/swiftgo/swiftclosure   0 symbols
            hashed   github.com/tmc/swiftgo/swifthashed    0 symbols
            receiver github.com/tmc/swiftgo/swiftruntime  84 symbols
            string   github.com/tmc/swiftgo/swiftstring    0 symbols

The counts are the ledger at `fa10001` (344 declarations), not the 337 the
earlier attempt recorded against `e7a6fb9`.

Six capabilities, so the route manifest is multi-capability on the fixture
rather than in principle. Declaration counts are properties of this fixture at
this commit, not of the design.

### 2. The transaction

`(*Generator).Write(dir, res)` replaces the write loop in `gen`. Every file and
the manifest are written into `dir/.swiftgen-staging` first; only when all of
them are on disk are they renamed into place, and only then are files the
*previous* manifest owned and this generation did not emit removed. A file no
manifest owns is never touched.

The renames are not one operation, and the design says so rather than claiming
an atomicity it does not have. A journal, `.swiftgen-commit.json`, exists only
between the first and last rename. A generation that finds one refuses to run:
the directory may hold two generations, and writing a third onto it would bury
that. So:

- interrupted **before** the commit → the previous output is untouched and
  complete [PROVED, below];
- interrupted **during** the commit → the interrupted run leaves the journal
  and the next run refuses and names it [PROVED, below — both halves, under a
  real interruption]. It does not repair the directory, and this document does
  not claim it does.

The names in the manifest's `files` list are what authorizes removal, and they
are read off disk, so each one is untrusted input to an `os.Remove`. A name
must be a plain base name: no separator, no `..`, no absolute path, and the
join with the output directory must land in the output directory. Anything else
is refused with `ErrUnsafeOwnedName`, both by `ReadManifest` (so no such
document is ever acted on) and again at the removal site (so the name check and
the join agree about what "inside dir" means).

Two rules about the document the transaction writes:

- **Nothing is written that this package's own reader would refuse.**
  `writeManifested` validates the manifest before staging anything. The refusal
  happens while the caller can still fix its inputs, instead of leaving a
  directory whose manifest cannot be read.
- **A previous manifest this reader cannot understand is not fatal.** An older
  schema, a hand-edited document, output from a newer generator: the generation
  reports `swiftgen: ignoring unreadable <path>: <why>` on `warn` (stderr) and
  proceeds as if there were no previous manifest. Nothing is claimed as owned,
  so nothing is removed — and the directory can always be regenerated out of a
  bad state.

### 3. The readback

`Manifest.Verify(dir)` is the check a consumer can run with no interface, no
library and no Swift toolchain: every owned file is present and hashes to what
was recorded; every declared route still has its runtime import and every
symbol it lists somewhere in the owned output; and the interface on disk, if
this host has it, still hashes to what the output was produced against. A
missing interface is not a failure — absence of an input is not drift.

### Wiring to the drift gate

`swiftgen/drift_darwin_test.go` no longer declares its own manifest type. It
reads `swiftgen.Manifest` — the same document the generator writes — compares
the manifest itself byte for byte along with the output, and runs
`Manifest.Verify` on each package before regenerating it.

## Is the drift gate still vacuous?

**Yes.** Over this tree `TestCommittedOutputIsCurrent` still finds zero
generated packages and compares nothing [PROVED: `go test -count=1
-run TestCommittedOutputIsCurrent -v ./swiftgen/` prints `generated packages
outside testdata: 0`]. G2m changed where the manifest comes from, not whether
this repository commits generated output; the packages that used to be there
were deleted in an earlier slice, and the only module the generator can bind on
this host is a fixture built into a temporary directory, which nothing can
commit a manifest for. The gate now says so itself: it logs

    VACUOUS: no committed generated package, so this gate compared nothing and
    its pass is not evidence that committed output is current

so the pass cannot be read as coverage. It becomes real at the first committed
generated package, which is the first SwiftUI row.

What *is* proved today is that the generator's manifest satisfies that gate.
`TestCommittedOutputDriftTeeth` generates a package with `swiftgo gen` into a
scratch tree, reads the manifest the generator left, and requires the gate to
pass over it before any mutation is read as evidence — its null control is now
a check on the emitted document [PROVED: run below].

## The refutation and the repair

The first attempt was refuted on three counts. The manifests, the determinism,
the stale-file handling and the route readback held and are unchanged.

### Defect 1 — the journal was never proved to be produced

The design names the journal as the mechanism for the one window it cannot make
atomic. `TestG2mCommitInterruptionIsRefusedNotInherited` **planted** that
journal by hand (`os.WriteFile` of a literal) and measured only the refusal
half. Deleting the journal write in `writeManifested` together with the final
`os.Remove` left the entire suite green, while a forced real interruption
reproduced the gate's own failure string verbatim.

Repaired. The gate no longer writes a journal. It obstructs the second of the
commit's three rename targets with a **non-empty directory**, so
`os.Rename(staging/swiftfixture_test.go, dir/swiftfixture_test.go)` fails after
the first rename has landed, and then asserts both halves:

- the interruption was real and partway — the failure names
  `commit swiftfixture_test.go`, the first target holds the new generation's
  bytes, and the manifest (renamed last) does not, so the directory is mixed;
- the interrupted commit **left** the journal, and the journal names the
  renames it was written for;
- the next generation, with the obstruction removed so the journal is the only
  thing left to refuse on, refuses and names it;
- and with the journal removed by hand — the recovery the refusal tells the
  reader to perform — the same generation succeeds. The refusal is the journal
  and nothing else.

### Defect 2 — unvalidated owned names deleted outside the output directory

`staleOwned` returned names read from the on-disk `swiftgen.json` and
`writeManifested` called `os.Remove(filepath.Join(dir, name))` with no check.
`Manifest.validate` checked schema, module, interface, library, minimum macOS,
files-nonempty and routes-nonempty — everything except the one field it then
acted on destructively. A `swiftgen.json` listing `{"name":"../precious.go"}`
made a generation delete a file outside its output directory. Before G2m
`swiftgo gen` deleted nothing, so the delete was new in this slice.

Repaired by `checkOwnedName` and `ownedPath`, and by the named error
`ErrUnsafeOwnedName`. Gated with the exact case.

### Defect 3 — `Write` emitted a document its own reader refuses

`Generator.Manifest`'s doc comment blessed `Interface == ""`; that path wrote a
`swiftgen.json` `ReadManifest` rejects (`swiftgen.json: no interface`), and
because an unreadable previous manifest was fatal, every later `Write` into
that directory failed forever with `read previous swiftgen.json: …`. The same
trap fires on any future schema bump.

Repaired on both halves — validate before writing, and treat an unreadable
previous manifest as absent-with-a-warning. `Generator.Interface` is now
documented as required by `Write`, and the doc comment that blessed the empty
case is gone.

## Gates and their discrimination

The gates are in `swiftgen/g2m_manifest_test.go`, untagged: they are properties
of writing a directory, not of the Swift toolchain, and they must not skip on a
host without swiftc.

Their discrimination is itself a gate. `swiftgen/g2m_teeth_darwin_test.go`
(`//go:build darwin && swiftgenmutation`) copies this package into a scratch
directory beside it, applies each mutation to the copy's `manifest.go`, and
requires the named gate to fail there — after a null control proving that same
gate passes in an unmutated copy in the same place. It runs a child `go test`,
so it carries the `swiftgenmutation` tag and its four cases are recorded in
`mutationManifest`; `TestChildTestingTeethAreTagged` and
`TestMutationManifestIsTheTaggedSuite` enforce both.

The four cases, run as part of the tagged suite [PROVED: `go test -count=1 -v
-tags swiftgenmutation -timeout 30m -run TestG2mManifestMutationTeeth
./swiftgen/`, all four `--- PASS`, i.e. the gate went red in every copy]:

| case (mutation in `manifest.go`) | gate required RED |
| --- | --- |
| the commit journal is never written (the write **and** the final remove) | `TestG2mCommitInterruptionIsRefusedNotInherited` |
| owned file names are not checked (`checkOwnedName` loop **and** `ownedPath`) | `TestG2mOwnedNamesCannotLeaveTheOutputDirectory` |
| the manifest is written without being validated | `TestG2mWriteNeverEmitsADocumentItsReaderRefuses` |
| an unreadable previous manifest is fatal | `TestG2mWriteNeverEmitsADocumentItsReaderRefuses` |

The journal case is the refutation's own mutation. Reproduced by hand on a
`tar`-copied scratch tree (never `git checkout --`), the RED is:

    === RUN   TestG2mCommitInterruptionIsRefusedNotInherited
        g2m_manifest_test.go:557: THE INTERRUPTED COMMIT LEFT NO
        .swiftgen-commit.json, so the mixed directory it left behind is
        undetectable and the refusal below is gating a document nothing
        produces: open …/pkg/.swiftgen-commit.json: no such file or directory
    --- FAIL: TestG2mCommitInterruptionIsRefusedNotInherited (0.00s)

Under the refuted gate the same mutation left the whole suite green.

The mutations in the table below predate the tagged tooth and were applied to a
**scratch copy** of the shipped tree (`tar`-copied, never `git checkout --`),
the named gate run there, and the tree restored. They are recorded, not
re-measured, and the four cases above are the ones a command reproduces.

| gate | mutation in the product code | verdict |
| --- | --- | --- |
| `TestG2mRepeatedGenerationIsByteIdentical` | manifest records a per-call serial instead of only input-derived facts | RED: `swiftgen.json differs between two generations of the same input` |
| `TestG2mStaleOwnedRemovedUnownedKept` | `staleOwned` returns nothing | RED: `the previous manifest owned swiftfixture_extra.go … and it is still there` |
| `TestG2mStaleOwnedRemovedUnownedKept` | removal sweeps every file in the directory instead of the owned ones | RED: `notes.md is not owned by any manifest and regeneration did not leave it alone` |
| `TestG2mReadbackRejectsARemovedRouteDependency` | `Verify` skips the route loop | RED, both subcases: `the readback still passes with the route dependency removed, so it has no teeth` |
| `TestG2mReadbackRejectsAChangedInput` | `Verify` skips the interface-hash comparison | RED: `the readback passes against an interface hash that does not match the file, so the compatibility record is decorative` |
| `TestG2mInterruptedGenerationLeavesThePreviousOutput` | files written straight into the output directory (no staging) | RED: `mid-write swiftfixture.go already held new bytes: writing is not staged`, then `the previous output survived but no longer reads back` |
| `TestG2mCommitInterruptionIsRefusedNotInherited` | the journal check is disabled | RED: `THE NEXT RUN INHERITED A MIXED DIRECTORY IN SILENCE` |

Two further points of discipline in those gates:

- **The route gates cannot pass on the file hash.** Each removes a route
  dependency from the source *and then repairs the manifest's hash for that
  file*, and fails the case if the readback's complaint mentions hashing. Only
  the route check is left to catch it.
- **The ownership gate discriminates on ownership, not on the file.** The same
  file, same path, same bytes, is kept when no manifest owns it and removed
  when a manifest does. A blanket sweep and an ownership rule differ exactly
  there.
- **The interrupted generation follows an intervening generation of the same
  class.** Two complete generations run first, so what survives is the output
  of the second, not of the directory's first-ever write.

### Proving the interruption was mid-write

The easiest way for this gate to pass vacuously is for the "interruption" to
happen before the first byte or after the last, in which case atomicity is
never exercised. The gate refuses both:

- the failure is injected by a hook on a *named* staged file, and the case
  fails with "the interruption never happened, so this case is vacuous" if the
  hook never fires;
- when it fires, it records what is already on disk. The case fails if nothing
  of this generation had been written ("interrupted before it started, not
  partway") and fails if everything had ("interrupted at the end, not
  partway");
- the same hook snapshots the *output* directory from outside mid-write and
  requires it to still be, byte for byte, the previous generation.

Observed on the shipped tree [PROVED: `go test -count=1 -run
TestG2mInterrupted -v ./swiftgen/`]:

    g2m_manifest_test.go:426: interrupted with [swiftfixture.go] already written
        and 2 of this generation's files still to write
    --- PASS: TestG2mInterruptedGenerationLeavesThePreviousOutput

One of three files written, two to go: partway, on the record, in the run.
Afterwards the gate requires not only that the previous output is unchanged but
that it still reads back against its own manifest — intact *and* complete — and
that neither the staging directory nor a journal was left behind. The
no-staging mutation above turns exactly those lines red.

Finally, the null control for the interruption mechanism itself: with the hook
removed, the same generation completes and lands. A failure that survives the
removal of the mechanism was never caused by it.

## Changed expectations

No checked-in expectation was deleted. Two changed, both by value, both named
here:

1. **`swiftgen.json` changed shape.** Its `files` field was an array of names
   and is now an array of `{name, sha256}` objects, and the document gained
   `schema`, `package`, `compatibility` and `routes`. `ReadManifest` refuses a
   document whose `schema` is not 1 and one that declares no routes. No
   `swiftgen.json` is committed in this repository, so nothing on disk needed
   rewriting; the readers that changed are the drift gate and its teeth.
2. **The drift teeth's manifest is no longer hand-written.**
   `scratchGenerated` (swiftgen/drift_teeth_darwin_test.go) used to compose a
   `genManifest` in Go and write it beside the generated package. It now runs
   `swiftgo gen` and reads the manifest the generator left, failing if there
   isn't a readable one. The five mutation cases, their names and their
   expected substrings are unchanged, so `mutationManifest` is unchanged.

3. **`Generator.Interface` is required by `Write`, not optional.** The repaired
   attempt's own earlier text described it as optional and
   `(*Generator).Manifest`'s doc comment blessed the empty case. A manifest
   with no interface is a document `ReadManifest` refuses, so `Write` now
   refuses to produce one and both doc comments say so
   (`swiftgen/swiftgen.go`, `swiftgen/manifest.go`). No caller in this
   repository passed an empty `Interface` to `Write`: `cmd/swiftgo` sets it.
4. **An unreadable previous `swiftgen.json` is no longer fatal to `Write`.** It
   was `read previous swiftgen.json: <err>`; it is now a warning on stderr and
   a generation that proceeds as if there were no previous manifest. The
   behaviour that changed is the recovery path; the success path is unchanged.
5. **`ReadManifest` refuses one more class of document.** A manifest whose
   `files` names anything but a plain base name is refused with
   `ErrUnsafeOwnedName`. No committed document is affected — there are none.
6. **`mutationManifest` gained four entries** for
   `TestG2mManifestMutationTeeth`. Nothing was removed from it, and the five
   `TestCommittedOutputDriftTeeth` entries are unchanged.

One addition that is not a changed expectation but is worth naming: the drift
gate's new `VACUOUS:` log line.

Nothing checked in was deleted. The planted `os.WriteFile` of a journal literal
is gone from `TestG2mCommitInterruptionIsRefusedNotInherited`, but that gate is
new in this slice and was never committed: it exists at `HEAD` in no form, and
its refusal assertion — the only thing it ever measured — is still there,
now reached after a real interruption. Verifiable with
`git show HEAD:swiftgen/g2m_manifest_test.go`, which does not exist.

## Runs

On the shipped tree, 2026-08-16, this host (Darwin 25.6.0, arm64, Apple Swift
6.3.3). Timings and pass/skip counts are host-dependent and are not properties
of the commit.

    $ gofmt -l . | wc -l
           0
    $ go vet -tags swiftgenmutation ./swiftgen/ ./cmd/... 2>&1 | wc -l
           0
    $ go test -count=1 -v ./...
    EXIT 0. 17 `ok` lines, 1022 PASS lines, no FAIL.
    $ go test -count=1 -v -tags swiftgenmutation -timeout 60m ./swiftgen/
    ok  github.com/tmc/swiftgo/swiftgen  731.278s
    EXIT 0. 287 PASS lines, no FAIL, no SKIP.

Skips, checked rather than asserted away. The untagged run reports five, none
of them G2m's and none of them new here:

    --- SKIP: TestGetpid                     "run by TestNoCgoCallRefusal"
    --- SKIP: TestRuntimeCarrier             "run by TestRuntimeCarrierNoCgo"
    --- SKIP: TestOnMainFailureReporting     "run by TestOnMainFailureReportingMutation"
    --- SKIP: TestDlsymResolvesNominalKind/CryptoKit.SymmetricKeySize
    --- SKIP: TestGeneratedSupportedExecution
        "set SWIFTUI_EXECUTION_MANIFEST=1 to run the execution gate"

The first three are helpers a mutation parent runs; the last is the
environment-gated SwiftUI execution gate, which is the standing item recorded
under "a SKIP is not evidence" and is not touched by this slice. The earlier
attempt's record claimed "no SKIP" for the same command; that was wrong and is
corrected here.

G2m's own gates:

    $ go test -count=1 -run TestG2m -v ./swiftgen/
    --- PASS: TestG2mRepeatedGenerationIsByteIdentical
    --- PASS: TestG2mStaleOwnedRemovedUnownedKept
    --- PASS: TestG2mReadbackRejectsARemovedRouteDependency  (2 subcases)
    --- PASS: TestG2mReadbackRejectsAChangedInput
    --- PASS: TestG2mInterruptedGenerationLeavesThePreviousOutput
    --- PASS: TestG2mCommitInterruptionIsRefusedNotInherited
    --- PASS: TestG2mOwnedNamesCannotLeaveTheOutputDirectory
    --- PASS: TestG2mWriteNeverEmitsADocumentItsReaderRefuses

`go vet ./...` over the whole repository still prints the pre-existing
`possible misuse of unsafe.Pointer` notes from `internal/objcblock`,
`internal/swiftuiprobe` and `swiftclosure`. G2m neither added nor removed any;
they are the standing item this slice does not touch.

### At the command, on the fixture

Three things measured through `cmd/swiftgo gen` rather than through the
package, because the defect that was refuted was reported at the command.

**Two-run byte identity.** Two `gen` runs into the same directory; the first
run's copy and the second `diff -r` clean, `swiftgen.json` included. [PROVED]

**A manifest owning `../precious.go` deletes nothing.** With
`{"name":"../precious.go","sha256":…}` appended to the emitted
`swiftgen.json`, and `precious.go` written in the output directory's *parent*:

    $ go run ./cmd/swiftgo gen -macos 26.0 -swiftflags -language-mode,5 \
        $F/swiftfixture.swiftinterface swiftfixture $F/libswiftfixture.dylib -o $F/out
    swiftgen: ignoring unreadable /…/out/swiftgen.json: swiftgen.json: owned file
    "../precious.go": owned file name is not a plain name inside the output directory
    157 accepted, 187 refused
    $ ls $F/precious.go
    /…/precious.go

Exit 0, the generation lands, the file outside the output directory survives,
and the reason is on stderr. Before the repair the same manifest made `gen`
delete it. [PROVED]

**The directory stays generatable.** The same command over a directory whose
`swiftgen.json` this reader cannot parse warns and regenerates rather than
failing forever; that is the second half of defect 3, gated by
`TestG2mWriteNeverEmitsADocumentItsReaderRefuses` and visible in the run above.
