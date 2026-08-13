# T30 — `Binding<Bool>` and Toggle input

## Verdict

`Binding<Bool>` is **PROVED and public**. Its one-byte indirect getter and
setter use the same measured Binding closure context as `Binding<Int>`, with
byte-width loads and stores. `TestBoolBindingOracle` crosses both exported
`wrappedValue` accessors, checks two cells remain independent, and confirms a
closed binding rejects reads.

`Toggle` is **PROVED and public as `App.Toggle(string, *BoolBinding)`**.
The exported `Toggle<Text>.init(_:isOn:)` is constructible with the direct
`Binding<Bool>` value. An in-process AppKit press calls the hand-built setter
and flips the Go-owned cell. The host's before/after PNG remains identical
without `Host.Replace`, so that state change did not invalidate this direct
SwiftUI tree. The public oracle performs the proved immediate-mode follow-up:
it presses a direct Toggle through an in-process NSEvent, reads the changed
Go-owned `BoolBinding`, rebuilds with `Host.Replace`, and requires a different
render.

## Mutation

`TestToggleMutation` deliberately supplies a second binding while the oracle
expects the first to change. Its child process must print:

```text
swiftgo v2 Toggle swapped-binding mutation active
```

## Wall

Route D establishes input delivery into Go state, but not observation or graph
invalidation. The next route must attach that state to SwiftUI's dependency
graph; calling a Binding setter alone is insufficient.
