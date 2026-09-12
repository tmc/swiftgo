# SwiftUI Optional capability, 2026-08-22

## Result

The leaves path now owns Swift `Optional` values and uses that capability in
two consuming families:

- `SymbolRenderingMode.monochrome` with
  `AnyView.symbolRenderingMode(_:)`; and
- `Font.Weight.bold` with `AnyView.fontWeight(_:)`.

`swiftruntime` derives `Optional<T>` metadata from the runtime-reported
mangling of `T`, allocates storage from the Optional value witness table, and
stores `.some` and `.none` only through `T`'s single-payload witnesses. It has
separate copy and take constructors. The ownership test uses a nontrivial
Swift class payload whose deinitializer increments a counter: copy and take
each destroy the object exactly once, while none destroys no payload.

This is capability work on the generated-leaves path. It does not change the
earlier finding that Optional admits no SwiftUI framework declaration when
lifted alone, and it does not change the 452-row package-level census.

## Before and conservation

The baseline was commit `416b2fb`; the raw run is
`docs/specs/swiftui-optional-capability-evidence-2026-08-22.txt`:

| Artifact | Before | After | Gained | Lost | Changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| S1 calls | 26 | 30 | 4 | 0 | 0 |
| S1 lookups | 15 | 17 | 2 | 0 | 0 |
| Supported operations | 29 | 31 | 2 | 0 | 0 |

The six gained S1 identities are exactly the two payload metadata lookups, two
static getters, and two consumers named above. No common call plan changed.

Removing `View.FontWeightBold` from `operations.json`, regenerating, and
running `TestGeneratedSupported` made the gate fail on exactly the Font.Weight
metadata, getter, and consumer identities. Restoring the operation and
regenerating made the gate green. The same gate construction covers the first
family: each operation names its three backing identities, and no identity may
exist without either a Supported operation or a stated exemption.

## ABI and oracles

Fresh `-Onone -target arm64-apple-macos26.0` caller IR established two
different Optional call shapes before implementation:

- `Optional<SymbolRenderingMode>` is passed indirectly by pointer. Its getter
  writes through the indirect-result register.
- `Optional<Font.Weight>` is passed directly as an `i64` payload and an `i8`
  discriminator. Its getter returns a `double`.

The retained call plans name the exact getter, consumer, and opaque-result
descriptor symbols. The combined SwiftUI and SwiftUICore export list contained
65,594 lines; every named symbol was present, and a fabricated symbol was
absent.

Each oracle compiles and runs a fresh Swift program. It checks both the value
and nil encodings, and first requires Swift itself to distinguish the selected
value from another payload and from nil. On this host:

```text
SymbolRenderingMode: monochrome 00, hierarchical 02, none 08
Font.Weight: bold 9a9999999999d93f00, regular 000000000000000000,
             none 000000000000000001
```

These bytes are same-host observations, not stable-layout promises. Go
constructs the values through metadata and witnesses rather than encoding
them directly.

Getter and consumer teeth are separate for both families. Each subtest first
completes the unmodified public operation, then replaces only its target
symbol with a fabricated one and requires the error to name that mutation.
The Optional capability has its own source mutation tooth: changing the `.some`
case passed to `StoreSinglePayloadTag` from 0 to 1 makes the tag assertion and
both ownership assertions fail; the unmodified null control passes.

## Cost result

The requested economic comparison is **UNMEASURED**, not evidence for or
against amortization. The implementation of both families was interleaved
before the commits were separated, so their commit intervals are not
independent costs:

- baseline to the first-family commit: 591 seconds;
- capability commit to first-family commit: 88 seconds; and
- first-family commit to second-family commit: 121 seconds.

The 121-second second interval is only a landing interval: Font.Weight had
already been prototyped before the first-family commit, then removed and
reapplied to preserve atomic history. It therefore understates the second
family's work. The 591-second first interval includes shared capability work
and some Font.Weight work. No defensible split exists between unchanged
Optional reuse and the direct-register call-shape work. Consequently this
slice proves that one Optional capability works across both shapes, but it
does not answer whether a second family is substantially cheaper.

## Gates

The focused tagged command ran only these two families:

```sh
go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui \
  -run '^(TestSymbolRenderingMode|TestFontWeight)' -v
```

It passed both Swift oracles and all four getter/consumer mutation subtests.
The full tagged SwiftUI suite was **NOT RUN** while AE0DCC58 owned
`internal/swiftuiprobe`.

The package gates passed individually:

```sh
go test -count=1 -timeout 90m ./swiftruntime
go test -count=1 -timeout 90m ./swiftui
go test -count=1 -timeout 90m ./swiftgen
go test -count=1 -timeout 90m ./internal/cryptokit
```

The literal parallel `go test -count=1 -timeout 90m ./...` was **RED**:
`TestS1PathfinderCallTooth` reported that `swiftui.Run` was not on the process
main thread. The dedicated `./swiftui` invocation passed. This record does not
promote the package-local green into a full-repository green.

