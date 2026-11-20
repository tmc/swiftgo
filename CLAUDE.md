# swiftgo

`swiftgo` is a pure `CGO_ENABLED=0` Go<->Swift ABI interop runtime library for
macOS arm64 (the Swift counterpart to `../apple/objc`). Bindings generation,
`.swiftinterface` parsing, and symbol mangling live in `../swiftgen`
(`github.com/tmc/swiftgen`).

## Layout

- 13 public runtime packages: `swiftcall`, `swiftasync`, `swiftruntime`,
  `swiftclosure`, `swiftobjc`, `swiftarray`, `swiftstring`, `swifthashed`,
  `swiftkeypath`, `swiftmainloop`, `swiftdispatch`, `swiftopaque`,
  `swiftexistential`.
- Internal support packages: `internal/dl` (dynamic loading),
  `internal/fixture` (content-cached Swift fixture builder, strict skip helper,
  and malloc-zone leak balance checker), `internal/corecoverage`, and
  `internal/treecopy`.

## Verification

Run commands with `GOWORK=off`:

```sh
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off go vet ./...
GOWORK=off go test -count=1 ./...
```

- `go test -count=1 ./...` must run with `SWIFTGO_ALLOW_SKIP` unset and finish
  fast (<60s) with zero skipped tests.
- Every runtime package must build with `CGO_ENABLED=0` and zero dependencies
  on `swiftgen`, `swiftinterface`, `swiftmangle`, or Apple-framework-specific
  types (e.g., Foundation URL types belong in generated bindings, not here).

## Rules

- Follow Russ Cox style: minimal interfaces, clear error wrapping, concise
  `doc.go` comments, table-driven tests, and zero dead code.
- Never commit compiled binaries or edit `go.sum` directly (use `go mod tidy`).
- Put scratch/temp files under `~/tmp/swiftgo/<YYYYMMDD>-<topic>/`, never
  directly in `~/tmp` or `/tmp`.
- Commit with atomic golang-style messages (`pkg: summary`, <=72 chars).
