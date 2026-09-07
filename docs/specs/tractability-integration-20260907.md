# Tractability classifier integration, 2026-09-07

Baseline: `2dde02b1f696074a9bd94f44160770e89a679652`. Final code:
`4381f72458d5e6fa6665e861132cb30f281ff79c`.

This phase repairs evidence classification and finite reason matching. It adds
no binding and proves no new declaration callable. Foreign-extension scope
remains escalated and unresolved.

## Integrated changes

- `b15446a`: 445 deinitializer refusals are not proof of absent entry points.
- `424b25a`: reproducible 1,084-row initializer execution trace and bounded
  consumer search; the original identity matcher was refuted and corrected.
- `8373bd1`: 1,499 unavailable declarations do not establish absent symbols.
- `ee5b087`: 1,925 combined client-emission refusals have an unmeasured
  attribute split; their symbol presence and safe Go binding remain unmeasured.
- `9130053`: finite affirmative bases for 3,777 nominal declarations in the
  callable-declaration counting unit and six explicitly client-emitted Charts
  declarations. The historical Charts interface hash is absent; current source
  was joined to the retained identities.
- `4381f72`: anchored reason grammar, bounded wrapper type parsing, and controls
  accounting for all 88 original nonforeign rule lineages. One unsupported
  lineage was retired as bounded NOT-FOUND; the deinitializer split leaves 88
  active nonforeign predicates. Invalid original control 46 was replaced with
  a preregistered emitter-input construction, not claimed legal SDK source.

Each change has an independent receipt under
`~/tmp/agent-collab/swiftgo/phase-review-20260907/`. The final rule receipt is
`rules-final/RECEIPT.md`; it records independent positive reach, full predicate
vectors, empty/missing population failures, omitted controls, catchall and
always-unclassified failures, overlap masking, invalid patterns, wrapper
bypasses and future-version rejection. Mutations were restored by copies.
The committed rule audit retains provenance and the earlier failed probes.

## Final live gate

The command ran against `913005381811f7305fa5b03a993149bf13220b49` plus the
reviewed rule patch, subsequently committed unchanged as `4381f72`. Package
file hashes before and after testing agree with that commit. The tracked diff
hash was `12571163c04ad019aed6e3aa64b7eae515ca30803b66000ebb1e75d33d4c7b37`;
the receipt separately hashes untracked package files.

Reproduction, from the repository root with the retained corpus available:

```sh
corpus="$HOME/tmp/claude-p0/census-detail-accd4ef.jsonl"
SWIFTGO_DEINITIALIZER_CORPUS="$corpus" \
SWIFTGO_UNAVAILABLE_CORPUS="$corpus" \
SWIFTGO_EMIT_INTO_CLIENT_CORPUS="$corpus" \
SWIFTGO_RULE_CORPUS="$corpus" \
GOWORK=off CGO_ENABLED=0 GOMAXPROCS=4 GOFLAGS=-p=1 \
go test -json -count=1 -timeout 90m ./cmd/sdkcensus
```

The retained corpus SHA-256 is
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`;
it was measured in a modified accd4ef checkout, not a clean commit.
The coordinator additionally imposed a 480-second external process-group limit.
Elapsed wall time was 90.015677 seconds. All 23 expected top-level tests/examples
ran and passed; including subtests there were 112 named executions and
passes, zero failures and zero skips. A nonexistent selector exited zero in Go
but ran zero of 23 required names, and the coordinator gate rejected it.

The live census partition covered 47,824 refusals and 3,626 distinct reasons:
3,783 IMPOSSIBLE, 3,903 provisional OUT-OF-SCOPE, and 40,138 ADDRESSABLE.
The retained nonforeign control join touched 46,128 rows / 3,439 reasons, with
zero unknowns; 1,696 foreign rows were opaque exclusions. ADDRESSABLE includes
unmeasured populations and is not a bindability claim.

Host: macOS 26.6.2 (25G83), arm64; Go 1.25.0; Apple Swift 6.3.3
(swiftlang-6.3.3.1.3); SDK 26.5. One full census was shared by the partition
checks; the deployment-target check performed its focused framework runs.
Process sampling found no competing census walker; sampling does not prove
host exclusivity. Raw JSON, source hashes, tool versions, expected/observed
sets, process samples and the outer gate are retained in
`~/tmp/agent-collab/swiftgo/phase-next-20260907/integration/receipt.json`.
Raw test JSON SHA-256:
`3b4ce84dd46aea51eefcd552a1bd6210b2d502f52fa9c38d2e70d7972362355f`.

## Bounded outcome

The corrected search compared 241 admitted initializer rows from 226 parents
against 2,870 accepted rows and found zero supported exact-name consumers.
Aliases, erased/generic consumers, witness calls and new getters remain
unresolved. No candidate crossed the runtime-experiment barrier; no constructor
experiment or generator relaxation was justified. This is a bounded negative,
not global impossibility.

The frozen fixture remains byte-identical, SHA-256
`add29b78f65dc24c99ce6996e527a0eadbc3285f44811904ff01b95bf30648ce`.
Raw census verdict logic and binding generator were preserved. No new assembly,
consumer dylib, cgo, or Swift binding-path shim was introduced. The unrelated
root sdkcensus binary and other untracked work remain unstaged. No push.
