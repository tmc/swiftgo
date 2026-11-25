# swiftgo

`swiftgo` is a pure `CGO_ENABLED=0` Go<->Swift ABI interop runtime library for
macOS arm64 (the Swift counterpart to `github.com/tmc/apple/objc`). macOS amd64
supports synchronous register-only word calls and UTF-8 String construction and
release. Bindings generation, `.swiftinterface` parsing, and symbol mangling
live in `github.com/tmc/swiftgen`. The pre-split repository history is preserved
on the `archive/pre-split` branch.

## Layout

- Root facade: `swiftgo` (`Library` with `WithAutoClose`, `BoundPlan`, `Value`
  with generic `As[T]` and `fmt.Stringer`, plus `Equatable[Self]` /
  `Comparable[Self]` / `Hashable[Self]` constraints).
- Toolchain: `go 1.27.0` (generic struct methods on `swiftasync.Stream[T].Map`,
  `swiftarray.Value.Each`, and `swiftgo.Value.As`; self-referential constraints;
  `iter.Seq2`, `io.ReadCloser`, `fmt.Stringer`, `encoding.TextMarshaler`,
  `io.WriterTo`, and `errors.AsType[*swiftruntime.SwiftError]`).
- 15 public runtime packages (17 total including root `swiftgo` and
  `swiftruntime/demangle`): `swiftbind`, `swiftcall`, `swiftasync`,
  `swiftruntime` (plus `swiftruntime/demangle` for optional toolchain
  `libswiftDemangle` discovery), `swiftclosure`, `swiftproto`, `swiftobjc`,
  `swiftarray`, `swiftstring`, `swifthashed`, `swiftkeypath`, `swiftmainloop`,
  `swiftdispatch`, `swiftopaque`, `swiftexistential`.
- Internal support packages: `internal/dl` (dynamic loading),
  `internal/machoexport` (pure-Go Mach-O export trie reader),
  `internal/fixture` (content-cached Swift fixture builder, strict skip helper,
  and malloc-zone leak balance checker), `internal/corecoverage`, and
  `internal/treecopy`.

## Verification Contract

Run all verification commands with `GOWORK=off` and `SWIFTGO_ALLOW_SKIP` unset:

```sh
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off go vet ./...
env -u SWIFTGO_ALLOW_SKIP GOWORK=off go test -count=1 -timeout 60s ./...
env -u SWIFTGO_ALLOW_SKIP GOWORK=off go test -race -count=1 -timeout 90s ./...
```

- **Fast, zero-skip gate**: `go test -count=1 -timeout 60s ./...` must pass with
  `SWIFTGO_ALLOW_SKIP` unset and zero skipped tests on macOS arm64.
- **Race cleanliness**: `go test -race -count=1 -timeout 90s ./...` must pass
  with zero data races.
- **Cross-GOOS fail-closed invariant** (`GOWORK=off GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build <pkg>`):
  - Every package must NEVER fail outside the Darwin carriers with undefined
    identifiers or missing-symbol errors in its own files.
  - Packages that do not import `swiftcall` in non-darwin files (such as
    `swiftasync`, `swiftmainloop`, `swiftarray`, `swiftstring`, `swifthashed`,
    `swiftobjc`, `swiftcall/capturestub`, `internal/dl`, `internal/machoexport`,
    `internal/corecoverage`, `internal/fixture`, `internal/treecopy`) must
    compile cleanly with fail-closed `*_unsupported.go` stubs (or an empty
    package for `swiftcall/capturestub`).
  - `swiftcall` (and packages that import it unconditionally, such as
    `swiftgo`, `swiftbind`, `swiftruntime`, `swiftruntime/demangle`,
    `swiftclosure`, `swiftproto`, `swiftkeypath`, `swiftdispatch`,
    `swiftopaque`, `swiftexistential`) must
    fail solely via `swiftcall`'s named compile-time refusal
    (`"swiftcall requires darwin/arm64 or darwin/amd64"`),
    asserted by `swiftcall.TestNamedPlatformRefusal`.
- **Runtime purity**:
  - Every runtime package must build with `CGO_ENABLED=0` and zero dependencies
    on `swiftgen`, `swiftinterface`, `swiftmangle`, or Apple-framework-specific
    types (e.g., Foundation URL types belong in generated bindings, not here).
  - Core runtime packages (including `swiftruntime`) must not import `os/exec`;
    toolchain discovery lives in `swiftruntime/demangle` and test fixtures.

## Rules

- Follow Russ Cox style: minimal interfaces, clear error wrapping, concise
  `doc.go` comments, table-driven tests, and zero dead code.
- `CLAUDE.md` is a relative symlink to `AGENTS.md`; edit `AGENTS.md` only.
- Never commit compiled binaries or edit `go.sum` directly (use `go mod tidy`).
- Keep scratch/temp files out of the repository (use `testing.T.TempDir` or
  the system temporary directory).
- Commit with atomic golang-style messages (`pkg: summary`, <=72 chars).
