# SwiftUI bridge export census

Vendored measurement data behind the reachability figures in
`docs/NEXT-swiftui.md` and `docs/specs/swiftui-e4-2026-08-07.md`. These files
are inputs to documented claims, so they live in the repo rather than in a
scratch directory that a reboot or a `tmp_cleaner` sweep would erase.

Everything here is derived from the committed `tmc/swiftui` bridge sources at
`internal/swift/Sources/bridge_*.swift` and from the macOS SDK. Regenerate
rather than hand-edit; a dirty sibling includes probe-oracle `@_cdecl`
exports and is not the product denominator.

## Files

| file | what it is |
|---|---|
| `census.csv` | `file,cdecl_name,has_nested_block` for all 299 `@_cdecl` wrappers |
| `swiftuicore-exports.csv` | per-wrapper Swift API, mangled symbol, and exact `SwiftUICore.tbd` membership |
| `swiftui-nested-buckets.py` | buckets the 118 nested wrappers into static / conditional / dynamic |
| `census_rows.py` | regenerates `census.csv` from a pristine SwiftUI source directory |
| `provenance.json` | the reproduced sibling commit, toolchain, SDK, input hashes, and artifact hashes |

The export oracle in `swiftuicore-exports.csv` is exact membership in the
SDK's `SwiftUICore.tbd`, not a mangled-name guess: a wrapper counts as
reachable only if the symbol its body calls is actually exported.

Read `swiftuicore-exports.csv` with a real CSV reader. Fields are quoted and
contain embedded commas; `awk -F,` gives a wrong answer on it.

## Regenerating

The generator was archived at
`7a50e2fd56330cf480da93653e647725a91573ca:internal/swiftuiprobe/census/main.go`.
It takes the bridge
source directory, a SILGen dump, and the SDK's TBD. The checked-in CSVs were
reproduced byte-for-byte from SwiftUI commit `f65d4dc018ae7e389d3993fa5fc081a4ea59cfcb`
with the SDK and compiler recorded in `provenance.json`; the current SwiftUI
tree is not their input.

	SWIFTUI=/Volumes/tmc/go/src/github.com/tmc/swiftui/internal/swift/Sources
	OUT=$(mktemp -d ~/tmp/claude-tmp/census-XXXX)
	git show 7a50e2fd56330cf480da93653e647725a91573ca:internal/swiftuiprobe/census/main.go >"$OUT/census-main.go"

	swiftc -whole-module-optimization -emit-silgen "$SWIFTUI"/*.swift -o "$OUT/bridge.sil"
	python3 internal/swiftuiprobe/testdata/census/census_rows.py "$SWIFTUI" \
		>internal/swiftuiprobe/testdata/census/census.csv

	go run "$OUT/census-main.go" \
		"$SWIFTUI" "$OUT/bridge.sil" \
		"$(xcrun --show-sdk-path)/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore.tbd" \
		>internal/swiftuiprobe/testdata/census/swiftuicore-exports.csv

`bridge.sil` is ~10MB and is deliberately not vendored.

The bucketing pass reads the bridge sources directly:

	python3 internal/swiftuiprobe/testdata/census/swiftui-nested-buckets.py "$SWIFTUI"

## Census the committed bridge, not the working tree

The probes add their own `@_cdecl` wrappers to `tmc/swiftui` as test oracles
(`SUIBoxAnyView`, `SUIConditionalVStack`, `SUIAccessibilityIdentifier`), and
those wrappers land in generator-owned `.gen.swift` files. A census taken over
a dirty working tree counts the oracles as bridge surface, inflating both the
denominator and the conditional bucket with our own scaffolding.

Census a pristine checkout:

	S=/Volumes/tmc/go/src/github.com/tmc/swiftui
	P=$(mktemp -d ~/tmp/claude-tmp/pristine-XXXX)
	cd "$S" && for f in $(git ls-tree --name-only HEAD internal/swift/Sources/); do
		git show "HEAD:$f" >"$P/$(basename $f)"
	done
	python3 internal/swiftuiprobe/testdata/census/swiftui-nested-buckets.py "$P"

Against the committed bridge: 299 wrappers, 118 nested / 181 flat, bucketing
39 static / 56 conditional / 23 dynamic.

This also explains the discrepancy that was previously recorded here as
unreconciled: `census.csv` counts 118 nested where an early bucketing run
counted 119. The two heuristics agree. The run was taken over a tree that
already carried probe-added wrappers.
