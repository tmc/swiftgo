package swiftgen

import (
	"encoding/json"
	"fmt"
	"go/format"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// Generate produces the binding package and its differential test.
func (g *Generator) Generate() (*Result, error) {
	g.valueChains = nil
	g.valueChainStructParams = nil
	g.optionFactories = nil
	g.dataBinding, g.dataBindingDone = nil, false
	g.selectedReceivers = nil
	if g.Module == "" {
		return nil, fmt.Errorf("generate: no module")
	}
	if g.Library == "" {
		return nil, fmt.Errorf("generate %s: no library path", g.Module)
	}
	// The header is checked before the probe, so an interface that describes
	// the wrong target is refused for what it says rather than for which of
	// its symbols happen to be present in some image.
	if g.MinimumMacOS == "" {
		return nil, fmt.Errorf("generate %s: no minimum macOS target; availability cannot be decided without one", g.Module)
	}
	require := Requirements(g.Module)
	if g.Require != nil {
		require = *g.Require
	}
	if err := g.Header.Validate(require); err != nil {
		return nil, fmt.Errorf("generate %s: %w", g.Module, err)
	}
	if g.Probe == nil {
		return nil, fmt.Errorf("generate %s: no symbol probe; a mangled symbol is a candidate, not a fact", g.Module)
	}

	pkg := g.Package
	if pkg == "" {
		pkg = strings.ToLower(g.Module)
	}
	fileBase := generatedFileBase(pkg)

	res := &Result{Files: make(map[string][]byte)}
	if g.Selection != nil && g.Selection.Module != g.Module {
		return nil, fmt.Errorf("selection module %q does not match generator module %q", g.Selection.Module, g.Module)
	}
	seen := make(map[string]bool)
	// matched records which substitution names were seen on a declaration.
	// A name that matches none is an error below: a substitution that
	// quietly binds nothing reads as an admission that was made.
	matched := make(map[string]bool, len(g.Substitutions))
	var receivers []ReceiverBinding
	// naming records the member declarations no Go name could be found for,
	// which is a refusal of its own and not a silence.
	var naming map[*swiftinterface.Decl]string
	acceptedReceiver := map[int]bool{}
	failedReceiver := map[int]bool{}
	if g.Selection != nil {
		plans, err := g.selectedReceiverPlans()
		if err != nil {
			return nil, err
		}
		for _, p := range plans {
			if p.binding.TypeName != "" {
				receivers = append(receivers, p.binding)
			}
			for _, i := range p.failed {
				failedReceiver[i] = true
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(&g.Decls[i]), Name: declName(&g.Decls[i]), Reason: "selected receiver symbol unavailable"})
			}
			for _, i := range p.accepted {
				if acceptedReceiver[i] {
					return nil, fmt.Errorf("generate %s: declaration index %d credited twice", g.Module, i)
				}
				acceptedReceiver[i] = true
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, &g.Decls[i], receiverDeclSymbols(p.binding, &g.Decls[i])...))
			}
		}
		g.selectedReceivers = receivers
		// The groups that built no receiver describe owned values, which
		// a selection still emits where a call hands one back. They are
		// recorded by the full pass; its receivers are not this package's.
		g.allReceiverBindings()
	} else {
		receivers, naming = g.receiverBindings()
	}
	if err := g.validateSwiftReceiverFactories(receivers); err != nil {
		return nil, err
	}
	// memberNames holds the Go names a receiver wrapper's members take in
	// the generated test's verify helpers, receiver name then member name,
	// which is the same spelling a static method of that receiver gets.
	// Foundation.Locale has an identifier property and a static
	// identifier(fromComponents:) method; both would be verified by one
	// helper name, and the second is refused as the clash it is.
	memberNames := make(map[string]bool)
	// holderLabels records, for a name a static method may clash with,
	// the argument labels of whatever holds it: none for a property or a
	// static getter, the declaration's own for a static method. A name
	// with no entry has a holder whose labels were not recorded, and a
	// clash with it is refused as before. See overloadName.
	holderLabels := make(map[string][]string)
	for _, receiver := range receivers {
		for _, m := range receiver.Methods {
			memberNames[receiver.GoName+m.GoName] = true
		}
		for _, p := range receiver.Properties {
			memberNames[receiver.GoName+p.GoName] = true
			holderLabels[receiver.GoName+p.GoName] = nil
		}
		for _, s := range receiver.Subscripts {
			memberNames[receiver.GoName+s.GoName] = true
		}
	}
	// A static getter the classifier admitted claims its name before any
	// static method of the same type is bound, whatever order the
	// interface lists them in: a static method must not take a getter's
	// name and turn an accepted getter into a name clash. Charts's
	// ScaleType has a symmetricLog method and a symmetricLog property.
	for i := range g.Decls {
		d := &g.Decls[i]
		if !staticGetterOwned(d) {
			continue
		}
		if nominal, _, _, why := g.staticGetterReceiver(d); why == "" {
			memberNames[receiverGoName(nominal)+exportedName(d.Name)] = true
			holderLabels[receiverGoName(nominal)+exportedName(d.Name)] = nil
		}
	}
	if g.Selection == nil {
		for i := range g.Decls {
			d := &g.Decls[i]
			if unsupportedNonFinalClassFunction(d) {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: "non-final class function; metatype dispatch is unmeasured"})
				failedReceiver[i] = true
				continue
			}
			name := receiverMemberOf(d)
			if templateArrayLiteralDecl(d) {
				name = "URL.Template.Value"
			}
			if name == "" {
				continue
			}
			for _, receiver := range receivers {
				if receiver.TypeName == name && receiverDeclAccepted(receiver, d) {
					acceptedReceiver[i] = true
					res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, receiverDeclSymbols(receiver, d)...))
					break
				}
			}
		}
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if acceptedReceiver[i] || failedReceiver[i] {
			continue
		}
		if g.Selection != nil && d.Scope == swiftinterface.ScopeExtension && d.ExtensionResolved && g.selectedNominal(d.ExtensionNominal) {
			reason := "not selected by receiver selection"
			if d.Verdict != swiftinterface.VerdictUnsupportedShape && d.Verdict != swiftinterface.VerdictUnmeasured && d.Verdict != swiftinterface.VerdictDirect {
				reason = verdictReason(d)
			}
			res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: reason})
			continue
		}
		// A static async member admitted by the caller is bound here for
		// the reason a static property is: it has no receiver value.
		// Measured against the compiler's own caller, a static member of
		// a struct or an enum is called with no metatype and no self
		// register at all, so there is nothing for a receiver wrapper to
		// own. One the caller did not admit stays with the receiver
		// path, where its refusal reads as it did before.
		if g.staticAsyncOwned(d) {
			b, why := g.bindStaticAsync(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[b.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol, b.AsyncPointer))
			}
			continue
		}
		// A static property the classifier admitted is bound here rather
		// than as a member of a receiver wrapper, because it has no
		// receiver: what its self register carries is the type's
		// metadata. One that the classifier refused is left to the
		// receiver path below, so its refusal reads as it did before.
		if staticGetterOwned(d) {
			b, why := g.bindStaticGetter(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[b.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
			}
			continue
		}
		// The Objective-C selector route is taken before the receiver
		// route, which is the precedence D2b-1 decides. See
		// objcSelectorOwned: the non-final class refusal that used to
		// answer for these is about the Swift entry point and is still
		// true of it; it is not about a message send.
		if objcSelectorOwned(d) {
			ob, why := g.bindObjCSelector(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[ob.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + ob.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[ob.GoName] = true
				res.ObjC = append(res.ObjC, ob)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, ob.ThunkSymbol))
			}
			continue
		}
		// A static method of a struct or an enum is bound here for the
		// reason a static property is: it has no receiver value, and
		// measured, no self register either. See bindStaticMethod.
		if g.staticMethodOwned(d) {
			b, why := g.bindStaticMethod(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[b.GoName] || memberNames[b.GoName]:
				name, ok := overloadName(b.GoName, b.Labels, holderLabels)
				if !ok || seen[name] || memberNames[name] {
					res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
						Name:   declName(d),
						Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
					})
					break
				}
				b.GoName = name
				seen[b.GoName] = true
				holderLabels[b.GoName] = b.Labels
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
			default:
				seen[b.GoName] = true
				holderLabels[b.GoName] = b.Labels
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
			}
			continue
		}
		if name := receiverMemberOf(d); name != "" {
			// Members are collected as receiver wrappers below. Keeping
			// them out of the top-level binding loop prevents a method from
			// being emitted twice and lets the refusal name say which
			// receiver shape was declined. A member written in an
			// extension of the same type takes the same path: for a type
			// of this module the two mangle alike, and the generator has
			// both module facts the difference would need.
			accepted := false
			for _, receiver := range receivers {
				if receiver.TypeName == name && receiverDeclAccepted(receiver, d) {
					accepted = true
					break
				}
			}
			if !accepted {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: g.receiverRefusalNamed(d, naming)})
			}
			continue
		}
		if subs := g.substitutionsFor(d); len(subs) > 0 {
			matched[d.Name] = true
			bound, why := g.bindSubstitutions(d, subs)
			if why != "" {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
				continue
			}
			clash := ""
			for _, b := range bound {
				if seen[b.GoName] {
					clash = b.GoName
				}
			}
			if clash != "" {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + clash + " is already bound; an overload set needs a naming scheme this does not have",
				})
				continue
			}
			for _, b := range bound {
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
			}
			// One declaration, however many substitutions: the ledger
			// counts declarations, and the substitutions are call
			// sites of the one it counted.
			symbols := make([]string, 0, len(bound))
			for _, b := range bound {
				symbols = append(symbols, b.Symbol)
			}
			res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, symbols...))
			continue
		}
		b, why := g.bind(d)
		if why != "" {
			res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			continue
		}
		if seen[b.GoName] {
			res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
				Name:   declName(d),
				Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
			})
			continue
		}
		seen[b.GoName] = true
		res.Bound = append(res.Bound, b)
		res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
	}
	for _, s := range g.Substitutions {
		if !matched[s.Name] {
			return nil, fmt.Errorf("generate %s: substitution names %q, which is no top-level function of this interface",
				g.Module, s.Name)
		}
	}
	for _, id := range g.FailableInitializers {
		if !g.namesInitializer(id) {
			return nil, fmt.Errorf("generate %s: failable initializer identity %q names no initializer of this interface",
				g.Module, id)
		}
	}
	if err := g.attachMapSamples(res); err != nil {
		return nil, err
	}
	for _, b := range res.Bound {
		if b.GoName == "" || b.Symbol == "" {
			return nil, fmt.Errorf("generate %s: admitted declaration is missing Go name or symbol", g.Module)
		}
	}
	for _, a := range res.Accepted {
		if len(a.Symbols) == 0 {
			return nil, fmt.Errorf("generate %s: admitted declaration %q has no symbol", g.Module, a.Identity)
		}
		for _, sym := range a.Symbols {
			if sym == "" {
				return nil, fmt.Errorf("generate %s: admitted declaration %q has an empty symbol", g.Module, a.Identity)
			}
		}
	}
	res.Metadata = metadataBindings(res.Bound)
	res.Witnesses = witnessBindings(res.Bound)
	for _, receiver := range receivers {
		res.Receivers = append(res.Receivers, receiver)
	}
	iterators, err := g.iteratorBindings(res.Receivers)
	if err != nil {
		return nil, err
	}
	res.Iterators = iterators
	if err := validateGenericValueSources(res); err != nil {
		return nil, err
	}
	res.ConformanceSoleRefusal = g.conformanceSoleRefusal()
	if !g.skipSoleMetrics {
		var err error
		res.ResilientResultSoleRefusal, err = g.resilientResultSoleRefusal(res.Accepted)
		if err != nil {
			return nil, fmt.Errorf("measure resilient result sole refusal: %w", err)
		}
		res.ClassMethodSoleRefusal, err = g.classDispatchSoleRefusal(res.Accepted, classDispatchMethod)
		if err != nil {
			return nil, fmt.Errorf("measure class method sole refusal: %w", err)
		}
		res.ClassPropertySoleRefusal, err = g.classDispatchSoleRefusal(res.Accepted, classDispatchProperty)
		if err != nil {
			return nil, fmt.Errorf("measure class property sole refusal: %w", err)
		}
		res.ClassSubscriptSoleRefusal, err = g.classDispatchSoleRefusal(res.Accepted, classDispatchSubscript)
		if err != nil {
			return nil, fmt.Errorf("measure class subscript sole refusal: %w", err)
		}
		res.ClassMethodReceiverSoleRefusal, err = g.classReceiverSoleRefusal(res.Accepted, classDispatchMethod)
		if err != nil {
			return nil, fmt.Errorf("measure class method receiver sole refusal: %w", err)
		}
		res.ClassPropertyReceiverSoleRefusal, err = g.classReceiverSoleRefusal(res.Accepted, classDispatchProperty)
		if err != nil {
			return nil, fmt.Errorf("measure class property receiver sole refusal: %w", err)
		}
		res.ClassSubscriptReceiverSoleRefusal, err = g.classReceiverSoleRefusal(res.Accepted, classDispatchSubscript)
		if err != nil {
			return nil, fmt.Errorf("measure class subscript receiver sole refusal: %w", err)
		}
	}
	for i := range res.Refused {
		r := &res.Refused[i]
		r.ReceiverReasons = g.receiverRefusalReasons(&g.Decls[r.Index], r.Reason, naming)
	}
	res.OwnedValues = g.ownedValues(res.Bound, res.Receivers)
	g.acceptOwnedValueProperties(res)
	g.acceptOwnedValueMethods(res)
	g.acceptOwnedEnumInitializers(res)
	g.relabelReceiverlessScalarProperties(res)
	g.nameDerivedPropertyRefusals(res, receivers)
	// Plans in emission order: top-level bindings first, then each receiver's
	// metadata, init, method, and property calls. The generated package
	// declares them in exactly this order, so res.Plans is the deterministic
	// serialization of the package's call surface.
	res.Plans = make([]swiftcall.Plan, 0, len(res.Bound)+len(res.Metadata)+len(res.Receivers)*4)
	for _, m := range res.Metadata {
		res.Plans = append(res.Plans, m.Plan)
	}
	for _, v := range res.OwnedValues {
		res.Plans = append(res.Plans, v.MetadataPlan)
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		for _, in := range v.Initializers {
			res.Plans = append(res.Plans, in.Plan)
		}
		for _, p := range v.Properties {
			res.Plans = append(res.Plans, p.GetterPlan)
		}
		for _, m := range v.Methods {
			res.Plans = append(res.Plans, m.Plan)
		}
	}
	for _, bind := range res.Bound {
		if bind.Async {
			res.AsyncPlans = append(res.AsyncPlans, bind.AsyncPlan)
			continue
		}
		res.Plans = append(res.Plans, bind.Plan)
	}
	for _, receiver := range res.Receivers {
		res.Plans = append(res.Plans, receiver.MetadataPlan)
		for _, in := range receiver.initializers() {
			res.Plans = append(res.Plans, in.Plan)
		}
		for _, method := range receiver.Methods {
			if method.Async {
				res.AsyncPlans = append(res.AsyncPlans, method.AsyncPlan)
				continue
			}
			res.Plans = append(res.Plans, method.Plan)
		}
		for _, property := range receiver.Properties {
			res.Plans = append(res.Plans, property.GetterPlan)
			if property.HasSetter {
				res.Plans = append(res.Plans, property.SetterPlan)
			}
		}
		for _, subscript := range receiver.Subscripts {
			res.Plans = append(res.Plans, subscript.GetterPlan)
			if subscript.HasSetter {
				res.Plans = append(res.Plans, subscript.SetterPlan)
			}
		}
	}
	if g.measureOnly {
		return res, nil
	}
	if err := g.validateVerifySamples(res.Receivers, res.Bound); err != nil {
		return nil, err
	}
	if err := validateAccounting(len(g.Decls), res); err != nil {
		return nil, err
	}
	report, err := json.MarshalIndent(struct {
		Module                            string                `json:"module"`
		Total                             int                   `json:"total"`
		Accepted                          []AcceptedDeclaration `json:"accepted"`
		Refused                           []Refusal             `json:"refused"`
		ConformanceSoleRefusal            int                   `json:"conformance_sole_refusal"`
		ResilientResultSoleRefusal        int                   `json:"resilient_result_sole_refusal"`
		ClassMethodSoleRefusal            int                   `json:"class_method_sole_refusal"`
		ClassPropertySoleRefusal          int                   `json:"class_property_sole_refusal"`
		ClassSubscriptSoleRefusal         int                   `json:"class_subscript_sole_refusal"`
		ClassMethodReceiverSoleRefusal    int                   `json:"class_method_receiver_sole_refusal"`
		ClassPropertyReceiverSoleRefusal  int                   `json:"class_property_receiver_sole_refusal"`
		ClassSubscriptReceiverSoleRefusal int                   `json:"class_subscript_receiver_sole_refusal"`
	}{g.Module, len(g.Decls), sortedAccepted(res.Accepted), sortedRefusedByIndex(res.Refused), res.ConformanceSoleRefusal, res.ResilientResultSoleRefusal, res.ClassMethodSoleRefusal, res.ClassPropertySoleRefusal, res.ClassSubscriptSoleRefusal, res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal conformance report: %w", err)
	}
	res.Files["conformance.json"] = append(report, '\n')

	src, err := g.emitPackage(pkg, res)
	if err != nil {
		return nil, err
	}
	res.Files[fileBase+".gen.go"] = src

	// A module with nothing bound gets no differential test. There would be
	// nothing to compare, and a test file that passes over an empty case
	// list is exactly the thing this replaced: it would report success for
	// a package that binds nothing at all.
	if len(res.Bound) > 0 || len(res.Receivers) > 0 {
		test, err := g.emitVerify(pkg, res.Bound, res.Receivers)
		if err != nil {
			return nil, err
		}
		res.Files[fileBase+".gen_test.go"] = test
	}

	var variadicAdding, variadicChanging, variadicAddSymbol, variadicMutSymbol string
	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if method.appendComponents {
				if method.Mutating {
					variadicChanging = method.GoName
					variadicMutSymbol = symbolVar(receiver.GoName + method.GoName)
				} else {
					variadicAdding = method.GoName
					variadicAddSymbol = symbolVar(receiver.GoName + method.GoName)
				}
			}
		}
	}
	if variadicAdding != "" && variadicChanging != "" {
		constructor := urlFileURLWithPathConstructor(res.Receivers)
		if constructor == "" {
			return nil, fmt.Errorf("variadic components test has no URL constructor")
		}
		source := strings.NewReplacer("APPENDING_COMPONENTS", variadicAdding, "APPEND_COMPONENTS", variadicChanging, "VARIADIC_ADD_SYMBOL", variadicAddSymbol, "VARIADIC_MUT_SYMBOL", variadicMutSymbol, ".NewURL(", "."+constructor+"(").Replace(appendComponentsGate)
		test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
		if err != nil {
			return nil, fmt.Errorf("format variadic components test: %w", err)
		}
		res.Files[fileBase+".append_components_test.go"] = test
	}

	var scalarPath, scalarComponent string
	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if method.appendScalar {
				if method.Labels[0] == "path" {
					scalarPath = method.GoName
				} else {
					scalarComponent = method.GoName
				}
			}
		}
	}
	if scalarPath != "" && scalarComponent != "" {
		constructor := urlFileURLWithPathConstructor(res.Receivers)
		if constructor == "" {
			return nil, fmt.Errorf("scalar append test has no URL constructor")
		}
		source := strings.ReplaceAll(appendScalarGate, "APPEND_PATH", scalarPath)
		source = strings.ReplaceAll(source, "APPEND_COMPONENT", scalarComponent)
		source = strings.ReplaceAll(source, ".NewURL(", "."+constructor+"(")
		test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
		if err != nil {
			return nil, fmt.Errorf("format scalar append test: %w", err)
		}
		res.Files[fileBase+".append_scalar_test.go"] = test
	}

	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if !method.appendingComponent {
				continue
			}
			constructor := urlFileURLWithPathConstructor(res.Receivers)
			if constructor == "" {
				return nil, fmt.Errorf("appending component test has no URL constructor")
			}
			source := strings.ReplaceAll(appendingComponentGate, "APPEND_COMPONENT", method.GoName)
			source = strings.ReplaceAll(source, ".NewURL(", "."+constructor+"(")
			test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
			if err != nil {
				return nil, fmt.Errorf("format appending component test: %w", err)
			}
			res.Files[fileBase+".appending_component_test.go"] = test
		}
	}

	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if !method.appendingPath {
				continue
			}
			constructor := urlFileURLWithPathConstructor(res.Receivers)
			if constructor == "" {
				return nil, fmt.Errorf("appending path test has no URL constructor")
			}
			source := strings.ReplaceAll(appendingPathGate, "APPEND_METHOD", method.GoName)
			source = strings.ReplaceAll(source, ".NewURL(", "."+constructor+"(")
			test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
			if err != nil {
				return nil, fmt.Errorf("format appending path test: %w", err)
			}
			res.Files[fileBase+".appending_path_test.go"] = test
		}
	}

	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if !method.bookmarkCreation {
				continue
			}
			constructor := urlFileURLWithPathConstructor(res.Receivers)
			if constructor == "" {
				return nil, fmt.Errorf("bookmark creation test has no URL constructor")
			}
			source := strings.ReplaceAll(bookmarkCreationGate, "BOOKMARK_METHOD", method.GoName)
			source = strings.ReplaceAll(source, ".NewURL(", "."+constructor+"(")
			test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
			if err != nil {
				return nil, fmt.Errorf("format bookmark creation test: %w", err)
			}
			res.Files[fileBase+".bookmark_creation_test.go"] = test
		}
	}

	for _, receiver := range res.Receivers {
		for _, in := range receiver.initializers() {
			if in.InitIdentity != aliasResolutionIdentity {
				continue
			}
			constructor := urlFileURLWithPathConstructor(res.Receivers)
			if constructor == "" {
				return nil, fmt.Errorf("alias resolution test has no file URL constructor")
			}
			source := strings.ReplaceAll(aliasResolutionGate, "ALIAS_INIT", in.GoName)
			source = strings.ReplaceAll(source, ".NewURL(", "."+constructor+"(")
			test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
			if err != nil {
				return nil, fmt.Errorf("format alias resolution test: %w", err)
			}
			res.Files[fileBase+".alias_resolution_test.go"] = test
		}
	}
	for _, binding := range res.Bound {
		var source, suffix string
		switch {
		case binding.bookmarkWrite:
			source, suffix = bookmarkWriteTests, ".bookmark_test.go"
		case binding.bookmarkResourceValues:
			source, suffix = bookmarkResourceValuesGate, ".bookmark_resource_values_test.go"
		case binding.bookmarkRead:
			source, suffix = bookmarkReadTests, ".bookmark_read_test.go"
		default:
			continue
		}
		constructor := urlFileURLWithPathConstructor(res.Receivers)
		if constructor == "" {
			return nil, fmt.Errorf("bookmark test has no URL constructor")
		}
		source = strings.ReplaceAll(source, ".NewURL(", "."+constructor+"(")
		test, err := format.Source([]byte("// Code generated by swiftgen. DO NOT EDIT.\npackage " + pkg + "\n" + source))
		if err != nil {
			return nil, fmt.Errorf("format bookmark test: %w", err)
		}
		res.Files[fileBase+suffix] = test
	}
	return res, nil
}

// generatedFileBase returns a Go-visible base name for files in pkg. Go
// ignores files whose names begin with an underscore, although an underscore
// is valid at the start of a package identifier.
func generatedFileBase(pkg string) string {
	if strings.HasPrefix(pkg, "_") {
		return "swift" + pkg
	}
	return pkg
}

// packageUsesRuntime reports whether the generated package opens a Swift
// runtime handle: a receiver wrapper needs one to copy and destroy a value, and
// a conformance query needs one to ask for a witness table.
func packageUsesRuntime(res *Result) bool {
	// A throwing binding needs one too: the error box arrives at +1 and
	// swift_errorRelease is the runtime's, not the module's.
	return packageUsesThrows(res) || len(res.Receivers) > 0 || len(res.Iterators) > 0 || len(res.OwnedValues) > 0 || len(res.Witnesses) > 0 || packageUsesExistential(res) ||
		packageUsesOpaque(res) || packageUsesOwnedClass(res) || packageUsesAsyncIndirect(res) || packageUsesGenericValues(res)
}

func packageUsesGenericValues(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.GenericValue != "" {
			return true
		}
	}
	return false
}

func packageUsesFailable(res *Result) bool {
	for _, v := range res.OwnedValues {
		if len(v.Initializers) != 0 {
			return true
		}
	}
	for _, r := range res.Receivers {
		for _, in := range r.initializers() {
			if in.Failable {
				return true
			}
		}
	}
	return false
}

// packageUsesAsyncIndirect reports whether any async binding returns a value
// through a buffer this package allocates. It needs the runtime for the same
// two reasons a receiver wrapper does: the buffer is sized from the type's own
// value witness table, reached through its metadata, and destroyed through the
// same table.
func packageUsesAsyncIndirect(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.Async && bind.AsyncReceiver != "" {
			return true
		}
	}
	return false
}

// packageUsesMainActor reports whether any binding is isolated to the main
// actor. A package with one needs the process's main thread to drain
// libdispatch's main queue; a package with none needs nothing.
func packageUsesMainActor(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.AsyncMainActor {
			return true
		}
	}
	return false
}

// packageUsesThrows reports whether any binding reads the error register.
func packageUsesThrows(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.Throws {
			return true
		}
	}
	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if method.Throws {
				return true
			}
		}
		for _, in := range receiver.Initializers {
			if in.Throws {
				return true
			}
		}
	}
	return false
}

func packageUsesFloatTest(bound []Binding, receivers []ReceiverBinding) bool {
	for _, bind := range bound {
		if containsFloat(bind.Params) || containsFloatShape(bind.ParamShapes) {
			return true
		}
	}
	for _, receiver := range receivers {
		// Every initializer, not only the primary: the differential
		// builds a receiver once per constructor (see
		// differentialArms), so a float argument in any of them is a
		// row that spells math. Asking InitParams alone left
		// Date.init(timeIntervalSince1970:) rendering math.Copysign
		// into a file that did not import math.
		for _, init := range receiver.initializers() {
			if containsFloat(init.Params) {
				return true
			}
		}
		for _, method := range receiver.Methods {
			if containsFloat(method.Params) {
				return true
			}
		}
	}
	return false
}

func packageUsesFloat(res *Result) bool {
	if packageUsesVector(res) {
		// The vector renderer is written in terms of math, strconv and
		// strings, the same three the scalar one needs.
		return true
	}
	for _, bind := range res.Bound {
		if bind.Result == "float64" || bind.Result == "float32" || bind.ResultShape.file == swiftcall.KindFloat || containsFloatShape([]shape{bind.ResultShape}) || containsFloat(bind.Params) || containsFloatShape(bind.ParamShapes) {
			return true
		}
	}
	for _, receiver := range res.Receivers {
		if containsFloat(receiver.InitParams) {
			return true
		}
		for _, method := range receiver.Methods {
			if method.Result == "float64" || containsFloat(method.Params) {
				return true
			}
		}
		for _, property := range receiver.Properties {
			if property.Type == "float64" || property.Type == "float32" || property.Type == "OptionalFloat64" || property.Type == "OptionalFloat32" {
				return true
			}
		}
	}
	return false
}

// optionalPayloadKind is the kind of an optional shape's payload, or
// shapeScalar's zero value for a shape that is not an optional.
func optionalPayloadKind(s shape) shapeKind {
	if s.kind == shapeOptional {
		return s.elems[0].kind
	}
	return 0
}

// packageUsesVector reports whether any binding takes or returns a vector, and
// so needs the generated vector renderer.
func packageUsesVector(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.ResultShape.kind == shapeVector {
			return true
		}
		for _, s := range bind.ParamShapes {
			if s.kind == shapeVector {
				return true
			}
		}
	}
	return false
}

// containsFloatShape reports whether any parameter shape lowers to the
// floating-point file or a float-returning tuple.
func containsFloatShape(shapes []shape) bool {
	for _, s := range shapes {
		if s.file == swiftcall.KindFloat || s.file == swiftcall.KindVector {
			return true
		}
		// A Double? or Float? travels in integer words, but its
		// decoder and renderer are written in terms of math.
		if k := optionalPayloadKind(s); k == shapeDouble || k == shapeFloat {
			return true
		}
	}
	return false
}

func containsFloat(types []string) bool {
	for _, typ := range types {
		if typ == "float64" || typ == "float32" {
			return true
		}
	}
	return false
}

func sortedAccepted(in []AcceptedDeclaration) []AcceptedDeclaration {
	out := append([]AcceptedDeclaration(nil), in...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

func sortedRefusedByIndex(in []Refusal) []Refusal {
	out := append([]Refusal(nil), in...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

// nameDerivedPropertyRefusals replaces [swiftinterface.Classify]'s default
// for a non-static var with the reason the generator's own path derived for
// the declaration.
//
// The default is written before a nominal, a module or a type has been looked
// at, and [Generator.extensionMemberRefusal] passes it straight through ahead
// of every clause it would otherwise ask, because a var's verdict is never
// direct. So the ledger reported a default where a derived answer existed,
// and the default's sentence was read as a finding four times over.
//
// This runs as a post-pass rather than inside the refusal path for the reason
// [Generator.relabelReceiverlessScalarProperties] records: the passes above
// key on the blanket strings, and replacing a string before they read it
// withholds the rows they promote. [Generator.acceptOwnedValueProperties]
// moves seven getters this generator had already emitted out of the ledger by
// matching this very default, and it must see it.
func (g *Generator) nameDerivedPropertyRefusals(res *Result, receivers []ReceiverBinding) {
	built := make(map[string]bool, len(receivers))
	for _, r := range receivers {
		built[r.TypeName] = true
	}
	for i := range res.Refused {
		r := &res.Refused[i]
		if r.Reason != swiftinterface.UnmeasuredPropertyDefault {
			continue
		}
		why := g.derivedPropertyRefusal(&g.Decls[r.Index], built)
		if why == "" {
			continue
		}
		for j, reason := range r.ReceiverReasons {
			if reason == r.Reason {
				r.ReceiverReasons[j] = why
			}
		}
		r.Reason = why
	}
}

// overloadName names a static method whose Go name is already held by
// another member of its overload set. The holder keeps its name exactly;
// the newcomer takes the holder's name with the Go-cased argument labels
// it has and the holder lacks appended, in declaration order, so
// omitSpecificSubdomains(_:includeMultiLevelSubdomains:when:matches:)
// beside omitSpecificSubdomains(_:includeMultiLevelSubdomains:) is
// OmitSpecificSubdomainsWhenMatches. Which overload holds the plain name
// is whichever was bound first; nothing else about the order matters.
// A wildcard label names nothing and is not appended. ok is false when
// the holder's labels were not recorded or no label is left to append;
// the caller also refuses when the appended name is itself taken.
func overloadName(held string, labels []string, holderLabels map[string][]string) (string, bool) {
	holder, ok := holderLabels[held]
	if !ok {
		return "", false
	}
	has := make(map[string]int)
	for _, l := range holder {
		has[l]++
	}
	suffix := ""
	for _, l := range labels {
		if has[l] > 0 {
			has[l]--
			continue
		}
		if l == "" {
			continue
		}
		suffix += exportedName(l)
	}
	if suffix == "" {
		return "", false
	}
	return held + suffix, true
}
