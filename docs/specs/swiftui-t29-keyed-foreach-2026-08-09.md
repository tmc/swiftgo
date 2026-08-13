# T29 — Keyed `ForEach<[Int], Int, AnyView>` construction

## Verdict

**PROVED as a probe, not yet public API.** The generic collection-with-id
initializer is exported from SwiftUICore and can be called directly with a
Swift `Array<Int>`, `KeyPath<Int, Int>` for `\.self`, and an indirect generic
content closure returning `AnyView`.

The initializer is:

```text
$s7SwiftUI7ForEachVA2A4ViewR0_rlE_2id7contentACyxq_q0_Gx_s7KeyPathCy7ElementQzq_Gq0_AKctcfC
```

T29 has two independent key-path inputs. A test-only sibling bridge returns a
compiler-created `\.self` key path. The direct path builds the compiler's
24-byte relative pattern, including its persistent once token, and passes it
to stock `swift_getKeyPath`. Both build the same direct keyed `ForEach`, erase
it to `AnyView`, and render a nonblank PNG.

The initializer consumes its `@in Array<Int>` argument. The caller therefore
discards the Go-owned value buffer after a successful call; destroying it
would double-release storage owned by the `ForEach` result.

T29 also proves keyed state identity for the measured two-element shape. A
persistent host replaces `[0, 1]` with `[1, 0]`. Each root has a distinct
ordinary closure context and C view table. The replacement image equals a
fresh expected `[1, 0]` tree built with the original serials, so the stateful
leaf serial moves with its `Int` key rather than being reset from the
replacement values. A separately constructed fresh `[0, 1]` tree differs from
the persistent initial image, proving that this comparison can see a reset.

## Oracle and mutation

The render is a valid nonblank PNG, and its content closure is called fourteen
times by the observed four-root host/render path. The count establishes that
SwiftUI reached the hand-built indirect generic closure rather than merely
accepting the constructor value.

`TestT29ContentMutation` runs a child with an intentionally wrong expected
count and requires its own failure marker:

```text
swiftgo T29 content-count mutation active: got 14, want 15
```

`TestT29IdentityBreakMutation` changes only the replacement leaves from
`SUIIdentityLeaf` to byte-identical-body `SUIIdentityBreakLeaf`. It requires
the keyed-state comparison itself to fail with:

```text
swiftgo T29 identity-break mutation active: keyed state did not follow its key
```

## Scope

This proves only two `Int` elements and `\.self` keys, under root replacement
in one host. It does not establish arbitrary key types, insertion/removal,
duplicate-key behavior, or a public API. It proves the construction boundary
and the measured reorder identity boundary: generic initializer export, array
metadata and conformances, `\.self` key-path construction, ownership of the
consumed array, indirect content closure, and key-carried state for `[0, 1]`
to `[1, 0]`.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT29' ./internal/swiftuiprobe
```
