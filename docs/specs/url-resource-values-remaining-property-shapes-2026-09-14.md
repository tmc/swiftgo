# URLResourceValues unsupported property shapes

The eight `URLResourceValues` properties in the census's
`unsupported property type` group are all refused as
`unsupported property type` in the Foundation census. There is no remaining
plain scalar getter in this group to admit with the existing valuechain
lowerings: the integer, Boolean, string, date, and nominal-value properties
already have separate measured routes.

The two newer macOS 26 accessors are separate census rows. A direct SILGen
probe now measures their symbols and receiver/result shapes:

```text
Foundation.URLResourceValues.ubiquitousItemIsSyncPaused.getter
  $s10Foundation17URLResourceValuesV26ubiquitousItemIsSyncPausedSbSgvg
  (@in_guaranteed URLResourceValues) -> Optional<Bool>
Foundation.URLResourceValues.ubiquitousItemSupportedSyncControls.getter
  $s10Foundation17URLResourceValuesV35ubiquitousItemSupportedSyncControlsSo013NSFileManagerfgH0VSgvg
  (@in_guaranteed URLResourceValues) -> Optional<NSFileManagerSupportedSyncControls>
```

The first result is the same one-word optional-Bool representation already
used by the measured `isDirectory` and `isRegularFile` routes. It is a
plausible narrow implementation candidate, but it still needs a generated
route and native some/none, closed/foreign, and repeated ownership controls.
The second result is an optional Objective-C imported nominal and remains in
the existential/ownership class below. Until the first route is qualified,
the census ledger retains both exact identities as refused.

The measurement came from this standalone probe compiled with the pinned
arm64e SDK (`swiftc -emit-silgen -target arm64-apple-macosx26.0`):

```swift
@inline(never) func paused(_ v: URLResourceValues) -> Bool? {
  v.ubiquitousItemIsSyncPaused
}
@inline(never) func controls(_ v: URLResourceValues)
  -> NSFileManagerSupportedSyncControls? {
  v.ubiquitousItemSupportedSyncControls
}
```

The generated SIL contains the two Foundation accessor references quoted
above. This is symbol and convention measurement only; it is not runtime
qualification and does not change the refusal ledger.

A native runtime probe of `URLResourceValues()` and of
`URL(fileURLWithPath: "/etc/hosts").resourceValues(forKeys: [.ubiquitousItemIsSyncPausedKey])`
returned `nil` in both cases. That supplies a stable `.none` control, but the
SDK offers no setter for this property, so a `.some(false)` or `.some(true)`
oracle is not available through the public construction path. A Go admission
would therefore need an explicit nil-only semantic control plus a getter
symbol mutant; it must not claim full optional-value coverage from the default
case alone.

The two `NSError?` properties are a separately measured pair within this
unsupported-property group:

```text
Foundation.URLResourceValues.ubiquitousItemDownloadingError.getter
  $s10Foundation17URLResourceValuesV30ubiquitousItemDownloadingErrorSo7NSErrorCSgvg
  (@in_guaranteed URLResourceValues) -> @owned Optional<NSError>
Foundation.URLResourceValues.ubiquitousItemUploadingError.getter
  $s10Foundation17URLResourceValuesV28ubiquitousItemUploadingErrorSo7NSErrorCSgvg
  (@in_guaranteed URLResourceValues) -> @owned Optional<NSError>
```

A native probe compiled with the pinned arm64e SDK returned `none` for both
properties on both `URLResourceValues()` and the values read from `/etc/hosts`
with the two corresponding resource keys. That is a measured nil control only.
It does not establish the non-nil object route: no public constructor in this
API makes an `NSError` value available for either field, and an accidental nil
return would satisfy the probe.

These accessors return an owned optional Objective-C class pointer from a
borrowed resilient value receiver. A future admission needs an explicit NSError
wrapper with retain/release and close behavior, a getter-symbol mutant,
closed/foreign receiver rejection, and a native non-nil differential obtained
from a controlled Foundation operation or fixture. It also needs repeated
getter cycles with held objects and recovery accounting. Until those controls
exist, these two identities remain refused; the nil probe must not be counted as
optional NSError coverage.

The exact refused identities are:

* `Foundation.URLResourceValues.allValues.getter`
* `Foundation.URLResourceValues.fileResourceIdentifier.getter`
* `Foundation.URLResourceValues.volumeIdentifier.getter`
* `Foundation.URLResourceValues.fileSecurity.getter,setter`
* `Foundation.URLResourceValues.generationIdentifier.getter`
* `Foundation.URLResourceValues.quarantineProperties.getter,setter`
* `Foundation.URLResourceValues.ubiquitousItemDownloadingError.getter`
* `Foundation.URLResourceValues.ubiquitousItemUploadingError.getter`

The pinned arm64e Foundation interface declares these at lines 15824,
15915, 15918, 15941, 15965, 15977, 16172, and 16175 respectively:

```swift
public var allValues: [Foundation.URLResourceKey : Any] { get }
public var fileResourceIdentifier: (any Foundation.NSCopying & Foundation.NSSecureCoding & ObjectiveC.NSObjectProtocol)? { get }
public var volumeIdentifier: (any Foundation.NSCopying & Foundation.NSSecureCoding & ObjectiveC.NSObjectProtocol)? { get }
public var fileSecurity: Foundation.NSFileSecurity? { get set }
public var generationIdentifier: (any Foundation.NSCopying & Foundation.NSSecureCoding & ObjectiveC.NSObjectProtocol)? { get }
public var quarantineProperties: [Swift.String : Any]? { get set }
public var ubiquitousItemDownloadingError: Foundation.NSError? { get }
public var ubiquitousItemUploadingError: Foundation.NSError? { get }
```

`allValues` and `quarantineProperties` require a qualified `[String : Any]`
representation, including dictionary storage and existential ownership.
The three identifier getters return an optional Objective-C existential; their
copying, secure-coding, retain/release, and optional-result conventions need a
managed Go wrapper. `fileSecurity` is an optional Objective-C class pointer
with getter and consuming setter ownership. The two ubiquitous error getters
are optional `NSError` objects and need the same managed Objective-C object
contract. A future admission must add native some/none differentials,
nil/closed/foreign receiver controls, mutation controls for the setters, and
1000-cycle lifetime tests. No such contract is present in the current
generator, so this slice remains a boundary rather than an admission.
