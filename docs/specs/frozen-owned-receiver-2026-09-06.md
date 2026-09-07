# A frozen receiver can hold an owned value

Measured 2026-09-06 in `/Volumes/tmc/go/src/github.com/tmc/swiftgo`, branch
`main-pi-session`, based on `accd4efde6ad071ab65b869c9c6b5b5fb795c5fa` plus
`swiftgen/frozen_owned_darwin_arm64_test.go` (Git blob
`79f5f8f77e5da7fb788bb9468416380a69aae749`). Concurrent census edits do not change
the carrier or generator. Host m4max.local, macOS 26.6.2 (25G83), arm64, Swift
6.3.3, MacOSX SDK 26.5. Both runtime tests below passed with `CGO_ENABLED=0`.

## Result and scope

Yes, a frozen (non-resilient) parent can supply an owned receiver value. The
shipping SDK declares `@frozen public struct EventModifiers: Swift.OptionSet`
with one stored `Swift.Int` field, `rawValue`, and `init(rawValue:)` in
SwiftUICore's arm64e swiftinterface, lines 213–215. Its metadata reports an
eight-byte trivial layout on this host.

The test calls the shipping initializer directly, receives the value in x0,
stores it in a managed buffer, invokes the InitializeWithCopy value witness,
destroys the original, reads the copy's rawValue getter with self in x0, and
destroys the copy. It checks three nonzero values: 1, 37 and 129. All three
round-trip after the original is destroyed.

The existing `TestFrozenEventModifiersUsesX0ForSelf` independently constructs
37 and reads 37 with self in x0. Both attempted x20 representations (word and
pointer) read zero: two controlled calls, not a zero-row search.

This is one concrete trivial layout, not proof of general frozen lowering or
nontrivial ownership balance. Destroy witnesses are invoked and return without
error, but this trivial type has no retained payload whose release count could
be observed. Omitting destruction is not claimed to be detected by this test.
No generator refusal is lifted. No generated Swift, cgo, @_cdecl, new assembly,
or project-owned library is used by this probe.

## Reproduction and controls

```sh
GOWORK=off CGO_ENABLED=0 go test -count=1 -timeout 90m ./swiftgen \
  -run '^TestFrozen(ReceiverOwnedValue|EventModifiersUsesX0ForSelf)$' -v
```

Two mutations were personally observed failing in the detached scratch tree
`~/tmp/agent-collab/swiftgo/20260906-FD08D5CA-mutations/tree`, based on the same
commit and a copy of the new test:

- Replace `swiftcall.Call(getter, 0, &getterArgs, 1)` with a call passing the
  value in x20 and no x0 argument: getter returns 0, expected 1; exit 1.
- Omit `typ.Copy(copy.Pointer(), original.Pointer())`: the copy stays zero,
  getter returns 0, expected 1; exit 1.

Each source mutation was restored with a backup copy and `diff -q` verification.
Logs and the mutation driver are retained alongside that scratch tree. The
unmutated tests were rerun green in the main checkout with cgo disabled.

## What remains unmeasured

The blocker for this layout is the generated receiver representation: the
resilient value path carries storage through x20, whereas this measured frozen
getter consumes a value word in x0. The result convention and self convention
are distinct obligations; knowing how an initializer returns is insufficient.

`initResult` has narrow compiled-IR evidence for all-Int memberwise fixtures,
but initializer parameter count does not determine arbitrary stored layout.
It must not become a universal frozen-layout inference when admission expands.
Enums, reference-containing frozen structs, generic metadata/witness arguments,
consuming receivers and other register layouts remain outside this result.
`ParentGeneric` is a separate fact from resilience; the handoff's description
of item 6 as being about frozen and generic refusal strings conflated them.
This existential counterexample does not resolve generic receiver support.

No SDK-wide acceptance gain is measured here. The foreign-extension scope
decision remains escalated and does not affect this direct call to a type's own
initializer and getter.
