# Generated-file citation rename errata — 2026-08-22

## Correction

Commit `9da3690` renamed generated files to the `.gen.go` and `.gen_test.go`
convention. The records listed below retained citations to the old paths. Their
original text remains unchanged; the banners appended to those records point
here.

The complete old-to-new mapping for files renamed by that commit is:

| Old path | Current path |
| --- | --- |
| `swiftui/supported_gen.go@0c6e1b11e6f3` | `swiftui/supported.gen.go` |
| `swiftui/s1_callplans_gen.go@0c6e1b11e6f3` | `swiftui/callplans.gen.go` |
| `internal/cryptokit/cryptokit.go@89f419f5873a` | `internal/cryptokit/cryptokit.gen.go` |
| `internal/cryptokit/cryptokit_verify_test.go@89f419f5873a` | `internal/cryptokit/cryptokit.gen_test.go` |

`internal/coreaidelegates` was not renamed by `9da3690`; its generated files
retain their old names because the required macOS 27 SDK was unavailable. The
example and temporary `cryptokit.go` paths cited by other records are different
files and were not renamed by this commit.

## Affected records and sites

The list below comes from searching all of `docs/specs`, including basename-only
references such as `cryptokit_verify_test.go`. It contains seven records, 14
source lines, and 16 stale path citations.

| Record | Original citation sites | Replacement |
| --- | --- | --- |
| `completion-2026-08-13.md` | lines 30, 181, 338 | `swiftui/supported.gen.go` |
| `completion-2026-08-14.md` | lines 122, 173 | `swiftui/supported.gen.go` |
| `generic-interop-roadmap-2026-08-14.md` | line 81; line 136 | `swiftui/supported.gen.go`; `internal/cryptokit/cryptokit.gen.go` |
| `m0-swiftui-census-2026-08-14.md` | lines 77, 85 | `swiftui/supported.gen.go` |
| `s1-generated-leaves-2026-08-19.md` | lines 22, 30, 65 | `swiftui/supported.gen.go`; `swiftui/callplans.gen.go`; `swiftui/supported.gen.go` |
| `k2-cryptokit-incremental-2026-08-18.md` | line 279; line 344 (two paths) | `internal/cryptokit/cryptokit.gen.go`; `internal/cryptokit/cryptokit.gen.go` and `internal/cryptokit/cryptokit.gen_test.go` |
| `g1g2-determinism-and-version-2026-08-19.md` | line 107 | `internal/cryptokit/cryptokit.gen.go` |

## Line-range status

The rename itself was content-identical, but later generated changes mean a
replacement filename does not make every historical line range current.

- `swiftui/supported.gen.go:14-41` is the current complete `Supported`
  declaration and contains 25 operations. Historical citations to `:14-39` or
  `:5-39` still resolve to source lines, but they no longer prove the records'
  historical 23-operation count. Read those counts as dated claims at the
  original record revision, not as a current-tree inventory.
- `swiftui/callplans.gen.go` exists and contains the generated S1 plan data;
  the affected citation named no line range.
- `internal/cryptokit/cryptokit.gen.go:178-195` is the current start of `Open`,
  and its `RequireMacOS` check is at line 183. The old roadmap citation
  `internal/cryptokit/cryptokit.go@89f419f5873a:102-116` now maps to a real file but not to
  the same lines; the current lines 102-116 are symbol fields.
- The other CryptoKit citations name whole generated files rather than line
  ranges. Their replacement paths exist.

Future citations to generated files should prefer a symbol plus the current
path when the generated line position is expected to move.
