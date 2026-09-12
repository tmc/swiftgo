# SwiftUI ToolbarRole.editor leaf, 2026-08-22

## Result

The generated-leaves path now exposes `View.ToolbarRoleEditor()`. It acquires
`ToolbarRole.editor` into value-witness-sized storage and passes that value to
the `AnyView.toolbarRole(_:)` consumer before destroying the borrowed role
value.

The family was selected from caller ABI, not from its four package-level
vocabulary rows. Fresh `-Onone` caller IR shows an indirect-result static
getter and a present consuming symbol with no second value, Optional,
collection, or builder dependency. This is one buildable family plus one real
consumer; it is not a claim about four independently served product rows.

## Conservation

| Artifact | Before | After | Gained | Lost | Changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| S1 calls | 24 | 26 | 2 | 0 | 0 |
| S1 lookups | 14 | 15 | 1 | 0 | 0 |
| Supported operations | 28 | 29 | 1 | 0 | 0 |

The three gained identities are exactly:

- `SwiftUI.ToolbarRole`;
- `static SwiftUI.ToolbarRole.editor.getter`; and
- `SwiftUI.View.toolbarRole(SwiftUI.ToolbarRole)`.

Removing the Supported operation and regenerating made
`TestGeneratedSupported` fail on all three identities as having neither a
Supported operation nor an exemption. Restoring the operation and regenerating
made the gate green. The two artifacts therefore conserve this addition in
both directions; the gate did not merely remain green around it.

The package-level census remains 452 by definition. Its strict service
relation counts exported package-level functions, while this consumer is a
method. No package-level served/unserved number moves, and none is presented as
a completion figure.

## ABI and ownership

The retained call plans name these compiler-emitted symbols:

```text
$s7SwiftUI11ToolbarRoleV6editorACvgZ
$s7SwiftUI4ViewPAAE11toolbarRoleyQrAA07ToolbarE0VF
$s7SwiftUI4ViewPAAE11toolbarRoleyQrAA07ToolbarE0VFQOMQ
```

The getter writes through the indirect-result register. The consumer receives
the role pointer in `x0`, `AnyView` metadata in `x1`, the `AnyView: View`
witness in `x2`, `self` in `x20`, and its opaque result through `x8`. The
combined SwiftUI and SwiftUICore runtime export list contained 65,594 lines
(`docs/specs/swiftui-toolbar-role-editor-evidence-2026-08-22.txt`);
all three symbols above were present and a fabricated symbol was absent.

`toolbarRoleValue` resolves the runtime metadata, allocates stride-sized and
aligned storage through `swiftruntime.NewManagedValue`, invokes the getter, and
marks the value initialized only after the call succeeds. Caller IR destroys
the role after the modifier call, so the Go path borrows the role into the
consumer and destroys it afterward. It does not assume a Go layout or transfer
ownership to the consumer.

The fresh Swift oracle measured:

```text
ToolbarRole.editor: size=1 stride=1 alignment=1 bytes=02
toolbarRole result: size=9 stride=16 alignment=8
```

The Go test obtains both layouts from runtime metadata and compares them with
that freshly compiled Swift program. It also compares the getter-produced byte
against Swift and requires a fabricated type lookup to fail. The byte is a
same-host oracle result, not a promised ABI layout.

One measured limit is explicit: on this host, a separate Swift probe produced
the same one-byte representation (`02`) for `ToolbarRole.automatic` and
`ToolbarRole.editor`. The value-byte oracle therefore cannot distinguish those
two currently equivalent representations. Exact identity routing is protected
separately: the getter tooth replaces only the generated editor getter symbol
with a fabricated symbol, and the consumer tooth independently replaces only
the modifier symbol. Each subtest first completes the unmutated public method,
then the mutant is caught by the test assertion naming that symbol.

## Tests

The focused Swift-oracle run executed only this new family, not the tagged
SwiftUI suite:

```sh
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui \
  -run '^TestToolbarRole' -v
```

It ran `TestToolbarRoleOracle` and both
`TestToolbarRoleMutation/{getter,consumer}` subtests successfully. `swiftc`
absence is a hard failure.

Generated-file byte stability and conservation:

```sh
go test -count=1 -timeout 90m ./swiftui \
  -run '^TestGenerated(Supported|S1CallPlans)$' -v
```

Repository gate:

```sh
go test -count=1 -timeout 90m ./...
```

The repository gate passed. The full tagged SwiftUI suite was **NOT RUN** while
AE0DCC58 owned `internal/swiftuiprobe`; the focused family test above does not
run that suite.

## Cost datapoint

The valid sibling-worktree baseline was retained at 17:16:18-0700. The focused
oracle, both teeth, regeneration, conservation mutation, package gate, and
full untagged repository gate were green by 17:24:14-0700: 476 seconds for one
family carrying two calls and one lookup. Prior family classification and this
record are excluded from that interval.

This is not directly comparable to the pathfinder's 293 seconds per simplest
leaf: ToolbarRole is one product method family, not one constructor leaf. The
new work that did not generalize from the pathfinder was runtime VWT storage,
a borrowed opaque value argument, a consumer opaque-result descriptor, a
freshly compiled Swift value/layout oracle, and independent teeth for getter
and consumer. The generation and two-way Supported conservation machinery did
generalize unchanged.

The earlier B3 framework-acceptance decline remains correct and is not
refuted. This increment answers a different question over the leaves product
path.
