# Documentation map

Start with these documents:

| Document | Role |
| --- | --- |
| [`specs/README.md`](specs/README.md) | What under `specs/` is current and what is a dated snapshot. Read this before any other spec. |
| [`specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) | Defines completion, the milestone IDs, and the cut lines. **This is the governing roadmap.** When anything else disagrees with it, it wins. |
| [`specs/spec.md`](specs/spec.md) | Enduring ABI rules, evidence discipline, and package architecture. |
| [`ffi-memory-debugging.md`](ffi-memory-debugging.md) | Ownership and lifetime debugging rules. |

`specs/completion.md` is the roadmap's SUPERSEDED predecessor, kept because the
roadmap cites it by line. Every count in it is a 2026-08-13 snapshot. Do not
treat it as current state; earlier versions of this page called it the governing
roadmap, and it is not.

## Running the tests

**161 test files sit behind build tags** and are silently absent from a bare
`go test ./...` — an all-green run that never compiled them is not evidence
about what they cover:

```text
go test -tags swiftuioracle ./...      # 77 test files: SwiftUI differential oracle
go test -tags swiftgenmutation ./...   # 78 test files: generator mutation teeth
go test -tags ownershipprobe ./...     # 1 test file
go test -tags d2b3probe ./...          # 1 test file
go test -tags swiftgoasmcgocall ./...  # 1 test file: parked runtime.asmcgocall
                                       #   carrier; does not link on go1.27
go test -tags swiftstringprobe ./...   # 2 test files: escaping String closure
                                       #   probe; externally driven, see below
go test -tags swiftsetterprobe ./...   # 1 test file: escaping String setter
                                       #   input probe; externally driven
```

Use `-count=1` (results are not cacheable across SDK changes) and a long
`-timeout`; the `swiftgen` package alone runs for roughly 25 minutes.

Most tests are constrained to `darwin && arm64` and resolve against the host
SDK. A count derived on one host does not reproduce on another with a different
SDK, even when both report the same OS version.

### `ok` does not mean it ran

Many suites here skip when the host lacks what they call into, and a fully
skipped package still prints `ok`. Measured on a macOS 26.6.2 host:

```text
go test -tags ownershipprobe -v ./internal/coreaidelegates/   # 29 run, 5 pass, 24 SKIP
go test -tags d2b3probe -v ./swiftobjc/                       # 43 run, 30 pass, 0 skip
```

Both print `ok`. The first one skipped 24 tests because
`CoreAIDelegates.framework` is absent from this host — it is present on macOS 27
— so the same command is real coverage on one machine and almost nothing on
another, with identical output.

Run tagged suites with `-v` and count `--- PASS` against `--- SKIP` before
concluding anything holds. A green run whose population was zero is the failure
this project has hit most often.

### Environment a suite needs before it can run

Neither of these has a default. When one is unset the suite that wants it skips
and names the missing precondition; it does not fail.

```text
SWIFTGO_COREAI_MODEL   absolute path to a loadable CoreAI .aimodel; required by
                       TestF1ModelChainReachability on a CoreAI-capable host
SWIFTUI_SIBLING_REPO   the swiftui checkout TestM0CensusGate reads; without it
                       the census gate skips
```

The two String probes are the opposite case. `swiftstringprobe` and
`swiftsetterprobe` are driven entirely from outside the test binary, and each
one fails rather than skips when its environment is absent -- deliberately, so
that a bare `go test -tags swiftsetterprobe ./...` cannot read green without
having run anything. Measured on this host, a bare tagged run of either reports
`missing matched SWIFTGO_STRING_LIBRARY` and exits 1.

```text
SWIFTGO_STRING_LIBRARY  the built stringprep fixture dylib, and
SWIFTGO_STRING_MODE     the arm to run; procedure in
                        swiftclosure/testdata/stringprep.md
SWIFTGO_SETTER_LIBRARY  the built setterprep fixture dylib, and
SWIFTGO_SETTER_MODE     the arm to run; procedure in
                        swiftclosure/testdata/setterprep.md
```

Neither probe adds production support: each is a bounded experiment whose
contract is stated in the .md beside its fixture.

### No single host can evaluate every claim

Measured at `bbbbb8b`, running the same audit on two machines:

```text
m4max.local  go1.27.0  Xcode MacOSX.sdk              clause 3 SKIPPED (no CoreAIDelegates.framework)
tm4sm.local  go1.25.0  CommandLineTools MacOSX.sdk   clause 3 HOLDS, clause 1 control SKIPPED (no sibling repo)
```

Each host can evaluate what the other cannot, so a result read off one machine
describes that machine. Record the host, the Go version, and the SDK path
alongside any claim derived from a run.

## The tools that check this repository's own claims

```text
go run ./cmd/speclint       # citation linter: do the specs' [READ:]/[PROVED:] paths resolve
go run ./cmd/swiftcensus    # declaration census
go run ./cmd/swiftgo        # the generator and its subcommands
go test -run TestRelease .  # the R1 release gate
```

## The other files

- `specs/*-YYYY-MM-DD.md` are measurement reports or historical decisions.
  Their observations remain evidence at the recorded commit and host; their
  status sections are not current project state. A record cites code as
  `path@sha:line`, pinning the commit it measured, so a citation stays
  checkable after the file moves and a record can be edited without breaking
  one. Correct a record in place and append a dated banner when the correction
  changes a conclusion.
- `NEXT.md` and `NEXT-*.md` are historical handoffs, each carrying a banner
  saying so. Follow links from the governing roadmap instead of treating their
  "next" sections as current.
- `swiftui-*.md` and `zero-cgo-plan.md` record the SwiftUI experiments and the
  API work. SwiftUI release status lives in the governing roadmap.
- [`binding-a-framework.md`](binding-a-framework.md) is the working guide for
  adding bindings for a new framework.
- `../plans/` holds numbered implementation plans with a status table. Several
  rows are closed as PREMISE REFUTED — read the row before re-executing a plan.

When two documents disagree about shipped behavior, the current code and its
tests win. Record the correction against the governing roadmap rather than
appending another competing roadmap.
