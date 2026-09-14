# URLResourceValues unsupported property shapes

The eight `URLResourceValues` properties in the census's
`unsupported property type` group are all refused as
`unsupported property type` in the Foundation census. There is no remaining
plain scalar getter in this group to admit with the existing valuechain
lowerings: the integer, Boolean, string, date, and nominal-value properties
already have separate measured routes.

The census also contains the declaration-level identity
`Foundation..URLResourceValues`, refused as `not a function; only functions
are bound`. It is the struct declaration bookkeeping row, not a constructor,
member, or property accessor, so it is excluded from the member refusal ledger
and does not represent an additional URLResourceValues capability gap.

The two newer macOS 26 accessors are separate census rows. A direct SILGen
probe measures their symbols and receiver/result shapes:

```text
Foundation.ext:URLResourceValues.ubiquitousItemIsSyncPaused.getter
  $s10Foundation17URLResourceValuesV26ubiquitousItemIsSyncPausedSbSgvg
  (@in_guaranteed URLResourceValues) -> Optional<Bool>
Foundation.ext:URLResourceValues.ubiquitousItemSupportedSyncControls.getter
  $s10Foundation17URLResourceValuesV35ubiquitousItemSupportedSyncControlsSo013NSFileManagerfgH0VSgvg
  (@in_guaranteed URLResourceValues) -> Optional<NSFileManagerSupportedSyncControls>
```

The first result is the same one-word optional-Bool representation already
used by the measured `isDirectory` and `isRegularFile` routes. It is now
admitted by the dedicated `urlResourceOptionalBoolProperty` route. The native
gate covers 256 construct/get/close cycles, closed and foreign receivers, and
a missing-symbol mutant; all local values return `none`. The gate qualifies
the call and optional representation, but it does not claim that a local
fixture can produce a populated iCloud sync state. The exact runtime controls
are recorded in `docs/specs/urlresourcevalues-sync-paused-boundary-2026-09-14.md`.

The second result is an optional Objective-C imported nominal and remains in
the existential/ownership class below. It remains refused.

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
above. The probe is symbol and convention measurement; the separate native
gate qualifies the optional-Bool route. It does not qualify the imported
`NSFileManagerSupportedSyncControls` result or change that refusal.

A native runtime probe of `URLResourceValues()` and of
`URL(fileURLWithPath: "/etc/hosts").resourceValues(forKeys: [.ubiquitousItemIsSyncPausedKey])`
returned `nil` in both cases. That supplies a stable `.none` control, but the
SDK offers no setter for this property. The macOS 26 Foundation header does
expose a public way to obtain a nonnil fixture:
`FileManager.pauseSyncForUbiquitousItem(at:)` and
`resumeSyncForUbiquitousItem(at:with:)` operate on an item supplied by an
iCloud/File Provider, and the corresponding resource key reports the paused
state. They require a real ubiquitous item, an available provider/account, and
the appropriate application entitlement; they do not turn an ordinary
temporary file into a fixture. The same probe called
`pauseSyncForUbiquitousItem(at:)` on both a temporary regular file and its
containing directory. Both returned `NSCocoaErrorDomain` code `3328`
(`featureUnsupported`), and both resource getters remained nil. Therefore no
public nonnil fixture is available in the current host environment. A Go
admission would need an entitlement-backed native fixture with some/none
transitions, closed/foreign receiver controls, a getter-symbol mutant, and
repeated ownership checks; it must not claim full optional-value coverage from
the default or feature-unsupported cases alone.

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

### `fileSecurity`: concrete class, unqualified object route

`fileSecurity` is narrower than the dictionary and existential rows, but it is
not admitted by the current generator. The pinned interface declares
`Foundation.NSFileSecurity?` at line 15941. The arm64e SILGen probe records
the exact entry points and ownership conventions:

```text
Foundation.URLResourceValues.fileSecurity.getter
  $s10Foundation17URLResourceValuesV12fileSecuritySo06NSFileE0CSgvg
  (@in_guaranteed URLResourceValues) -> @owned Optional<NSFileSecurity>
Foundation.URLResourceValues.fileSecurity.setter
  $s10Foundation17URLResourceValuesV12fileSecuritySo06NSFileE0CSgvs
  (@owned Optional<NSFileSecurity>, @inout URLResourceValues) -> ()
```

The Objective-C declaration in `Foundation/NSURL.h:690-692` exposes
`NSFileSecurity` as an `NSObject` implementing `NSCopying` and
`NSSecureCoding`, but only declares `initWithCoder:`. CoreFoundation also
exposes `CFFileSecurityCreate`, and the header states that `NSFileSecurity`
and `CFFileSecurity` are toll-free bridged. That factory is a possible native
non-nil fixture; it does not supply a Go representation or prove that a
managed value can cross this property setter safely.

The current package has no `NSFileSecurity` or generic Objective-C object
wrapper, no retain/release and close contract for this class, and no setter
copyback route for an `@inout URLResourceValues` receiver carrying an owned
optional object. A valid admission therefore still requires a managed
`NSFileSecurity` wrapper (or a narrowly specified CF bridge), native
some/none and getter/setter round trips using a controlled non-nil fixture,
closed and foreign receiver rejection, a getter-symbol mutant, and repeated
held-result lifetime/recovery checks. A nil value from an ordinary file or a
synthetic `URLResourceValues()` instance establishes only the optional none
arm and must not be counted as coverage.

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

## Dictionary and existential runtime measurements

The dictionary pair was measured separately with SILGen. The exact
accessors and conventions are:

```text
Foundation.URLResourceValues.allValues.getter
  $s10Foundation17URLResourceValuesV03allC0SDySo16NSURLResourceKeyaypGvg
  (@in_guaranteed URLResourceValues) -> @owned Dictionary<URLResourceKey, Any>
Foundation.URLResourceValues.quarantineProperties.getter
  $s10Foundation17URLResourceValuesV20quarantinePropertiesSDySSypGSgvg
  (@in_guaranteed URLResourceValues) -> @owned Optional<Dictionary<String, Any>>
Foundation.URLResourceValues.quarantineProperties.setter
  $s10Foundation17URLResourceValuesV20quarantinePropertiesSDySSypGSgvs
  (@owned Optional<Dictionary<String, Any>>, @inout URLResourceValues) -> ()
```

The setter is consuming even though a Swift caller taking a borrowed
optional first emits a `copy_value`; the generated route must account for
that distinction. Both getter results are owned dictionary values, and both
dictionaries contain `Any` existential payloads rather than a Go map with a
qualified element domain.

A native executable using the pinned macOS 26 SDK measured the following
controls. `URLResourceValues()` initially has `allValues.count == 0` and
`quarantineProperties == nil`. After setting `name = "alpha"` and
`quarantineProperties = ["agent": "swiftgo", "count": 3]`, `allValues`
contains `NSURLNameKey` and `NSURLQuarantinePropertiesKey`, and the
quarantine getter returns both entries with their original String and Int
dynamic values. Assigning `nil` makes the getter nil again, while `allValues`
retains the quarantine key with an `NSNull` value. Reading `name`,
`isDirectory`, and `quarantineProperties` from `/etc/hosts` returns the
native name and directory entries and a nil quarantine value. These controls
establish dictionary mutation and the native `Any` contents; they do not
qualify Go existential storage, copyback, closed/foreign receivers, or
retained dictionary lifetime.

The executable source and output are retained at
`~/tmp/urlresource_existential_runtime.swift` and
`~/tmp/urlresource_existential_runtime` for this measurement. A future
admission needs a closed and foreign receiver mutant, explicit supported
payload rules for `Any`, consuming Optional<Dictionary<String, Any>> setter
ownership, getter result destruction, and repeated held-result recovery
tests. Until those controls exist, these three identities remain refused
despite the native dictionary behavior.

## Smallest safe slice

The eight rows form four ABI classes rather than eight independent scalar
getters. A pinned SILGen probe (`~/tmp/urlresource_unsupported_probe.swift`,
compiled with `swiftc -emit-silgen -target arm64-apple-macosx26.0`) records the
following exact conventions:

* `allValues` returns an owned `Dictionary<URLResourceKey, Any>`.
* `fileResourceIdentifier`, `volumeIdentifier`, and `generationIdentifier`
  return owned optional Objective-C existential containers.
* `fileSecurity` returns an owned optional `NSFileSecurity`; its setter takes
  an owned optional and an `inout URLResourceValues` receiver.
* `quarantineProperties` returns an owned optional `Dictionary<String, Any>`;
  its setter has the same consuming optional and `inout` receiver shape.
* The two ubiquitous error accessors return owned optional `NSError` objects.

The narrowest plausible implementation candidate is `fileSecurity`, because
it has a concrete class type and no `Any` or existential payload. It still
cannot be admitted from the current tree: there is no managed
`NSFileSecurity` wrapper, no native nonnil fixture with copy/retain behavior,
and no closed/foreign receiver or setter copyback gate. The two dictionary
rows (`allValues` and `quarantineProperties`) share an `Any` domain whose
supported values and existential ownership are undefined. The three identifier
rows require an Objective-C existential wrapper, and the two error rows require
an owned `NSError` wrapper plus a controlled nonnil fixture. Therefore no
single row in this eight-row class is presently safe to opt in; a future slice
must first qualify the corresponding class adapter and include native some/none,
closed/foreign, mutation where applicable, and repeated lifetime controls.

## Re-audit of `ubiquitousItemSupportedSyncControls` (2026-09-14)

At the current generated snapshot (`738 accepted / 5998 refused / 6736
total`), the exact identity remains refused as:

```text
Foundation.ext:URLResourceValues.ubiquitousItemSupportedSyncControls.getter
unmeasured: property; no accessor symbol is mangled or called
```

The pinned arm64e SIL symbol is
`$s10Foundation17URLResourceValuesV35ubiquitousItemSupportedSyncControlsSo013NSFileManagerfgH0VSgvg`
with convention
`(@in_guaranteed URLResourceValues) -> Optional<NSFileManagerSupportedSyncControls>`.
At `-O`, the Foundation getter returns the option payload in `x0` and the
optional tag in `x1`; the same two-word tag convention is used by the measured
`OptionalUint64` getters. That similarity is insufficient for an admission:
`NSFileManagerSupportedSyncControls` is an imported `NS_OPTIONS(NSUInteger)`
nominal, while the current Go surface has no named wrapper or typed result for
that nominal. `urlResourceNominalProperty` only admits five measured,
NSString-backed optional typedefs and its raw-string bridge; it cannot safely
reinterpret this bitmask as one of those values.

Native `URLResourceValues()` and ordinary local-file resource values return
`.none`; `FileManager.pauseSyncForUbiquitousItem` returns
`NSCocoaErrorDomain`/3328 (`featureUnsupported`) on this host, so there is no
non-nil supported-controls fixture. A future route needs a typed
`NSFileManagerSupportedSyncControls` wrapper with UInt-width and optional-tag
controls, an entitlement-backed non-nil provider fixture, closed/foreign
receiver guards, a getter-symbol mutant, and repeated held-result recovery.
Until those controls exist, this identity remains a boundary rather than an
optional-value admission.
