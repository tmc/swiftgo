package swiftinterface

// nestedParseStrategyMember reports whether d is one of the two members
// that make a URL parse callable: URL.FormatStyle.parseStrategy, declared in
// the ParseableFormatStyle conformance extension, and
// URL.ParseStrategy.parse(_:), declared in the ParseStrategy conformance
// extension.
//
// Both targets are nested and both extensions carry a conformance, and
// neither fact is an input to the call. SIL, measured:
//
//	parseStrategy.getter: (@in_guaranteed URL.FormatStyle) -> @out URL.ParseStrategy
//	parse(_:):            (@guaranteed String, @in_guaranteed URL.ParseStrategy) -> (@out URL, @error any Error)
//
// Neither entry point's mangling carries a conformance component, and no
// witness table is read. The rest of those extensions -- the component
// builders, consuming(_:startingAt:in:), ComponentParseStrategy -- have
// shapes of their own that are not measured, so this is as narrow as
// [nestedFormatStyleFormat].
func nestedParseStrategyMember(d *Decl) bool {
	if d.IsStatic || d.IsAsync || d.IsMutating || len(d.Results) != 1 {
		return false
	}
	switch d.ExtensionNominal {
	case "URL.FormatStyle":
		return d.Kind == KindVar && d.Name == "parseStrategy" && !d.IsThrows &&
			len(d.Accessors) == 1 && d.Accessors[0] == "get" &&
			d.Results[0] == "Foundation.URL.ParseStrategy"
	case "URL.ParseStrategy":
		return d.Kind == KindFunc && d.Name == "parse" && d.IsThrows &&
			len(d.Params) == 1 && d.Params[0].Type == "Swift.String" && !d.Params[0].InOut &&
			d.Results[0] == "Foundation.URL"
	}
	return false
}
