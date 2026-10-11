package swiftgen

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// VerifySamples records declaration-specific inputs for generated
// differentials. A declaration belongs here only when its stated input domain
// excludes the generic samples used for its parameter types.
type VerifySamples struct {
	Module             string                   `json:"module"`
	Bindings           []BindingSample          `json:"bindings"`
	ExternalProperties []ExternalPropertyOracle `json:"external_properties,omitempty"`
	DeinitObservers    []DeinitObserver         `json:"deinit_observers,omitempty"`
}

// A BindingSample gives valid argument rows for one declaration.
// Source names where the valid domain came from; it is required so a value
// chosen merely because it made the test pass cannot become an oracle.
type BindingSample struct {
	Identity   string     `json:"identity"`
	Source     string     `json:"source"`
	Rows       [][]int    `json:"rows,omitempty"`
	StringRows [][]string `json:"string_rows,omitempty"`
	// MapRows gives rows for a bound function or static method, rather
	// than a receiver initializer, whose every parameter is a
	// [String: String]: one map per argument.
	MapRows [][]map[string]string `json:"map_rows,omitempty"`
}

// An ExternalPropertyOracle names an accepted receiver property whose result
// cannot be compared by constructing the receiver independently on the Swift
// and Go sides. Source names the committed oracle that compares the same value
// through both languages; it is required so omission cannot masquerade as
// verification.
type ExternalPropertyOracle struct {
	Identity string `json:"identity"`
	Source   string `json:"source"`
}

// A DeinitObserver pairs a class receiver with the module function that counts
// its deinits.
//
// The generator cannot derive this pairing. A deinit counter is a zero-argument
// Int function, and nothing in that signature says which type it observes; the
// body that would say so is Swift the generator never reads. Stating it here is
// the only way the association becomes something the generator knows rather
// than assumes -- including for a module binding a single counter, where
// selection otherwise falls back on a convention rather than on evidence. See
// classLifetimeReceiver.
//
// Source records where the pairing was established and is required, so a
// counter cannot be entered silently. What it supplies is provenance, not
// validation: nothing here reads the cited file, so a Source that names the
// wrong place is caught by a human reading it, not by this package. What IS
// checked is that the pairing is well formed -- the class is an accepted class
// receiver and the observer is an accepted counter -- which rules out a pairing
// that could not be true, not one that merely is not.
//
// Class is the receiver's InitIdentity, the same identity BindingSample uses.
// Observer is the counter's Swift base name, which names one declaration
// because a counter is by construction a top-level function of the module.
type DeinitObserver struct {
	Class    string `json:"class"`
	Observer string `json:"observer"`
	Source   string `json:"source"`
}

func (g *Generator) verifySample(receiver ReceiverBinding) (BindingSample, bool) {
	if g.VerifySamples == nil {
		return BindingSample{}, false
	}
	for _, sample := range g.VerifySamples.Bindings {
		if sample.Identity == receiver.InitIdentity {
			return sample, true
		}
	}
	return BindingSample{}, false
}

func (g *Generator) validateVerifySamples(receivers []ReceiverBinding, bound []Binding) error {
	if g.VerifySamples == nil {
		return nil
	}
	if g.VerifySamples.Module != g.Module {
		return fmt.Errorf("verify samples module %q does not match generator module %q", g.VerifySamples.Module, g.Module)
	}
	// Every initializer, not only the first: the differential builds a
	// receiver once per constructor (see differentialArms), so a sample
	// belongs to the constructor it gives arguments to. Keying this on the
	// first initializer alone refused a sample for any other with "match no
	// accepted receiver initializer", which reads as the declaration not
	// being bound.
	receiverByInit := make(map[string]ReceiverBinding, len(receivers))
	for _, receiver := range receivers {
		for _, init := range receiver.initializers() {
			receiverByInit[init.InitIdentity] = receiver.withInitializer(init, armName(receiver, init))
		}
		// The first arm keeps the receiver's own name, which is what
		// the rest of the validation reports.
		receiverByInit[receiver.InitIdentity] = receiver
	}
	seen := make(map[string]bool, len(g.VerifySamples.Bindings))
	for _, sample := range g.VerifySamples.Bindings {
		if sample.Identity == "" {
			return fmt.Errorf("verify samples: binding has empty identity")
		}
		if seen[sample.Identity] {
			return fmt.Errorf("verify samples: duplicate binding %q", sample.Identity)
		}
		seen[sample.Identity] = true
		if sample.Source == "" {
			return fmt.Errorf("verify samples for %q have no source", sample.Identity)
		}
		if len(sample.MapRows) > 0 {
			// attachMapSamples has matched these to a binding and
			// checked their shape.
			continue
		}
		receiver, ok := receiverByInit[sample.Identity]
		if !ok {
			return fmt.Errorf("verify samples for %q match no accepted receiver initializer", sample.Identity)
		}
		if len(sample.Rows) == 0 && len(sample.StringRows) == 0 {
			return fmt.Errorf("verify samples for %q have no rows", sample.Identity)
		}
		if len(sample.Rows) > 0 && len(sample.StringRows) > 0 {
			return fmt.Errorf("verify samples for %q specify both rows and string_rows", sample.Identity)
		}
		if len(sample.Rows) > 0 {
			rows := make(map[string]bool, len(sample.Rows))
			for i, row := range sample.Rows {
				if len(row) != len(receiver.InitParams) {
					return fmt.Errorf("verify samples for %q row %d have %d arguments, want %d", sample.Identity, i, len(row), len(receiver.InitParams))
				}
				key := fmt.Sprint(row)
				if rows[key] {
					return fmt.Errorf("verify samples for %q repeat row %s", sample.Identity, key)
				}
				rows[key] = true
				for j, typ := range receiver.InitParams {
					if typ != "int" {
						return fmt.Errorf("verify samples for %q argument %d have Go type %s, want int", sample.Identity, j, typ)
					}
				}
			}
		}
		if len(sample.StringRows) > 0 {
			rows := make(map[string]bool, len(sample.StringRows))
			for i, row := range sample.StringRows {
				if len(row) != len(receiver.InitParams) {
					return fmt.Errorf("verify samples for %q row %d have %d arguments, want %d", sample.Identity, i, len(row), len(receiver.InitParams))
				}
				key := fmt.Sprint(row)
				if rows[key] {
					return fmt.Errorf("verify samples for %q repeat row %s", sample.Identity, key)
				}
				rows[key] = true
				for j, typ := range receiver.InitParams {
					if typ != "string" {
						return fmt.Errorf("verify samples for %q argument %d have Go type %s, want string", sample.Identity, j, typ)
					}
				}
			}
		}
	}
	properties := make(map[string]bool)
	for _, receiver := range receivers {
		for _, property := range receiver.Properties {
			properties[property.Identity] = true
		}
	}
	seenProperties := make(map[string]bool, len(g.VerifySamples.ExternalProperties))
	for _, oracle := range g.VerifySamples.ExternalProperties {
		if oracle.Identity == "" {
			return fmt.Errorf("verify samples: external property has empty identity")
		}
		if seenProperties[oracle.Identity] {
			return fmt.Errorf("verify samples: duplicate external property %q", oracle.Identity)
		}
		seenProperties[oracle.Identity] = true
		if oracle.Source == "" {
			return fmt.Errorf("verify samples for external property %q have no source", oracle.Identity)
		}
		if !properties[oracle.Identity] {
			return fmt.Errorf("verify samples for external property %q match no accepted receiver property", oracle.Identity)
		}
	}
	counters := make(map[string]bool)
	for _, counter := range deinitCounters(bound) {
		counters[counter.SwiftName] = true
	}
	seenObservers := make(map[string]bool, len(g.VerifySamples.DeinitObservers))
	for _, observer := range g.VerifySamples.DeinitObservers {
		if observer.Class == "" {
			return fmt.Errorf("verify samples: deinit observer has empty class")
		}
		if seenObservers[observer.Class] {
			return fmt.Errorf("verify samples: duplicate deinit observer for %q", observer.Class)
		}
		seenObservers[observer.Class] = true
		if observer.Source == "" {
			return fmt.Errorf("verify samples for deinit observer %q have no source", observer.Class)
		}
		receiver, ok := receiverByInit[observer.Class]
		if !ok {
			return fmt.Errorf("verify samples for deinit observer %q match no accepted receiver initializer", observer.Class)
		}
		if !receiver.IsClass {
			return fmt.Errorf("verify samples for deinit observer %q name %s, which is not a class and has no deinit", observer.Class, receiver.TypeName)
		}
		if observer.Observer == "" {
			return fmt.Errorf("verify samples for deinit observer %q have no observer", observer.Class)
		}
		if !counters[observer.Observer] {
			return fmt.Errorf("verify samples for deinit observer %q name observer %q, which is not an accepted zero-argument Int %s function", observer.Class, observer.Observer, deinitCounterSuffix)
		}
	}
	return nil
}

// attachMapSamples hands each map_rows sample to the binding it names, so the
// differential compares it on those rows instead of the generic ones. A sample
// that names no accepted binding, or a binding with a parameter that is not a
// [String: String], is an error: a row that silently falls back to the generic
// schedule reads as a comparison that was made.
func (g *Generator) attachMapSamples(res *Result) error {
	if g.VerifySamples == nil {
		return nil
	}
	bySymbol := make(map[string]int, len(res.Bound))
	for i, b := range res.Bound {
		bySymbol[b.Symbol] = i
	}
	identity := make(map[string][]string, len(res.Accepted))
	for _, a := range res.Accepted {
		identity[a.Identity] = a.Symbols
	}
	for _, sample := range g.VerifySamples.Bindings {
		if len(sample.MapRows) == 0 {
			continue
		}
		if len(sample.Rows) > 0 || len(sample.StringRows) > 0 {
			return fmt.Errorf("verify samples for %q mix map_rows with other rows", sample.Identity)
		}
		symbols, ok := identity[sample.Identity]
		if !ok || len(symbols) != 1 {
			return fmt.Errorf("verify samples for %q match no accepted binding", sample.Identity)
		}
		i, ok := bySymbol[symbols[0]]
		if !ok {
			return fmt.Errorf("verify samples for %q match no accepted binding", sample.Identity)
		}
		b := &res.Bound[i]
		for j, s := range b.ParamShapes {
			if s.kind != shapeDictionary || s.goType != "map[string]string" {
				return fmt.Errorf("verify samples for %q argument %d have Go type %s, want map[string]string", sample.Identity, j, b.Params[j])
			}
		}
		seen := make(map[string]bool, len(sample.MapRows))
		for r, row := range sample.MapRows {
			if len(row) != len(b.ParamShapes) {
				return fmt.Errorf("verify samples for %q row %d have %d arguments, want %d", sample.Identity, r, len(row), len(b.ParamShapes))
			}
			key := fmt.Sprint(row)
			if seen[key] {
				return fmt.Errorf("verify samples for %q repeat row %s", sample.Identity, key)
			}
			seen[key] = true
		}
		b.mapRows = sample.MapRows
	}
	return nil
}

// mapSampleArgs renders row of a binding's map_rows sample the way sampleArgs
// renders a generic row. Keys are written in sorted order so the generated
// source does not depend on map iteration.
func mapSampleArgs(bind Binding, row int) (swift, goCall string) {
	var sw, gc []string
	for i, m := range bind.mapRows[row%len(bind.mapRows)] {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var se, ge []string
		for _, k := range keys {
			se = append(se, swiftStringLiteral(k)+": "+swiftStringLiteral(m[k]))
			ge = append(ge, strconv.Quote(k)+": "+strconv.Quote(m[k]))
		}
		lit := "[:]"
		if len(se) > 0 {
			lit = "[" + strings.Join(se, ", ") + "]"
		}
		gc = append(gc, "map[string]string{"+strings.Join(ge, ", ")+"}")
		if label := bind.Labels[i]; label != "" {
			lit = label + ": " + lit
		}
		sw = append(sw, lit)
	}
	return strings.Join(sw, ", "), strings.Join(gc, ", ")
}

// deinitObservers returns the recorded class-to-counter pairings, if any.
func (g *Generator) deinitObservers() []DeinitObserver {
	if g == nil || g.VerifySamples == nil {
		return nil
	}
	return g.VerifySamples.DeinitObservers
}

func (g *Generator) hasExternalPropertyOracle(property PropertyBinding) bool {
	if g.VerifySamples == nil {
		return false
	}
	for _, oracle := range g.VerifySamples.ExternalProperties {
		if oracle.Identity == property.Identity {
			return true
		}
	}
	return false
}

func (g *Generator) receiverSampleRows(receiver ReceiverBinding) int {
	if sample, ok := g.verifySample(receiver); ok {
		if len(sample.StringRows) > 0 {
			return len(sample.StringRows)
		}
		return len(sample.Rows)
	}
	if n := g.formatStyleSampleRows(receiver); n > sampleRows {
		return n
	}
	return sampleRows
}

func (g *Generator) receiverSample(receiver ReceiverBinding, row, pos int) (string, string) {
	if receiver.init != nil && receiver.init.templateVariables {
		text := receiverSampleText(row, 1)
		if pos == 0 {
			return "URL.Template(\"https://sample.invalid/{x}\")!", "func() *URLTemplate { v,e:=lib.NewURLTemplate(\"https://sample.invalid/{x}\");if e!=nil{panic(e)};return v }()"
		}
		return "[URL.Template.VariableName(\"x\"): URL.Template.Value.text(" + swiftStringLiteral(text) + ")]", "func() []URLTemplateVariable { k,e:=lib.NewURLTemplateVariableName(\"x\");if e!=nil{panic(e)};v,e:=lib.URLTemplateValueText(" + strconv.Quote(text) + ");if e!=nil{k.Close();panic(e)};return []URLTemplateVariable{{Name:k,Value:v}} }()"
	}

	if receiver.init != nil && receiver.init.searchPath {
		switch pos {
		case 0:
			return "FileManager.SearchPathDirectory(rawValue: 9)!", "uint64(9)"
		case 1:
			return "FileManager.SearchPathDomainMask(rawValue: 1)", "uint64(1)"
		case 2:
			return "nil", "nil"
		case 3:
			return "false", "false"
		}
	}
	if receiver.init != nil && receiver.init.fileSystemRepresentation {
		switch pos {
		case 0:
			s := "/tmp/filesystem-sample-" + strconv.Itoa(row)
			return swiftStringLiteral(s), "[]byte(" + strconv.Quote(s) + ")"
		case 1:
			return receiverSampleSwift("bool", row, pos), receiverSampleGo("bool", row, pos)
		case 2:
			return "nil", "nil"
		}
	}

	if receiver.init != nil && receiver.init.templateArrayShape.kind == shapeArray {
		s := receiverSampleText(row, pos)
		return swiftStringLiteral(s) + ", " + swiftStringLiteral("tail"), "[]string{" + strconv.Quote(s) + ", \"tail\"}"
	}
	if sample, ok := g.verifySample(receiver); ok {
		if len(sample.StringRows) > 0 {
			s := sample.StringRows[row][pos]
			return swiftStringLiteral(s), strconv.Quote(s)
		}
		v := strconv.Itoa(sample.Rows[row][pos])
		return v, v
	}
	if _, ok := receiverSelfOptionalIndex(receiver.InitParams, receiver.GoName); ok {
		// The initializer takes a base value of its own type, and the
		// whole row is that schedule's: the base alternates .some and
		// .none, and the String rows are relative paths so that the
		// base is read at all. See receiverBaseSample.
		return g.receiverBaseSample(receiver, row, pos)
	}
	if fs := g.ownedOptionFactoriesGo(receiver.InitParams[pos]); len(fs) > 0 {
		return ownedOptionSample(fs, row/formatStyleURLCount(receiver), pos)
	}
	if receiver.InitThrows && (receiver.InitParams[pos] == "int" || receiver.InitParams[pos] == "int64") {
		// A throwing initializer's integer arguments come from the
		// throwing schedule, so both branches of its predicate are
		// rows, as for a throwing method's arguments.
		v := strconv.Itoa(throwSampleInt(row, pos))
		return v, v
	}
	if swift, goExpr, ok := g.ownedEnumReceiverSample(receiver.InitParams[pos], row, pos); ok {
		return swift, goExpr
	}
	return receiverSampleSwift(receiver.InitParams[pos], row, pos), receiverSampleGo(receiver.InitParams[pos], row, pos)
}
