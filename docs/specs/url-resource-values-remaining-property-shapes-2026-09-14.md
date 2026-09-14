# URLResourceValues unsupported property shapes

The eight `URLResourceValues` properties in the census's
`unsupported property type` group are all refused as
`unsupported property type` in the Foundation census. There is no remaining
plain scalar getter in this group to admit with the existing valuechain
lowerings: the integer, Boolean, string, date, and nominal-value properties
already have separate measured routes.

`ubiquitousItemIsSyncPaused` and
`ubiquitousItemSupportedSyncControls` are separate `unmeasured: property`
rows. They are outside this shape audit because the generator has not yet
measured accessor symbols for them; they need an accessor-symbol audit before
their value types can be assessed.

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
