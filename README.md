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
for a future generator repository are recorded in
[`docs/specs/completion.md`](docs/specs/completion.md).

## Commands

```text
swiftgo inspect <interface> <Module>
swiftgo gen [-swiftflags list] [-swiftenv list] <interface> <Module> <library> -o <dir>
swiftgo verify <dir>
```

`gen` resolves every candidate symbol against the named library before emitting
a binding. `verify` runs the generated differential test against Swift.

The current status and ordered completion path are in
[`docs/specs/completion.md`](docs/specs/completion.md). Dated specifications are
measurement records; they are not substitutes for the living roadmap.
