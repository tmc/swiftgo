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

## Re-audit: native object fixture and setter ownership (2026-09-14)

The pinned macOS 26.5 SDK accepts `NSFileSecurity()` in Swift even though the
Objective-C header exposes only `initWithCoder:`. A native probe therefore
provides a nonnil fixture; the missing evidence is on the Go side, not in the
Foundation property itself. The probe produced:

```text
empty=true
new=<FileSecurity ...>
set=true
same=true
nil=true
```

It created `var values = URLResourceValues()`, assigned a fresh
`NSFileSecurity()`, observed a nonnil getter result whose object identity was
the assigned object, then assigned `nil` and observed nil. This is a semantic
some/none and setter round-trip control. It does not qualify a Go object handle
or prove that a getter result remains valid after the Go receiver is closed.

A fresh `swiftc -emit-silgen` probe also records the setter entry point, which
is distinct from the getter and consumes the optional object:

```text
Foundation.URLResourceValues.fileSecurity.getter
  $s10Foundation17URLResourceValuesV12fileSecuritySo06NSFileE0CSgvg
  (@in_guaranteed URLResourceValues) -> @owned Optional<NSFileSecurity>
Foundation.URLResourceValues.fileSecurity.setter
  $s10Foundation17URLResourceValuesV12fileSecuritySo06NSFileE0CSgvs
  (@owned Optional<NSFileSecurity>, @inout URLResourceValues) -> ()
```

The census still records the combined identity
`Foundation.URLResourceValues.fileSecurity.getter,setter` as
`unsupported property type` (conformance index 4886 at the current generated
snapshot). The generated package has no `NSFileSecurity` wrapper or general
owned Objective-C object handle. A CFFileSecurity bridge would still need an
explicit ownership model, class/type identity checks, conversion between the
CF and Objective-C views, and a way to return or consume the optional object
without treating it as an untyped pointer.

Consequently this re-audit narrows the missing work but does not admit either
accessor. The implementation gate remains: construct a nonnil managed object,
round-trip it through both accessors, reject closed and foreign receivers,
retain a returned object across receiver close, and run repeated setter/getter
cycles with live-object recovery. Until those controls exist, the exact
refusal remains the safe direct-ABI boundary.
