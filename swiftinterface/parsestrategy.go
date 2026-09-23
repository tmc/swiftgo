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
// witness table is read. The component builders are
// [nestedParseStrategyBuilder]; the rest of those extensions --
// consuming(_:startingAt:in:), ComponentParseStrategy's own members -- have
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

// nestedParseStrategyBuilder is one of URL.ParseStrategy's component
// builders, scheme(_:) through fragment(_:): a ComponentParseStrategy in, a
// new strategy out. Each takes the component strategy and self
// @in_guaranteed and answers the strategy @out (SIL, measured for all
// eight), the same shape as [nestedFormatStyleBuilder], and the extension
// declaring them states no conformance. The argument is a specialization of
// a generic enum, not a nominal of its own; port(_:) binds it to Int and the
// rest to String, and those are the only two admitted.
func nestedParseStrategyBuilder(d *Decl) bool {
	if d.Kind != KindFunc || d.IsStatic || d.IsAsync || d.IsThrows || d.IsMutating ||
		d.ExtensionNominal != "URL.ParseStrategy" || d.ExtensionConformance ||
		len(d.Params) != 1 || d.Params[0].InOut ||
		len(d.Results) != 1 || d.Results[0] != "Foundation.URL.ParseStrategy" {
		return false
	}
	switch d.Params[0].Type {
	case "Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>",
		"Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.Int>":
		return true
	}
	return false
}
