# swiftgo

`swiftgo` is a Go implementation of a narrow, measured subset of the Swift ABI
on macOS arm64. Calls go from Go to exported Swift symbols through purego and
hand-written Go assembly. No compiled Swift shim is permitted on the call path.

The repository contains the complete direct-call stack:

- `swiftcall`: register, stack, self, indirect-result, and error-register calls;
- `swiftruntime`: metadata, value witnesses, conformances, and owned values;
- `swiftinterface`: `.swiftinterface` parsing and refusal classification;
- `swiftmangle`: symbol mangling and demangling;
- `swiftgen`: generation plus Swift differential tests;
- `swiftui`: the separately gated direct-call SwiftUI product.

Generation stays in this repository while generator changes require atomic
changes to runtime conventions and differential fixtures. `appledocs` may
provide SDK inventories or declaration discovery, but its compiled Swift bridge
generator is not the generator used by this project. The extraction conditions
for a future generator repository are recorded in the SUPERSEDED
[`docs/specs/completion.md`](docs/specs/completion.md), whose counts are a
2026-08-13 snapshot.

## Commands

```text
swiftgo inspect <interface> <Module>
swiftgo gen -macos <version> [-arch arm64|arm64e] [-imports list] [-select path]
    [-substitutions path] [-swiftflags list] [-swiftenv list] [-swiftimports list]
    <interface> <Module> <library> -o <dir>
swiftgo census -config path -o report.json
swiftgo ledger write -conformance path -o ledger.json
swiftgo ledger check -conformance path -ledger ledger.json
swiftgo verify <dir>
```

`inspect` assigns every declaration in an interface a verdict. `gen` resolves
every candidate symbol against the named library before emitting a binding;
`-macos` is required, because a declaration's availability cannot be decided
without a target. `census` classifies the interfaces named in a config and
writes the accepted/refused report. `ledger write` freezes a generated
`conformance.json` into the frozen ledger a module's denominator is checked
against, and `ledger check` reports the first divergence from it. `verify` runs
the generated differential test against Swift.

## Verifying

```text
go build ./... && CGO_ENABLED=0 go build ./...
go test -count=1 -timeout 90m ./...
go vet ./swiftui/
# release-adjacent tagged gates (slow):
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
go test -count=1 -tags swiftuioracle ./swiftui/ ./example/swiftuicounter
```

Two facts a newcomer needs.

`-timeout 90m` is load-bearing. The suite compiles Swift fixtures and runs
child `go test` processes for the mutation teeth; the 10m default panics
mid-suite, so a run without the flag reports a timeout rather than a result.

Skips are failures by default. A host missing `swiftc` or a macOS SDK cannot
run the differential tests, and a skip prints `ok` for the package, which is
indistinguishable from a real pass. Those sites now fail instead. Set
`SWIFTGO_ALLOW_SKIP=1` to permit environment skips on a bare checkout, a
non-darwin host, or a machine without Xcode — but only a run without
`SWIFTGO_ALLOW_SKIP` is evidence that the differentials executed.

### Which SDK the suite measures against

Framework `.swiftinterface` files are resolved from the SDK belonging to the
toolchain `xcode-select -p` reports — the same toolchain whose `swiftc`
compiles the fixtures. A host carrying several Xcode bundles (`Xcode-beta`,
`Xcode-rc`, `Xcode-old`) does not get one chosen by alphabetical accident, and
parsing an interface from a different SDK than the compiler that built the
fixture would report a toolchain difference as a swiftgo result. Set
`SWIFTGO_SDK` to a path or a fragment of one (`SWIFTGO_SDK=Xcode-beta`) to
measure against another SDK deliberately.

The current status, the milestone IDs and the cut lines are in
[`docs/specs/generic-interop-roadmap-2026-08-14.md`](docs/specs/generic-interop-roadmap-2026-08-14.md),
the governing roadmap; when anything else disagrees with it, it wins. Its
predecessor [`docs/specs/completion.md`](docs/specs/completion.md) is SUPERSEDED
and every count in it is a 2026-08-13 snapshot; it is kept because the roadmap
cites it by line. Dated specifications are measurement records; they are not
substitutes for the living roadmap.
