# Final local completion audit

The audit was run from clean HEAD `bb1119d7ead9e466fdd40a4cddd0ef89ae7324fd`.
[PROVED]

## Required local commands

[PROVED] Each command exited successfully; empty build/vet output is retained
in the corresponding audit file under
`~/tmp/swiftgo-final-audit-20260813/`.

```text
go build ./...                                      PASS
CGO_ENABLED=0 go build ./...                        PASS
go test -count=1 ./...                              PASS
go test -count=1 -tags swiftuioracle ./swiftui/    PASS (72.978s)
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
                                                     PASS (43.822s)
go vet ./swiftui/                                  PASS
```

[PROVED] The deterministic string gate passed twice in the same audit period:

```text
go test -count=2 -run '^(TestExtractionBalance|TestLargeStringBalance)$' ./swiftstring
ok github.com/tmc/swiftgo/swiftstring 1.319s
```

## Census and external MLX replay

[PROVED] The exact G0 command read back:

```text
swiftfixture                58/227
CryptoKit-sdk27-host26.6.1   0/527
CoreML-sdk27-host26.6.1      0/383
```

The system rows remain explicitly SDK-27 declarations probed against host
26.6.1 runtime images. [PROVED]

[PROVED] The retained G5 replay using the checked-in
`swiftgen/testdata/mlx-u1a-selection.json` read back `3 accepted, 1080
refused, total 1083`, with exactly:

```text
MLX.MLXArray.init(_: Swift.Int)
MLX.MLXArray.size.getter
MLX.MLXArray.ndim.getter
```

`go run ./cmd/swiftgo verify` passed `TestDifferential`. The separate
`CGO_ENABLED=0` consumer ran with `size=1 ndim=0`; `otool -L` listed only
`libSystem.B.dylib` and `libresolv.9.dylib`. [PROVED]

Audit artifacts are retained at
`~/tmp/swiftgo-final-audit-20260813/` and the MLX replay at
`~/tmp/swiftgo-g5-mlx-20260813-run2/`. [PROVED]

## Remaining boundary

[PROVED] S0 is complete, S1 withdrawn, S2-S4 are locally complete, and
G0/G3/U1a/G5 are complete for their stated closures. [READ: canonical
`docs/specs/completion.md` and dated reports]

[PROVED] S5 is not complete: the current machine supplies only macOS 26.6.1
arm64, with no second runtime or physical Add/Reset/Quit operator. The exact
runner and result schema are in
`docs/specs/s5-compatibility-handoff-2026-08-13.md`.

[INFERRED] The project cannot claim full completion until that external S5
evidence is supplied. No focus or activation workaround is part of the
remaining action.
