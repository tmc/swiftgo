# Binding<String> TextField bridge

This experimental example puts a native SwiftUI `TextField` on screen. Its
value lives in Go callbacks created by the generated `bindingbridge` package.

Run it on macOS arm64 with the current Swift toolchain:

```sh
cd example/bindingbridge
CGO_ENABLED=0 ./build.sh
CGO_ENABLED=0 go run -tags=bindingbridgeexample .
```

Type in the field, then close its window. The program prints the value received
by the generated Go setter callback.

`BindingBridge.swift` is a shipped, concrete Swift-owned helper that builds
`Binding<String>` and its `@isolated(any) @Sendable` adaptation. It is built
with this example and is not direct generated support for generic
`Binding.init`. The qualified construction path uses nil isolation; it does not
claim dynamic actor isolation.

The build script regenerates the Go package from the helper's emitted interface
and does not use a temporary absolute path. It intentionally leaves `build/`
and `bindingbridge/` untracked so each run is fresh.
