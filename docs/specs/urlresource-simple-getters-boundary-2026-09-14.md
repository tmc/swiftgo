# URLResource simple getter boundary

The URL family still has two apparently simple `URLResource` getters refused by
the census:

- `Foundation.URLResource.name.getter`
- `Foundation.URLResource.subdirectory.getter`

Both are refused as `property accessor is unresolved or unsupported`. The
installed Foundation interface declares `URLResource` at SDK line 21305. Its
stored `name` is `Swift.String`, `subdirectory` is `Swift.String?`, and the
only constructor is:

```swift
public init(name: Swift.String, subdirectory: Swift.String? = nil,
            locale: Foundation.Locale = .current,
            bundle: Foundation.Bundle = .main)
```

The getter symbols and caller conventions are measurable in the arm64e
interface image:

```
$s10Foundation11URLResourceV4nameSSvg
$s10Foundation11URLResourceV12subdirectorySSSgvg
```

SILGen gives both getters an `@in_guaranteed URLResource` self and an owned
result. `name` returns `@owned String`; `subdirectory` returns `@owned
Optional<String>`. Those result conventions are compatible with existing
String and optional-String decoders. They do not, by themselves, provide a
receiver path: the census refuses the sole initializer because its String
argument is still unmeasured, and `Locale` and `Bundle` are also not admitted
constructor arguments. A getter-only opt-in would therefore create a Go
`URLResource` wrapper with no qualified way to construct it.

A safe slice needs one named constructor adapter and the two getters together.
The adapter must either measure all four arguments, including the defaulted
`Locale` and `Bundle`, or define and compile a Swift factory whose contract
uses only a supported String/optional-String input and the Foundation defaults.
It must verify the exact initializer symbol, the indirect resilient result and
its value-witness destruction. The getter gate then needs native differential
rows for ordinary, Unicode and embedded-NUL names; nil versus nonnil
subdirectory; a returned value held after the receiver closes; foreign and
closed receivers; repeated construction/getter/close cycles; and mutants for
swapping the two getter symbols, losing the Optional.none tag, and omitting
owned String destruction.

The existing `URLResourceValues` identifier getters are a separate boundary.
`fileResourceIdentifier`, `volumeIdentifier`, and `generationIdentifier`
return `Optional<any NSCopying & NSSecureCoding & NSObjectProtocol>` (the
census reason is `unsupported property type`). Their SIL result is an owned
optional Objective-C existential, not `String?` or a measured imported
NSString newtype. They require existential extraction, object retain/release,
foreign-object and nil/some controls. The simple String getter route above
cannot qualify them, and this spec does not widen it to those properties.

No generator or generated-package change is made by this audit. The two
`URLResource` getter rows remain refused until the receiver-construction and
owned-result controls above are implemented.
