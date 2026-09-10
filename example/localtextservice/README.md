# Local text service

This example builds a small Swift service, generates its Go binding, and runs
the Go program against that newly built image.

From the repository root:

```
example/localtextservice/run.sh
```

The program first rejects an invalid configuration, then configures the same
service instance and transforms the fixed local text. It waits for the pending
async operation, records two Swift progress callbacks, and verifies that both
the callback context and the receiver are released before it exits.

The script requires macOS on arm64 with `swiftc` and Go. It creates ignored
build and generated-binding directories under this example; no generated Go
source is checked in.
