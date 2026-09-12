# URL family capability coverage

The default Foundation generator at cd217e4 accepted 144 of 285 URL-family declaration rows. The completed capability slices below raise this to 167, leaving 118 refused. Qualified and unqualified parent names are grouped together. Declaration rows are counted separately from unique identity strings.

| Type | Total rows | Before | After |
| --- | ---: | ---: | ---: |
| URL | 122 | 58 | 64 |
| URLComponents | 45 | 4 | 7 |
| URLResourceValues | 118 | 82 | 96 |

The changes add Bool? setters and borrowed setResourceValues arguments, optional owned getters, optional base arguments for initializers, and concrete description getters. The generated Foundation package and its admission ledger are in `example/localefacts/internal/foundation/conformance.json`. Native tests qualify the named URL-family operations; admission of other declarations through shared lowering does not imply runtime qualification of every declaration.

Regenerate the package and ledger from the selected SDK:

```sh
go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e "$(xcrun --show-sdk-path)/System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface" Foundation /System/Library/Frameworks/Foundation.framework/Foundation -o example/localefacts/internal/foundation
```

The eight-property URL gate now requires the entire expected set and rejects missing, duplicate, unexpected, and incorrectly typed properties. The resource mutation gate requires semantic failures for six mutations and separates three diagnostic failures from its passing control. Optional getter and initializer gates compare with compiled Swift and retain separate fault and symbol-resolution controls.

Failable URL and URLComponents initializers remain explicit opt-ins. Their native gates qualify the selected String signatures, but these declarations remain refused in the default census. The directory-relative initializer has 12 path/directory/base comparisons and three invalid-wrapper guards.

## Remaining boundaries

URLComponents still has 15 String, optional String, and optional integer setter properties outside the measured setter path. Its range and query-item results need distinct lowering. Eight conformance-extension members still require Mirror, Objective-C bridging, or Codable support.

URL still has optional owned method/free-function results, resource-key sets, nominal query-item arrays, generic formatting/parsing, additional initializer shapes, and ownership/mutation cases outside the admitted paths. In particular, homeDirectory(forUser:) is not covered by the optional property-getter implementation. URLResourceValues retains unsupported nominal, collection, and setter shapes.

The broad generated Foundation differential has an existing mismatch in PredicateCodableConfiguration.standardConfiguration.debugDescription: its runtime description contains unordered collections. The same mismatch was reproduced at the baseline. The URL-family native gates run separately from that existing failure.
