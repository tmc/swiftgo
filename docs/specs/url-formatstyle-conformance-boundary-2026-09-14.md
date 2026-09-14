# URL.FormatStyle conformance members boundary

Status: HOLD. The two extension members in this slice are measured at the
native ABI, but the generator refuses both before their argument and result
shapes are considered.

## Exact census rows

| Identity | Census reason |
| --- | --- |
| `Foundation.ext:URL.FormatStyle.format:=Foundation.URL#false->Swift.String` | `unsupported-shape: member of extension Foundation.URL.FormatStyle; extension has conformance` |
| `Foundation.ext:URL.FormatStyle.parseStrategy.getter` | `unsupported-shape: member of extension Foundation.URL.FormatStyle; extension has conformance` |

These are two identities in the `Foundation.URL.FormatStyle` conformance
extensions, not one generic `formatted` route. `format` implements
`Foundation.FormatStyle` and takes a URL. `parseStrategy` implements
`Foundation.ParseableFormatStyle` and returns the nested
`URL.ParseStrategy`.

## Native ABI

The pinned arm64e Foundation interface declares both members in separate
conformance extensions. A standalone `swiftc -emit-silgen` caller resolves
the direct entry points as:

```text
$s10Foundation3URLV11FormatStyleV6formatySSACF
(@in_guaranteed URL, @in_guaranteed URL.FormatStyle) -> @owned String

$s10Foundation3URLV11FormatStyleV13parseStrategyAC05ParseF0Vvg
(@in_guaranteed URL.FormatStyle) -> @out URL.ParseStrategy
```

The source declaration writes `format(_ value: URL) -> String`, while SIL
places the URL argument before the borrowed FormatStyle receiver. The getter
returns an indirect resilient `URL.ParseStrategy` value; it is not a pointer
that Go can treat as a string or integer. The `format` result is an owned
Swift String and needs the existing String-result ownership route.

## Native controls

On the pinned SDK, a native caller using
`URL.FormatStyle()` and `URL(string: "https://example.com/a?b=c")!` produced:

```text
https://example.com/a
ParseStrategy(scheme: required, user: optional, password: optional, host: required, port: optional, path: required, query: optional, fragment: optional)
```

The native control establishes the semantic distinction between the two
members only. It does not qualify a generated binding: no Go
`URL.FormatStyle` constructor is admitted, and `URL.ParseStrategy` itself
has unresolved construction and generic component routes.

## Qualification boundary

Lifting the extension-conformance gate for these rows would still require a
shared, qualified receiver path for `URL.FormatStyle`, then separate gates:

- `format`: URL values including Unicode and file URLs, String-result
  ownership, closed and foreign receiver guards, repeated calls, and a
  negative symbol-target control;
- `parseStrategy`: indirect result ownership, construction and close/reopen
  cycles for the returned `URL.ParseStrategy`, same-library and foreign
  receiver checks, and a negative control proving the `parseStrategy` symbol
  rather than the `format` symbol is called.

The `URL.FormatStyle` initializer, nested option values, and
`URL.ParseStrategy` generic component constructors are separate census rows
and remain separate prerequisites. A source-level conformance opt-in or a
successful Swift call would not qualify either row. No implementation is
landed in this slice.
