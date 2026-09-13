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
