# T14 — AnyView identity across root replacement

## Verdict

**PROVED for the root.** A persistent `NSHostingView<AnyView>` preserves the
state of a same-typed stateful root leaf when Go replaces `rootView` with a
newly constructed `AnyView` containing that leaf.

The test fixture initializes an `AnyView` storage slot with a SwiftUI view
whose `@State` value is assigned from a monotonically increasing counter. Go
constructs the host, calls the public `rootView` setter directly, and observes
the host through the existing deterministic AppKit bitmap-cache renderer.

| case | result |
| --- | --- |
| persistent host, same erased leaf | first and second PNG both 932 bytes |
| fresh host, same erased leaf | 1044-byte PNG, different from persistent |
| persistent host, different concrete erased root leaf | different PNG; mutation RED |

The fresh-host row is the discriminator control: without it, matching PNGs
would not establish state continuity. The break row changes only the concrete
leaf type inside `AnyView`; both leaves render the same `identity-<serial>`
text format, so the different image is a state reset rather than a label
change. The mutation exits with
`swiftgo T14 identity-break mutation active` only after observing the reset.

## Scope

This establishes root-level identity for the erase-first immediate-mode model.
It does not establish identity for a leaf nested inside the folded
`TupleView<(AnyView, AnyView)>` tree, attach Go-created `@State`, preserve
identity across reordered dynamic children, or establish `Binding`. Gate 5
retains the nested dynamic-child identity question.

The Swift fixture is test-only, hand-owned, and compiled only with
`SWIFTUI_ORACLE`. It is not a consumer artifact or a supported operation.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle \
  -run '^(TestT14AnyViewIdentity|TestT14AnyViewIdentityMutation)$' \
  ./internal/swiftuiprobe
```
