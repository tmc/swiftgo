# URL initializers with an optional base

URL initializers can borrow an optional URL from the same handle. `swiftgen/emit_receiver.go` builds the temporary from runtime Optional metadata and destroys it after the call. Nil means no base; a foreign, closed, or zero-value wrapper returns an error before entering Swift. `swiftgen/selfoptionalparam_test.go` rejects foreign-module names and incompatible class or frozen storage.

The failable mangler in `swiftmangle/function.go` records the optional result in its substitution table. This allows the relativeTo parameter to reuse that entry. `swiftmangle/failableinit_darwin_test.go` checks five Foundation symbols, including a negative for the old unresolved spelling.

`swiftgen/foundationurl_relativeto_teeth_darwin_test.go` compares non-failable and failable relative initializers with Swift. Dropping a non-nil base causes a value mismatch on relative paths. Passing a payload word or a displaced argument causes a diagnostic fault. The old failable symbol is a resolution failure, not a semantic mutation result.

The directory initializer gate compares 12 combinations of path, isDirectory, and base, then checks three invalid-wrapper guards. Inverting isDirectory or ignoring the base must cause a value mismatch after all comparisons.

Default Foundation generation now accepts 646 of 6736 declarations, adding the two fileURLWithPath initializers with relativeTo. Failable initializers remain explicit opt-ins through the CLI's -failableinits flag; the native gate qualifies Foundation.URL.init?(string: Swift.String, relativeTo: Foundation.URL?). FilePath, URLResource, and template initializers remain outside this slice.
