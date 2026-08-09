# T26 — Public Button action routing

## Verdict

**PROVED and graduated as `swiftui.App.Button(string, func())`.** A public
Button uses the `Button<Text>` initializer measured by T10. Its SwiftCC action
thunk receives the closure context in `x20` and enters the generated cgo
callback wrapper; the wrapper finds and invokes the Go action registered for
that context.

The API oracle hosts two public Buttons in one folded `VStack`. Before testing
them, it presses a Button with a C-sentinel callback in the same kind of host
and through the same in-process `NSEvent` route. It then presses the top and
bottom public Buttons by location and observes two distinct Go closures.

## Mutation

The mutation swaps the two Go actions at registration. The first location then
reaches the wrong closure and goes RED at the top-action assertion with
`swiftgo v2 Button swapped-action mutation active: Button top`.

## Lifetime

`Run` owns a Button action context for the lifetime of its callback. Closing
the Button's Swift view retires SwiftUI's action; when `Run` cleans up its
views, it releases the context and its destructor removes the Go registration.
There is no public press or event-loop API. The input route is test-only and
does not claim WindowServer or physical-input delivery.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestButton(Oracle|Mutation)?$' ./swiftui
```
