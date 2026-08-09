# swiftprobe

On macOS arm64 with cgo enabled:

```sh
cd internal/swiftprobe/cmd/swiftprobe
go run .
```

The command opens a SwiftUI Button built directly from Go. Each click updates
the window title and writes `swiftprobe: button clicked N` to standard error.
Close the window to exit.

This is an internal manual probe, not the public `swiftui` API.
