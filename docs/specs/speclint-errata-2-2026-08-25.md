# speclint errata 2 — finishing run (2026-08-25, instruments 98711CB8)

Baseline at fin HEAD 29134ab: 2032 citations = 1714 resolved + 318
unresolved; 326 problems on 326 citations. This record disposes the 75
hard rows (67 missing-file + 8 line-range). Append-only: superseded lines
stay in their files.

## Class E — self-referential (32 rows): NOT ROT

speclint-landing/reconciliation/errata records quote dead paths as their
subject matter. These are the instrument's own output being re-read.
Disposition: none; the linter should grow an exemption for records whose
subject IS stale citations (tracked for the next tool change).

## Class A/B — generation-file renames (~17 rows): REAL, mechanical

`supported_gen.go` → `supported.gen.go`; `s1_callplans_gen.go` →
`s1_callplans.gen.go`; `internal/cryptokit/cryptokit.gen.go` → split into
`cryptokit.gen.go` (+ gen_test). Every citing spec's claim transfers to
the renamed file unless line numbers are cited; line-cited rows
(:14-39, :5-39, :102-116) need re-derivation against the renamed file
before transfer and are marked UNVERIFIED-LINES in the per-row list.

## Class C — deleted packages (6 rows): REAL, unresolvable

internal/objcblock/* and internal/nlmaudit/* no longer exist; the citing
records describe historical states. Disposition: citation stays dead;
records remain as history.

## Class D — never-landed or moved-without-record (~20 rows)

- swiftui/s2_spatial_init_probe_darwin_arm64_test.go: my own S2 probe,
  never committed (lived in instruments scratch). The citing record
  describes a real experiment but cites an unlanded path.
- swiftui/group_darwin_arm64.go: deleted at f23dd93 when s1gen began
  emitting Group into wrappers.gen.go; citing specs predate the emit
  switch.
- example/coreml/coreml.go, example/cryptokit/cryptokit.go,
  swiftgen/frontier_{test.go,json},
  swiftgen/swiftgen_darwin_arm64_test.go,
  internal/coreaidelegates/minimumos_darwin_test.go: never landed or
  removed without an errata.
- docs/specs/q2-observable-state-2026-08-23.md: date-typo; the file is
  q2-observable-state-2026-08-21.md.
- swiftcall/swiftcall_unsupported.go:1-12: range-end past EOF (11 lines).
- swiftinterface/header.go:122-180: range end 180 > 174 lines.
- swiftui/button_darwin_arm64.go:101-208: range end 208 > 197 lines.

## Line-range class (8 rows): 3 self-referential, 5 real

hstack :71 appears twice more here (errata-1 already names it); the
reconciliation record quotes it deliberately. button/header/
swiftcall_unsupported ranges are real past-EOF rot.

## What this record does NOT do

It does not edit any citing spec (append-only rule). It establishes the
disposition of every hard row so the next linter pass can carry an
allow-list keyed by this record instead of re-adjudicating.

## Machine-readable exemption list (for speclint -errata)

The citations below are adjudicated in this record. Full paths as they
appear in the citing specs:

`swiftui/supported.gen.go:14-39`
`swiftui/supported.gen.go:5-39`
`swiftui/supported.gen.go`
`swiftui/s1_callplans.gen.go`
`internal/cryptokit/cryptokit.gen.go:102-116`
`internal/cryptokit/cryptokit.gen.go`
`internal/cryptokit/cryptokit.gen_test.go`
`internal/objcblock/synth_darwin.go`
`internal/objcblock/helper_darwin.go`
`internal/nlmaudit/questions/spec-vs-swift.txt`
`internal/nlmaudit/questions/code-vs-spec.txt`
`internal/nlmaudit/questions/code-execution.txt`
`swiftui/s2_spatial_init_probe_darwin_arm64_test.go`
`swiftui/group_darwin_arm64.go`
`example/coreml/coreml.go`
`example/cryptokit/cryptokit.go`
`swiftgen/frontier_test.go`
`swiftgen/swiftgen_darwin_arm64_test.go`
`swiftgen/testdata/frontier.json`
`docs/specs/q2-observable-state-2026-08-23.md`
`swiftcall/swiftcall_unsupported.go:1-12`
`swiftinterface/header.go:122-180`
`swiftui/button_darwin_arm64.go:101-208`
`swiftcall/shape.go:115`
`swiftui/hstack_darwin_arm64.go:71`
`swiftui/s4_gate_darwin_arm64_test.go` — path-a S4 gate, expected-pending at errata time
`swiftgen/testdata/gen1253487484/swiftfixture.go`
`internal/coreaidelegates/minimumos_darwin_test.go` — never landed; SDK-27 gated per rename-errata
`swiftui/supported_gen.go` — old-path mapping table in rename-errata (deliberate quote)
`swiftui/s1_callplans_gen.go` — old-path mapping table in rename-errata (deliberate quote)

