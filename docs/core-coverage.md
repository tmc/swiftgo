# Swift core coverage experiment

Two added Go tests demonstrably reach new implementation regions in an isolated,
instrumented Swift core library. Their semantic assertions also pass against the
stock Apple runtime. Coverage was collected only from the custom build.

| Source population | Instrumented code regions | Existing-test union | Stable added reach | Improved union |
| --- | ---: | ---: | ---: | ---: |
| Swift standard library | 21,375 | 989 | 176 | 1,165 |
| C/C++ runtime and ABI headers | 23,593 | 3,291 | 16 | 3,307 |
| Shared C++ demangling implementation | 11,078 | 470 | 0 | 470 |
| Core support, including Unicode tables | 556 | 38 | 23 | 61 |

These are selected source populations in one build, not all Swift core. Regions
are keyed by function, file and source range. Generic/template instantiations
remain distinct. Function/file populations and every added region identity are
in `summary.json`; no branch, MC/DC or fuzz-edge percentage is inferred.

## Tests and observed gains

| Go test | Stable new regions beyond the combined existing baseline | Assertion |
| --- | --- | --- |
| `swiftstring.TestUTF8BoundaryRoundTrip` | 18 Swift regions, including E0/ED/F4 validation in `StringUTF8Validation.swift` | Native UTF8 count and checksum, plus exact text after release, including embedded NUL |
| `swiftarray.TestStringValueElements` | 158 Swift, 16 runtime/header and 23 support regions | Array<String> stride and shared-buffer copy, valid elements after original release, native Character count, copied text after final destruction |

The String cases cover U+0800, U+D7FF, U+10000, U+10FFFF and embedded NUL.
Separate processes attributed 5, 7, 1, 8 and 17 of the stable family regions to
those cases, respectively; these sets overlap. Invalid UTF8 is rejected by Go
before a Swift call and does not establish native validation-error coverage.

The Array test uses the existing `b3cxJoinLengths` fixture through the existing
Swift calling convention. Its expected Character total is 51; byte and scalar
counts differ because the elements include combining sequences and flag pairs.
New reach includes grapheme traversal, generic metadata handling, a buffer-growth
path, and the **empty-array return** in `swift_arrayDestroy`. It does not newly
qualify the entire destructor loop, nor establish absence of String-storage leaks.
No generator admission policy changed.

Baseline selections were the existing native String construction, round trip
and native extraction tests, plus Array allocation, scalar stride, class-element
lifecycle, borrowed/owned results and copy-on-write tests. Bridged NSString tests,
allocation stress loops, mutation-harness rebuilds and Go-only representation
tests were excluded from this baseline. The inventory records those boundaries.

## Collection and controls

The test adapters preserve existing Go-to-Swift calls. Before resetting counters,
they load the same fixture in target and no-test processes and verify:

- Canonical `/usr/lib/swift/libswiftCore.dylib` lookup resolves to the intended
  image, including core entry points and runtime-resolved String/Int metadata.
- Exactly one Swift core image is loaded, before and after tests.
- The explicit LLVM profile flush succeeds and produces a nonempty profile.

Both no-test controls recorded zero covered core regions. Removing the loader
override was rejected before the tests and produced no profile. Repeated baseline
runs differed by two C++ region identities; gain calculations therefore use the
intersection of repeated added-case hits minus the union of all baseline/control
hits. Identical reports receive no novelty credit. The core binary hash and region
population must match across compared runs.

Two valid semantic negatives failed ordinary assertions, without crashes:

- Truncating the extracted Go text at NUL failed the exact-text assertion.
- Replacing the fixture's Character count with UTF8 byte count returned 161
  instead of 51 and failed the Array assertion.

Equivalent-work null variants passed. The first Go mutation attempt used an
uncanonicalized overlay path and did not apply; its unexpected pass is retained
as a harness failure, with no kill credit. Corrected controls use canonical source paths. Stock Apple semantic replays passed separately with coverage off.

## Build and provenance

Swift source revision: `0b01a01b4eac3d56c2c29d4686fb191762d0d2b7`.
The previously built experimental frontend used LLVM `stable/21.x` revision
`ee98e8e976545157e1de0755cb896c57cca50136` and Apple Swift 6.3.3 for bootstrap.
Its experimental branch-mapping flag was **not enabled** for this core build.

Core dylib SHA256:
`6a91cf860c5353110e6c9a2bc3b1936673be279cfbc9cea14c3614116381fb35`.
Swift sources use `-profile-generate -profile-coverage-mapping`; C/C++ uses
`-fprofile-instr-generate -fcoverage-mapping`. The collector is uninstrumented.

The isolated Runtimes/Core build used upstream `Resync.cmake`, disabled explicit
module scanning to avoid the older Apple scanner, selected CMake CMP0195 NEW,
and omitted the LLDB-only ObjectIdentifier debug-description macro extension
whose const initializer failed in the profile build. SIMD is absent from this
minimal configuration. Assembly, prebuilt SwiftOnoneSupport, SDK/private code,
Foundation, URL and SwiftUI are outside the measured population.

The full existing fixture initially failed to load because it references omitted
SIMD metadata. The successful fixture contains 19 unchanged declarations selected
from `internal/fixture/fixture.swift`, under the same module name, with source spans
and hashes retained. Its dependency file confirms use of the matching custom Swift
module. It contains the existing test workload, not a replacement toy program.
Incidental framework startup is controlled by reset/no-test runs; framework images
are not coverage inputs. Custom-build results do not qualify Apple's shipped ABI.

Initial instrumentation feasibility took approximately 26 minutes, reusing the
compiler from prior work. Re-running the build script completed with no work and
an unchanged core hash. This is not a speedup measurement.

## Run the tests and collect a profile

The semantic tests run on Darwin/arm64 using the normal fixture and installed
Swift toolchain. They require no instrumented runtime:

```sh
go test ./swiftstring ./swiftarray \
  -run '^(TestUTF8BoundaryRoundTrip|TestStringValueElements)$' -count=1
```

Native coverage is opt-in. It requires a source-profiled `libswiftCore.dylib`,
a fixture compiled against that core's matching Swift module, and compatible
`llvm-profdata` / `llvm-cov` tools. Build the observation source
`internal/corecoverage/testdata/collector.c` into that core image with
`-fno-profile-instr-generate -fno-coverage-mapping`. It must share the image's
LLVM profile runtime. Do not link it only into the test fixture or a separate
observer library. Source instrumentation of a fixture does not instrument a
prebuilt core library.

Set `CORE`, `FIXTURE` and `LLVM_BIN` to absolute paths for that qualified build.
The matching core and fixture build are prerequisites, not built automatically.
Use a fresh output directory for each process and compile Go tests before setting
any loader override:

```sh
work=$HOME/tmp/swiftgo-core-profile
mkdir -p "$work"
go test -c -o "$work/swiftstring.test" ./swiftstring
python3 scripts/collect-core-coverage.py \
  --binary "$work/swiftstring.test" --library "$CORE" --fixture "$FIXTURE" \
  --llvm-bin "$LLVM_BIN" --output "$work/control" --run '^$'
python3 scripts/collect-core-coverage.py \
  --binary "$work/swiftstring.test" --library "$CORE" --fixture "$FIXTURE" \
  --llvm-bin "$LLVM_BIN" --output "$work/target" --run '^TestUTF8BoundaryRoundTrip$'
```

The runner retains exact commands, identities, output, raw/merged profiles and
LLVM JSON. Explicit coverage requests fail for unavailable or mismatched images,
missing collectors, absent profiles, skipped tests or empty test selections.
`receipt.json` records each child, merge, export and validation stage. Its existing
`exit_status` and `elapsed_seconds` fields describe only the Go child. Collection
succeeds only when `overall_status` is `complete` and `overall_exit_status` is zero;
the latter matches the collector CLI exit status. A successful child alone does
not establish collection success. The runner requires nonempty raw and merged
profiles and a full LLVM JSON export with file records, function regions and
valid totals. This structural check does not establish semantic test coverage.
Zero executed regions are allowed for startup controls. `--timeout` bounds each
child, merge and export process separately.

Receipts are replaced atomically as stages finish. Handled failures record
`overall_status: failed`, an error and the completed/failed/not-run stages; an
interrupted run may retain `running`, which is not completion. These fields apply
to new runs; historical receipts are not rewritten. Argument errors or failure
to create a fresh output directory occur before a receipt can be created.

The collector's fake-tool tests require only Python:

```sh
python3 scripts/collect-core-coverage_test.py -v
```

Without coverage environment variables, ordinary semantic tests run normally.
The minimal experiment fixture selected unchanged String/Array declarations from
`internal/fixture/fixture.swift`; it cannot run arbitrary other fixture tests.

Compare code-region identities within the same image and source population;
exclude fixture, collector and unrelated library regions. Repeat baselines and
added cases, subtract the baseline/control union from repeated added-case
intersection, and retain complete source ranges. If the image changes, rerun
baselines. The table above records the original experiment, not a coverage gate
for future toolchains or revisions. Raw profiles and machine-specific build
artifacts are deliberately outside the repository.

## Next two tests

1. Extend valid UTF8 inputs to the still-unhit E1–EC, EE–EF and F1–F3 lead-byte
   ranges, with the same count/checksum/text assertions. Their regions remain
   unhit in the retained validator reports; this is a concrete input gap.
2. Mutate a shared Array<String> through a Swift append operation, then assert
   distinct result storage, preserved original elements and both lifetimes.
   Existing mutation tests use Int arrays; the new String-array test only reads
   its shared copy. Nontrivial element-copy behavior remains a separate obligation.
