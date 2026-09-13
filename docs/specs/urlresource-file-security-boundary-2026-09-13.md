# URLResourceValues file security boundary

`Foundation.URLResourceValues.fileSecurity` remains refused. The SDK
property is:

```swift
public var fileSecurity: Foundation.NSFileSecurity? { get set }
```

The arm64e getter symbol is:

```
$s10Foundation17URLResourceValuesV12fileSecuritySo06NSFileE0CSgvg
```

An IR probe measures a throwing-free getter returning one word: an optional
Objective-C `NSFileSecurity` class pointer from resilient
`URLResourceValues` self. The setter is the corresponding optional class
pointer plus resilient self. This is an Objective-C object lifetime contract,
not a Swift value whose bits can be copied into a Go struct.

The current census refusal is `unsupported property type`. No existing
swiftgo managed object wrapper represents `NSFileSecurity`, and no generic
Objective-C pointer adapter establishes retain/release, Foundation-library
identity, or post-close validity. Treating the pointer as `uintptr` would
leave ownership and foreign-object behavior undefined.

A future adapter needs an owned `NSFileSecurity` wrapper, explicit retain and
release, and conversion rules for nil and foreign Foundation objects. Its
native gate must set and read a real security object, compare Swift values,
exercise nil writeback, retain the object after `URLResourceValues.Close`,
reject closed/foreign receivers, and prove repeated getter/setter cycles and
held-object recovery with allocator scope stated. Until that adapter exists,
the getter and setter remain refused.
