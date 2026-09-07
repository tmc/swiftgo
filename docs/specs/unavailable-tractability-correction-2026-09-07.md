# Unavailable does not prove symbol absence

This corrects the `not-on-this-platform` tractability basis in SwiftGo
`b15446aee1cbb5189415fa8a572a0bf616fdeffc`. It does not change the generator's
availability refusal or the census's `reachabilityFor` verdict.

**SOURCE-REFUTED:** the universal claim that an unavailable attribute means
there is no macOS version on which the SDK vends a symbol. The attribute is a
source availability restriction. Swift can preserve unavailable declarations
for load-time ABI compatibility. Whether a particular SDK declaration has a
symbol, executable behavior, and a safe Go binding remains **UNMEASURED**.

At retained Swift source `0b01a01b4eac3d56c2c29d4686fb191762d0d2b7`:

- `lib/AST/Availability.cpp:430-438` explicitly requires ABI compatibility for
  universal and platform unavailability. Lines 502 and 510 select
  `AlwaysUnavailableABICompatible`, distinct from `AlwaysUnavailable`.
- Lines 549-566 default unavailable-declaration optimization to `None` and
  preserve ABI-compatible declarations during lowering. `Complete` can omit
  them. Lines 569-577 separately select runtime trap stubs in `Stub` mode.
- `lib/SILGen/SILGenFunction.cpp:1180-1187` conditionally emits the unavailable
  trap call, then emits the actual function body. These operations demonstrate
  mode-dependent behavior; they do not establish a shipping SDK's build mode.
- `test/IRGen/unavailable_decl_optimization_complete.swift:1-17` has explicit
  no-strip symbol expectations for `@available(*, unavailable)` declarations,
  including `$s4Test15unavailableFuncyyF`. The corresponding strip expectations
  omit the names. This test was read, not executed in this audit.

Those operations refute the attribute-to-absent-symbol inference. They do not
prove any retained SDK row callable. `ADDRESSABLE` follows the Class contract's
explicit evidence default after the IMPOSSIBLE basis fails. It is not a new
availability policy or a binding implementation.

The retained modified-accd4ef detail JSONL has SHA-256
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
It contains 50,694 rows, 47,824 refusals and 3,626 refusal reasons. Excluding
1,696 foreign-extension rows opaquely leaves 46,128 refused rows and 3,439
reasons. The literal mechanism predicate touches 1,499 rows: 1,495 with
`unavailable: unavailable on macOS` and four with
`unavailable: unavailable on every platform`. This is a retained measurement,
not a fresh census of the correction commit. Foreign-extension scope remains
unresolved.

Reproduce the focused retained-population regression without an SDK scan:

```sh
SWIFTGO_UNAVAILABLE_CORPUS=$HOME/tmp/claude-p0/census-detail-accd4ef.jsonl \
  GOMAXPROCS=4 GOWORK=off go test -count=1 -timeout 90m ./cmd/sdkcensus \
  -run '^TestUnavailable'
```

In an isolated archive of the stated SwiftGo pin with this correction applied,
both named tests ran and passed with no skips. Restoring the IMPOSSIBLE class
made both fail; suppressing the report's UNMEASURED note made the retained
corpus test fail. Each mutation was restored with `cp` and checked with
`diff -q`; both tests then passed again. The live census parity gate was updated
with an explicit unavailable exception and a nonzero population guard. It was
compiled as part of the focused runs, not executed. No SDK scan, Swift build,
runtime probe, or frozen-fixture change was made. Remaining mechanisms and
rule rejection boundaries are not certified by this correction.

Artifacts: `~/tmp/agent-collab/swiftgo/remaining-mechanisms-20260907-073545/`.
`reproduce.py` verifies pinned source and corpus counts; `reproduction.log`
contains hashes and line-numbered source evidence. Focused test logs are
`green.jsonl`, `class-red.jsonl`, `report-red.jsonl`, and `restored.jsonl`.
