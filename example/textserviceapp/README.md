# SwiftGo text service app

This macOS application composes a generated SwiftUI helper with the generated
local text service. Enter text, choose Unicode-scalar or UTF-8-byte units, and
press **Process**. Go owns the request state and asks the Swift service for a
deterministic score based on that unit count.

Build and package it on macOS arm64:

```sh
GOWORK=off CGO_ENABLED=0 ./example/textserviceapp/package-app.sh
open example/textserviceapp/build/TextServiceApp.app
```

`TextServiceApp.swift` is a concrete Swift-owned `Binding<String>` adapter.
It is not direct generated support for generic `Binding.init` or dynamic actor
isolation. Programmatic controls exercise the same model actions as the view,
but keyboard input, focus, and selection remain unmeasured.
