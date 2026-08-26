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

A bare `go test ./...` builds **255 of the 391 test files**. The rest are behind
build tags and are silently absent without them — an all-green run that never
compiled them is not evidence about what they cover:

```text
go test -tags swiftuioracle ./...      # 77 test files: SwiftUI differential oracle
go test -tags swiftgenmutation ./...   # 48 test files: generator mutation teeth
go test -tags ownershipprobe ./...     # 1 test file
go test -tags d2b3probe ./...          # 1 test file
```

That accounts for 382; the remaining few are constrained to other platforms and
do not build on macOS at all.

Use `-count=1` (results are not cacheable across SDK changes) and a long
`-timeout`; the `swiftgen` package alone runs for roughly 25 minutes.

Most tests are constrained to `darwin && arm64` and resolve against the host
SDK. A count derived on one host does not reproduce on another with a different
SDK, even when both report the same OS version.

## The tools that check this repository's own claims

```text
go run ./cmd/speclint      # citation linter: do the specs' [READ:]/[PROVED:] paths resolve
go run ./cmd/gateledger    # gate status table
go run ./cmd/swiftcensus   # declaration census
go run ./cmd/swiftgo       # the generator and its subcommands
```

## The other files

- `specs/*-YYYY-MM-DD.md` are measurement reports or historical decisions.
  Their observations remain evidence at the recorded commit and host; their
  status sections are not current project state. These files are immutable:
  corrections are dated banners appended at the end, and they preserve the
  file's line count because other records cite them by line range.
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
