# Remaining URLResourceValues representation boundary

The remaining census rows in this cluster are refused as `unsupported property
type`:

- `allValues: [URLResourceKey: Any]`
- `fileResourceIdentifier: (any NSCopying & NSSecureCoding & NSObjectProtocol)?`
- `volumeIdentifier: (any NSCopying & NSSecureCoding & NSObjectProtocol)?`
- `generationIdentifier: (any NSCopying & NSSecureCoding & NSObjectProtocol)?`
- `ubiquitousItemDownloadingError: NSError?`
- `ubiquitousItemUploadingError: NSError?`

The current generated Foundation census identifies `allValues` as row 4853
and refuses it for the exact reason `unsupported property type`. The pinned
arm64e interface declares it at line 15824. This is a nonoptional, owned
dictionary result; it is a separate ABI route from
`quarantineProperties`, whose getter returns an optional dictionary and whose
setter consumes an optional dictionary. An adapter qualified for the latter
must not be counted as coverage for `allValues`.

The exact measured symbols are:

```
$s10Foundation17URLResourceValuesV03allC0SDySo16NSURLResourceKeyaypGvg
$s10Foundation17URLResourceValuesV22fileResourceIdentifierSo9NSCopying_So14NSSecureCodingSo8NSObjectpSgvg
$s10Foundation17URLResourceValuesV16volumeIdentifierSo9NSCopying_So14NSSecureCodingSo8NSObjectpSgvg
$s10Foundation17URLResourceValuesV20generationIdentifierSo9NSCopying_So14NSSecureCodingSo8NSObjectpSgvg
$s10Foundation17URLResourceValuesV30ubiquitousItemDownloadingErrorSo7NSErrorCSgvg
$s10Foundation17URLResourceValuesV28ubiquitousItemUploadingErrorSo7NSErrorCSgvg
```

IR measures `allValues` as a one-word dictionary bridge object and both
ubiquitous error properties as one-word optional Objective-C `NSError` object
pointers from resilient `URLResourceValues` self. The three identifiers are
one-word optional Objective-C existential containers, as documented by their
`NSCopying & NSSecureCoding & NSObjectProtocol` result types.

These are distinct adapter requirements. `allValues` needs a Swift
`Dictionary<URLResourceKey, Any>` bridge that preserves arbitrary existential
values. The two error properties need managed NSError identity and
retain/release. The three identifiers need existential extraction and an
object lifetime contract. A Go map, error value, or raw pointer would not
preserve those semantics.

Before admitting any member, its adapter must have a native differential gate
for nil/some and concrete Foundation object classes, retain/read-after-close
controls, foreign-object rejection, repeated getter allocation balance, and
mutants for the optional tag/payload or object word. Until those adapters are
separately measured, all six census refusals remain correct.
