# URL.FormatStyle.Component raw-value boundary

The census refuses these exact identities:

```text
Foundation.URL.FormatStyle.Component.init?(rawValue: Swift.Int)
  receiver parent is not a resilient struct
Foundation.URL.FormatStyle.Component.rawValue.getter
  property accessor is unresolved or unsupported
Foundation.URL.FormatStyle.Component.description.getter
  property accessor is unresolved or unsupported
```

The SDK declares `Component` as a nested `Int`-backed enum with eight cases:
scheme, user, password, host, port, path, query, and fragment. The current
interface is the `extension Foundation.URL.FormatStyle` block at SDK line
17922; `Component` is an enum, not a struct. `swiftc -emit-silgen` measures
the direct routes:

```text
$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueAGSgSi_tcfC
(Int, @thin Component.Type) -> @out Optional<Component>

$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueSivg
(@in_guaranteed Component) -> Int

$s10Foundation3URLV11FormatStyleV9ComponentO11descriptionSSvg
(@in_guaranteed Component) -> @owned String
```

The native probe reports `MemoryLayout<Component>` size/stride/alignment as
1/1/1, but the enum is resilient and that layout is not a portable Go
contract. Its valid raw values are 1, 2, 4, 8, 16, 32, 64, and 128; 0, 3,
5, 6, 7, and 100 return `nil`. The raw-value initializer has an indirect
optional result; `rawValue` borrows the enum; and `description` returns owned
String storage. A small integer wrapper would silently bypass enum metadata
and invalid-value behavior.

The same unmeasured Component argument blocks five tracked constructors: the
four `displayWhen`/`omitWhen` rows on ComponentDisplayOption and
HostDisplayOption, plus HostDisplayOption's four-argument
`omitSpecificSubdomains` overload. The two-argument `omitSpecificSubdomains`
overload is separate and is already admitted; it does not establish a
Component representation.

A qualifying adapter needs explicit case constructors or a checked raw-value
model, native valid/invalid raw values for all eight cases, description
differentials, optional some/none and retained-result recovery, SDK layout
drift checks, and a mutant that maps raw integers to the wrong case. The
current `enumShape` implementation searches only `ScopeTopLevel` declarations
(`swiftgen/shape.go:777-788`), so it does not reach this nested enum. It also
needs a generator route for a nested resilient enum; the existing enum shape
route only resolves top-level module enums. Until those controls and the
nested nominal route exist, these rows remain refused.

## 2026-09-14 audit

A fresh `swiftc -emit-silgen` probe confirms that the missing route is not just
a parser spelling issue. The imported entry points have these conventions:

```text
Component.description       (@in_guaranteed Component) -> @owned String
Component.rawValue          (@in_guaranteed Component) -> Int
Component.init?(rawValue:) (Int, @thin Component.Type) -> @out Optional<Component>
ComponentDisplayOption.displayWhen
  (@in_guaranteed Component, @guaranteed Set<String>,
   @thin ComponentDisplayOption.Type) -> @out ComponentDisplayOption
```

The interface declares `Component` as a resilient enum (`public enum
Component : Swift.Int`), without `@frozen`. The parser records that nested
nominal, but does not enumerate its cases in the extension block, so extending
`enumShape` to look up the name would still have no case table with which to
construct a checked Go value. Treating the native `MemoryLayout` result of
1/1/1 as a byte tag would make the binding depend on a layout the SDK does not
promise.

The optional initializer also returns an indirect `Optional<Component>`, while
the two accessors borrow the enum. A valid implementation therefore needs a
managed representation with case validation, an indirect-result decoder, and
borrowed storage for every dependent constructor. No generator change is
justified by this audit; the five dependent rows remain blocked by the same
unmeasured resilient-enum representation.
