# URLResourceValues quarantine properties boundary

`Foundation.URLResourceValues.quarantineProperties` remains refused.
The SDK declares a computed property:

```swift
public var quarantineProperties: [Swift.String : Any]? { get set }
```

The arm64e getter and setter symbols are:

```
$s10Foundation17URLResourceValuesV20quarantinePropertiesSDySSypGSgvg
$s10Foundation17URLResourceValuesV20quarantinePropertiesSDySSypGSgvs
```

An IR probe measures the getter as a throwing-free one-word return from
resilient `URLResourceValues` self. The setter takes one word for the
optional dictionary bridge object followed by the resilient self pointer.
The dictionary's element type is Swift `Any`, so the one-word representation
is an opaque existential/bridge object, not a Go map payload.

The current census refusal is `unsupported property type`. That refusal is
correct for the existing generator: it has no managed `Any` existential or
Swift dictionary adapter. Treating the word as a Go pointer or converting it
to `map[string]any` would lose Swift dictionary and existential ownership.

A future adapter must define construction for string keys and arbitrary Swift
values, retain/copy/destroy the optional dictionary, and preserve unknown
Foundation quarantine value classes. Its gate must cover nil versus empty
sets, mixed value classes, getter after setter, setter writeback and close,
foreign/closed `URLResourceValues`, and held dictionary recovery under an
explicit allocator measurement. Until that adapter exists, both accessors
remain refused.
