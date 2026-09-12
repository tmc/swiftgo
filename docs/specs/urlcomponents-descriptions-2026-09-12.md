# URLComponents description getters

`swiftinterface/swiftinterface.go` resolves description and debugDescription getters in local conformance extensions when the result is non-optional Swift.String and the nominal provenance is complete. Static members, setters, constrained extensions, foreign targets, Mirror, and other conformance members keep their existing boundaries.

`swiftgen/bind_member.go` binds these getters only when the nominal and extension have the same mangling module. The generated call uses the existing String-result ownership convention. A retargeted or foreign extension still needs a distinct accessor mangling implementation.

`swiftgen/foundationurlcomponents_darwin_test.go` constructs URLComponents through its failable String initializer and compares both descriptions with compiled Swift. `swiftinterface/description_extension_test.go` checks positive getters and seven neighboring exclusions.

This mechanism adds 22 Foundation declaration rows, including other concrete description getters and newly constructible receivers: 646 accepted / 6090 refused becomes 668 / 6068, with 6736 total. These admission counts do not claim runtime execution of every newly accepted declaration. The native witness measures URLComponents. SwiftUI admission rises from 432 to 435 of 6052 declarations.
