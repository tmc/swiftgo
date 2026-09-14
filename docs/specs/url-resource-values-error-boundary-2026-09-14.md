# URLResourceValues NSError accessor boundary

The Foundation census refuses these two URL-family accessors:

```text
Foundation.URLResourceValues.ubiquitousItemDownloadingError.getter
Foundation.URLResourceValues.ubiquitousItemUploadingError.getter
```

Both rows carry the exact reason `unsupported property type`. The installed
SDK exposes the accessors as:

```text
$s10Foundation17URLResourceValuesV30ubiquitousItemDownloadingErrorSo7NSErrorCSgvg
$s10Foundation17URLResourceValuesV28ubiquitousItemUploadingErrorSo7NSErrorCSgvg
```

SILGen gives both the same shape:

```text
(@in_guaranteed URLResourceValues) -> @owned Optional<NSError>
```

Native probes observed `.none` for an empty value and for the measured
`/etc/hosts` resource values. That establishes the nil path only. It does not
qualify the `.some(NSError)` path, Objective-C object ownership, or conversion
of the optional class reference into a Go value.

The generated Foundation package has no `NSError` object wrapper or
retain/release handle route. Its existing optional-property adapters cover
measured scalar and value payloads; they cannot reinterpret an owned
`Optional<NSError>` as one of those representations. The two rows therefore
share one unresolved class-adapter boundary rather than being two independent
optional-result implementations.

A safe admission needs a fixture that produces a non-nil downloading and
uploading error, confirms the returned NSError domain/code/userInfo, and closes
or releases the object exactly once. The generated gate must also cover nil,
closed and foreign `URLResourceValues` receivers, repeated get/close cycles,
and a wrong-symbol mutant. Until those controls exist, these rows remain
measured boundaries rather than generator opt-ins.
