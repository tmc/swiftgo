# URLResourceValues Objective-C identifier boundary

`URLResourceValues.fileResourceIdentifier`, `volumeIdentifier`, and
`generationIdentifier` each return an optional Objective-C existential:

```
any NSCopying & NSSecureCoding & NSObjectProtocol
```

The current Foundation census refuses the exact getter identities as
`unsupported property type` (rows 4878, 4879, and 4892). The pinned interface
declares them as `(...)?` get-only properties at lines 15915, 15918, and
15965. The composition is class-constrained: the compiler reports an 8-byte
optional and an 8-byte existential, with the optional's extra-inhabitant nil
representation. That word is an Objective-C object reference; it is not a
Go pointer whose ownership can be inferred from its size.

The measured arm64e getter symbols and SIL convention are:

```
$s10Foundation17URLResourceValuesV22fileResourceIdentifierSo9NSCopying_So14NSSecureCodingSo8NSObjectpSgvg
$s10Foundation17URLResourceValuesV16volumeIdentifierSo9NSCopying_So14NSSecureCodingSo8NSObjectpSgvg
$s10Foundation17URLResourceValuesV20generationIdentifierSo9NSCopying_So14NSSecureCodingSo8NSObjectpSgvg
@convention(method) (@in_guaranteed URLResourceValues) ->
  @owned Optional<any NSCopying & NSSecureCoding & NSObjectProtocol>
```

The generator has no qualified representation for that container or for its
copy/coding/object lifetime. A native probe of an empty `URLResourceValues`
returns a non-nil `NSNull` object for each property; this is the `.some` arm,
not an observation of Optional.none. Reading the same keys from `/etc/hosts`
and from a newly-created temporary file returns a non-nil `__NSCFData` object
for each, so the native probe also supplies a concrete filesystem `.some` arm.
These fixtures establish only the dynamic classes and native values. They do
not qualify copying, secure-coding, or object retention across a Go close, and
this host has not supplied a genuine `.none` value for these keys. `fileSecurity`
is a separate optional `NSFileSecurity` class pointer with the same missing
managed-object lifetime path; `quarantineProperties` is another unsupported
typed Foundation value.

These rows remain refused. A future adapter must define the Objective-C
existential/class wrapper, retain and release behavior, nil/non-nil and closed
receiver controls, and a concrete Go-facing value contract. Its native gate
must compare each returned object's dynamic class and stable value semantics,
retain results after closing the `URLResourceValues` receiver, reject closed
and foreign receivers, and repeat 1,000 getter/close cycles with allocator
recovery accounting. It also needs a mutation control that swaps each getter
symbol independently. A parsed symbol or native nil/non-nil probe alone is
not enough to admit the properties.
