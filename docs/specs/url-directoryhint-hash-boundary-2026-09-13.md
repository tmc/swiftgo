# URL.DirectoryHint hash boundary

The census refuses the remaining `DirectoryHint` value operations as follows:

```text
Foundation.URL.DirectoryHint.hash:into=Swift.Hasher#true
  receiver parent is not a resilient struct
Foundation.URL.DirectoryHint.hashValue.getter
  property accessor is unresolved or unsupported
```

`DirectoryHint` has four SDK cases (`isDirectory`, `notDirectory`,
`checkFileSystem`, and `inferFromPath`) but no public `rawValue` initializer or
getter. On the installed SDK, native measurement reports
`MemoryLayout<URL.DirectoryHint> = size 1, stride 1, alignment 1`; this is an
observation of this resilient build, not a portable Go representation.

The direct hash getter convention is:

```text
$s10Foundation3URLV13DirectoryHintO9hashValueSivg
(@in_guaranteed URL.DirectoryHint) -> Int
```

Equality is already separately documented and takes two borrowed operands plus
a thin metatype. The hash getter's one-byte native layout does not qualify
constructors or hashing: Go still lacks a stable way to construct the four
cases or carry the resilient enum metadata across SDKs. Hash values are also
process-dependent and are not a serialization contract.

A qualifying route would need explicit case constructors in a Swift adapter,
native equality/hash controls over all four cases, SDK/layout drift checks,
retained-value recovery, and a negative control that substitutes a raw integer
for the enum. Until then, the measured layout and getter symbol remain
diagnostic boundary evidence, not admission evidence.

## 2026-09-14 audit

The pinned arm64e Foundation interface declares `DirectoryHint` at line 16547
as a resilient nested enum with exactly the four cases above. `Equatable` and
`Hashable` are separate extension conformances at lines 22059-22061; there is
no `RawRepresentable` declaration or `rawValue` member for this type. The
interface therefore supplies case names but no integer construction contract.

A fresh `swiftc -emit-sil -O -enable-library-evolution` probe measured both
refused symbols independently:

```text
$s10Foundation3URLV13DirectoryHintO4hash4intoys6HasherVz_tF
  (@inout Swift.Hasher, @in_guaranteed Foundation.URL.DirectoryHint) -> ()
$s10Foundation3URLV13DirectoryHintO9hashValueSivg
  (@in_guaranteed Foundation.URL.DirectoryHint) -> Swift.Int
```

The native probe constructed each of the four cases, called both hashing
routes, and observed that `hashValue` and `Hasher.finalize()` agreed for each
case in that process. The resulting integers changed between processes, as
Swift's `Hasher` is seeded; they are not stable serialization values. The
probe also measured `MemoryLayout<URL.DirectoryHint>` as 1/1/1 (size/stride/
alignment), which is a diagnostic observation of this SDK build rather than a
Go ABI promise.

This confirms that `hash(into:)` and `hashValue` are distinct refused rows,
with distinct call conventions and different census reasons. It does not
make either row a constructor or representation witness. The four enum case
expressions are usable only inside Swift source; an adapter still needs an
explicit checked Go representation, case constructors, and semantic controls
for equality and both hash routes. The nested `Component` raw-value family is
documented separately in `url-formatstyle-component-rawvalue-boundary-2026-09-13.md`;
its `init?(rawValue:)` and `rawValue` getter must not be treated as a
DirectoryHint raw-value route.
