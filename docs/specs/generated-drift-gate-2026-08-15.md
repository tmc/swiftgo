# Committed generator output: drift gate

2026-08-15. Branch `main-pi-session`, base `c34e274`.

## 1. The drift

`example/coreml/coreml.go@e548982a35f0` and `example/cryptokit/cryptokit.go@e548982a35f0` were the only
committed swiftgen output outside `testdata`. Both still carried the shape G2h
removed — an `init` that opened the image and panicked on failure — and a
package doc claiming every symbol resolves at init. No `go:generate` directive
existed in either directory and no test referenced them, so nothing could see
the drift. [PROVED: `grep -rn "go:generate"` names only `swiftui/generate.go`;
`grep -rn "example/coreml\|example/cryptokit"` matched no Go file]

## 2. Regeneration is refused, not merely stale

The pinned F0 SDK is present on this host with the frozen hashes:

```text
$ shasum -a 256 $SDK/System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface
438e51dae27430fc2d243c9bf644f4106007e99a7958965c828af23926e82c90
$ shasum -a 256 $SDK/System/Library/Frameworks/CoreML.framework/Versions/A/Modules/CoreML.swiftmodule/arm64e-apple-macos.swiftinterface
2d957bab68035c3cc2865ef4cce224dc710ca4d51d4c3bd7956d060b72e0dcb9
```

with `$SDK` = `/Applications/Xcode-beta.app/.../MacOSX27.0.sdk`. [PROVED]

The current generator refuses both interfaces before probing a single symbol:

```text
$ go run ./cmd/swiftgo gen -macos 26.0 $SDK/.../CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface CryptoKit /System/Library/Frameworks/CryptoKit.framework/CryptoKit -o /tmp/x
swiftgo: ...: interface header: target "arm64e-apple-macos27.0" is arm64e; swiftgo generates for arm64 only
$ go run ./cmd/swiftgo gen -macos 26.0 $SDK/.../CoreML.swiftmodule/arm64e-apple-macos.swiftinterface CoreML /System/Library/Frameworks/CoreML.framework/CoreML -o /tmp/x
swiftgo: ...: interface header: target "arm64e-apple-macos27.0" is arm64e; swiftgo generates for arm64 only
```

[PROVED: both commands, exit 1]

The SDK publishes no arm64 macOS interface for either framework; the four
interfaces per module are `arm64e-apple-macos`, `arm64e-apple-ios-macabi`,
`x86_64-apple-macos`, `x86_64-apple-ios-macabi`, and the x86_64 one is refused
for its architecture too. [PROVED: `ls` of both `.swiftmodule` directories, and
the x86_64 refusal `target "x86_64-apple-macos27.0" is x86_64`]

This is the F0 arm64e/arm64 tension, already recorded in
`docs/specs/f0-apple-selection-2026-08-14.md` section 2. [READ]

Therefore deliverable "regenerate both packages" is not achievable: the
generator cannot emit them at all. Both files were deleted. They are output no
tool in the tree can produce, describing a runtime contract that no longer
exists; keeping them is a standing false claim. They remain in history at
`c34e274`. [PROVED: `git rm`]

## 3. The gate

`swiftgen/drift_darwin_test.go`, `TestCommittedOutputIsCurrent`. It walks the
repository (skipping `.git`, `testdata`, `node_modules`) for `.go` files whose
first bytes are the generator banner, and for each directory holding one:

- no `swiftgen.json` beside it is a FAILURE naming the file and demanding either
  the manifest or the package's deletion — the exact state `example/coreml` was
  in;
- a manifest whose interface or library is absent on this host is a loud skip,
  logged as `SKIPPED, which is not evidence`;
- otherwise the package is regenerated into a temporary directory with the built
  `cmd/swiftgo`, and every listed file must match byte for byte. A mismatch
  names the stale file and prints the `go run ./cmd/swiftgo gen ...` line that
  refreshes it. A banner file the manifest omits, a file the generator has
  started emitting, and a file it has stopped emitting are each failures too.

Over the repository today it finds 0 generated packages and passes. That pass is
vacuous and is disclosed as such: the test logs `generated packages outside
testdata: 0`. Its value is prospective — the next committed generator output
fails immediately unless it carries a manifest and matches.

## 4. Teeth

`swiftgen/drift_teeth_darwin_test.go`, `TestCommittedOutputDriftTeeth`. Because
no Apple framework can be generated, the teeth build a scratch tree from the
swiftfixture: the generator emits a real package into
`<tmp>/example/swiftfixture` with a manifest, and the gate runs over that root.

Null control first: the gate must find exactly one package, skip none, and
report no failure. Each case then perturbs one thing on a fresh scratch copy and
requires a failure naming it.

```text
--- PASS: TestCommittedOutputDriftTeeth (4.78s)
    --- PASS: .../committed_file_differs_from_the_generator's_output (0.84s)
    --- PASS: .../manifest_absent (0.60s)
    --- PASS: .../committed_file_not_listed_in_the_manifest (0.81s)
    --- PASS: .../committed_file_deleted (0.83s)
    --- PASS: .../manifest_names_an_interface_the_generator_refuses (0.83s)
```

[PROVED: `go test -count=1 -run TestCommittedOutput -v ./swiftgen/`]

The first case is the drift gate proper: `// drift` appended to
`swiftfixture.go`, read back off disk before the gate runs, and the failure must
contain `swiftfixture.go`, `is stale` and `go run ./cmd/swiftgo`. The last case
separates a refused input from an absent one: a manifest naming an
ungeneratable interface must fail as `cannot be regenerated`, never skip.

Before the two packages were deleted, the gate ran red over the real tree with
exactly the message it is built to print:

```text
--- FAIL: TestCommittedOutputIsCurrent (0.23s)
    ../example/coreml/coreml.go is swiftgen output but ../example/coreml has no swiftgen.json, ...
    ../example/cryptokit/cryptokit.go is swiftgen output but ../example/cryptokit has no swiftgen.json, ...
```

[PROVED: run at the deletion's parent commit state]

## 5. Repository state

```text
$ gofmt -l . | wc -l
       0
$ go build ./...
$ go test -count=1 ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	536.218s
```

[PROVED]
