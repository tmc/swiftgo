# URL family capability coverage

The current Foundation comparison snapshot accepts 214 of 285 tracked URL-family rows, leaving 71 refused. The generated Foundation package accepts 723 of 6736 declarations. Qualified and unqualified parent names are grouped together; declaration rows are counted separately from unique identity strings.

| Type | Total rows | Before | After |
| --- | ---: | ---: | ---: |
| URL | 122 | 79 | 43 |
| URLComponents | 45 | 26 | 19 |
| URLResourceValues | 118 | 108 | 10 |

The changes add Bool? setters and borrowed setResourceValues arguments, optional owned getters, optional base arguments for initializers, and concrete description getters. The generated Foundation package and its admission ledger are in `example/localefacts/internal/foundation/conformance.json`. Native tests qualify the named URL-family operations; admission of other declarations through shared lowering does not imply runtime qualification of every declaration.

Regenerate the package and ledger from the selected SDK:

```sh
go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e "$(xcrun --show-sdk-path)/System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface" Foundation /System/Library/Frameworks/Foundation.framework/Foundation -o example/localefacts/internal/foundation
```

The eight-property URL gate now requires the entire expected set and rejects missing, duplicate, unexpected, and incorrectly typed properties. The resource mutation gate requires semantic failures for six mutations and separates three diagnostic failures from its passing control. Optional getter and initializer gates compare with compiled Swift and retain separate fault and symbol-resolution controls.

`URL.init?(string:)`, its encoding-invalid-characters overload, and
`URL.init?(string:relativeTo:)` are qualified with native some/none,
ownership, closed/foreign-base, and mutation controls. The URLComponents
failable initializers remain refused: their generic Optional copy/destroy path
leaves retained results after close. The separate non-failable
`fileURLWithPath` initializers retain their 12 path/directory/base comparisons
and three invalid-wrapper guards.

## Remaining boundaries

URLComponents still has 15 String, optional String, and optional integer setter properties outside the measured setter path. Its eight range results need distinct lowering, eight bridge/conformance members remain refused, and three failable initializers remain refused because their optional result copy/destroy path retains storage after close. URLQueryItem has one additional refused equality identity whose name is not spellable as a Go identifier; its name, value, description, and debugDescription rows are accepted.

URL still has additional optional owned method/free-function results, resource-key sets, nominal query-item arrays, generic formatting/parsing, additional initializer shapes, and ownership/mutation cases outside the admitted paths. URLResourceValues retains unsupported nominal, collection, Objective-C imported optional, and setter shapes.

The broad generated Foundation differential has an existing mismatch in PredicateCodableConfiguration.standardConfiguration.debugDescription: its runtime description contains unordered collections. The same mismatch was reproduced at the baseline. The URL-family native gates run separately from that existing failure.
