# URL.FormatStyle hash-value boundary

This slice covers the type-scope hash accessor:

```text
Foundation.URL.FormatStyle.hashValue.getter
```

The current Foundation census refuses it as `property accessor is unresolved
or unsupported`. This is distinct from the already documented hash accessors
on `ComponentDisplayOption` and `HostDisplayOption`, whose receiver paths
have different owned-value findings. It is also distinct from the extension
scope rows for other nested types.

The installed arm64e Foundation interface declares `FormatStyle` as a
`Codable`, `Hashable`, `Sendable` struct and puts this accessor beside its
initializer and Codable methods (MacOSX SDK interface, lines 17909--17917).
The direct symbol is:

```text
$s10Foundation3URLV11FormatStyleV9hashValueSivg
```

`swiftc -emit-silgen` measures the accessor as:

```text
(@in_guaranteed URL.FormatStyle) -> Int
```

The same SIL probe resolves the static equality symbol as:

```text
$s10Foundation3URLV11FormatStyleV2eeoiySbAE_AEtFZ
(@in_guaranteed URL.FormatStyle,
 @in_guaranteed URL.FormatStyle,
 @thin URL.FormatStyle.Type) -> Bool
```

An arm64 native probe constructed the default style and three styles with
different component policies. Repeated reads were stable within the process:

```text
defaults hash1=763910289694585724 hash2=763910289694585724
noScheme hash1=-5001662063212128551 hash2=-5001662063212128551
noPath hash1=-2764773776253766331 hash2=-2764773776253766331
noQuery hash1=669272762485108829 hash2=669272762485108829
equal defaults/defaults=true
equal defaults/noScheme=false
equal noPath/noQuery=false
```

The numeric hash values are process-seeded and are not cross-process test
vectors. The probe only establishes native behavior for values built by
Swift; it does not qualify a Go representation or a generated binding.

No admission is justified by this accessor alone. `FormatStyle` is a
resilient nested value with eight `ComponentDisplayOption` or
`HostDisplayOption` fields. A future route needs a measured constructor and
owned storage for every field, same-library and closed-handle lifetime
controls, in-process equality/hash controls, and a negative symbol-target
mutant. Its `encode(to:)`, `init(from:)`, and `hash(into:)` identities remain
separate Codable and inout boundaries; this document does not imply support
for them.
