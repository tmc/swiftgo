# URL filesystem-pointer initializer boundary

The installed arm64e Foundation interface declares:

```swift
public init(fileURLWithFileSystemRepresentation path:
              Swift.UnsafePointer<Swift.Int8>,
            isDirectory: Swift.Bool,
            relativeTo base: __shared Foundation.URL?)
```

The exact symbol and direct convention are:

```text
Foundation.URL.init(fileURLWithFileSystemRepresentation: Swift.UnsafePointer<Swift.Int8>, isDirectory: Swift.Bool, relativeTo: Foundation.URL?)
$s10Foundation3URLV35fileURLWithFileSystemRepresentation11isDirectory10relativeToACSPys4Int8VG_SbACSghtcfC

(UnsafePointer<Int8>, Swift.Bool,
 @in_guaranteed Optional<Foundation.URL>,
 @thin Foundation.URL.Type)
    -> @out Foundation.URL
```

This is a distinct borrowed-pointer boundary. The path is a raw pointer with
no length or ownership in the Swift ABI; the callee reads it during the call
and does not retain it. The base is borrowed optional resilient URL storage,
and the result is an owned resilient URL in indirect result storage. The
current generator has no measured `UnsafePointer<Int8>` argument contract and
cannot combine it with this foreign optional URL argument.

The original census classified this declaration as `generic: generic
signature`, which was a parser defect caused by treating the concrete
`UnsafePointer<Int8>` parameter spelling as a generic declaration. After the
classifier fix and regeneration, the row is refused as `initializer is
ambiguous or unsupported`; the ABI boundary and refusal remain unchanged.

A native control using `withCString` over `/etc/hosts` returns `/etc/hosts`
for both `isDirectory` values and for nil or `/tmp/` bases; the directory bit
changes `hasDirectoryPath` from false to true. The base does not affect an
absolute path, so a future differential must include relative paths as well.

An adapter would need to define pointer lifetime and NUL termination, copy or
pin the bytes through the call, reject nil/closed/foreign bases, vary the
directory flag and relative paths, and destroy 256 returned URLs under an
all-zone recovery gate. Until that contract and native controls exist, the
identity remains refused; source-level compatibility is not ABI qualification.
