# SwiftUI bridge export census

Vendored measurement data behind the reachability figures in
`docs/NEXT-swiftui.md` and `docs/specs/swiftui-e4-2026-08-07.md`. These files
are inputs to documented claims, so they live in the repo rather than in a
scratch directory that a reboot or a `tmp_cleaner` sweep would erase.

Everything here is derived from the `tmc/swiftui` bridge sources at
`internal/swift/Sources/bridge_*.swift` and from the macOS SDK. Regenerate
rather than hand-edit.

## Files

| file | what it is |
|---|---|
| `census.csv` | `file,cdecl_name,has_nested_block` for all 301 `@_cdecl` wrappers |
| `swiftuicore-exports.csv` | per-wrapper Swift API, mangled symbol, and exact `SwiftUICore.tbd` membership |
| `swiftui-nested-buckets.py` | buckets the 119 nested wrappers into static / conditional / dynamic |

The export oracle in `swiftuicore-exports.csv` is exact membership in the
SDK's `SwiftUICore.tbd`, not a mangled-name guess: a wrapper counts as
reachable only if the symbol its body calls is actually exported.

Read `swiftuicore-exports.csv` with a real CSV reader. Fields are quoted and
contain embedded commas; `awk -F,` gives a wrong answer on it.

## Regenerating

The generator is `internal/swiftuiprobe/census` (`go run ./internal/swiftuiprobe/census`).
It takes the bridge source directory, a SILGen dump, and the SDK's TBD.

	SWIFTUI=/Volumes/tmc/go/src/github.com/tmc/swiftui/internal/swift/Sources
	OUT=$(mktemp -d ~/tmp/claude-tmp/census-XXXX)

	swiftc -whole-module-optimization -emit-silgen "$SWIFTUI"/*.swift -o "$OUT/bridge.sil"

	go run ./internal/swiftuiprobe/census \
		"$SWIFTUI" "$OUT/bridge.sil" \
		"$(xcrun --show-sdk-path)/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore.tbd" \
		>internal/swiftuiprobe/testdata/census/swiftuicore-exports.csv

`bridge.sil` is ~10MB and is deliberately not vendored.

The bucketing pass reads the bridge sources directly:

	python3 internal/swiftuiprobe/testdata/census/swiftui-nested-buckets.py "$SWIFTUI"

## Known discrepancy

The bucketing script counts 119 nested / 182 flat where `census.csv` counts
118 / 183 — one wrapper is classified differently by the two nested-block
heuristics. It does not move the reachable total (135 of 301), but it is
unreconciled and should not be quietly rounded away.
