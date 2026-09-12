# Optional owned property results

Instance getters can return an optional resilient value. The emitter in `swiftgen/valuechain.go` obtains Optional metadata for allocation and reads the payload type's single-payload enum tag. None returns a nil pointer and nil error. Some is copied into a separately owned wrapper before the temporary optional is destroyed. The caller closes that wrapper.

The getter symbol retains the optional spelling. Direct Foundation.Data results keep their existing register convention. This change does not admit optional owned method or free-function results, or optional owned setters.

`swiftgen/foundationurl_optional_result_teeth_darwin_test.go` generates URL.baseURL and URLComponents.url together. The former supplies none and the latter supplies some. The native fixture in `swiftgen/testdata/v1urlopt/zz_v1urlopt_test.go` compares Swift results and checks ownership lifetimes. The generated differential has 96 rows. Replacing baseURL with absoluteURL or forcing URLComponents.url to none produces a value mismatch; removing the indirect result causes a diagnostic fault, not semantic mutation credit.

Regenerated Foundation admission rises from 628 to 644 rows, with 6092 refusals and 6736 total rows. These are declaration counts, not unique identity counts. URLResourceValues gains optional URL and Date getters through the same mechanism.
