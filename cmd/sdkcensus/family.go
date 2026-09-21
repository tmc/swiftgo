package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
)

// A family is a named sub-population of one framework's declarations, so that
// the census can report a type the way the work is actually organised: the
// URL family is a slice of Foundation, not a framework of its own.
//
// Member and Boilerplate are deliberately the same predicates the committed
// gate uses, restated here against the fields this walk has rather than
// against a [swiftinterface.Decl]. TestURLFamilyMatchesTheCommittedCensus
// holds the two together; a family whose numbers drift from its gate is worth
// less than no family section at all, because it reads as a second opinion
// when it is really the same measurement spelled twice.
type family struct {
	Name string
	// Member reports whether a declaration belongs to the family.
	Member func(parentType, identity string) bool
	// Boilerplate names the exclusion entry a declaration matches, empty
	// when it is real API. The entry is returned rather than a bool so the
	// report can show the split: an exclusion that silently changes size
	// moves the denominator every number here rests on.
	Boilerplate func(name, identity string, kind swiftinterface.DeclKind) string
}

// urlFamily is Foundation.URL and everything written on it.
//
// The trailing dot in the identity prefixes is load-bearing: without it the
// predicate also selects URLSession, URLRequest, URLComponents and URLError,
// which is 597 declarations rather than 220.
var urlFamily = family{
	Name: "URL",
	Member: func(parentType, identity string) bool {
		parent := strings.TrimPrefix(parentType, "Foundation.")
		if parent == "URL" || strings.HasPrefix(parent, "URL.") {
			return true
		}
		return strings.HasPrefix(identity, "Foundation.URL.") ||
			strings.HasPrefix(identity, "Foundation.ext:URL.")
	},
	Boilerplate: boilerplateEntry,
}

// apiClass names why no Go caller would ever call a declaration, empty when
// one might. It is the coarse half of one rule: boilerplateEntry below names
// the same rows individually, for the report's breakdown and for the
// per-entry guard the generator's census keeps, and the two must not be able
// to disagree, so boilerplateEntry is written in terms of this.
//
// The underscore rule carries the weight here. Foundation writes
// _bridgeToObjectiveC, _forceBridgeFromObjectiveC,
// _conditionallyBridgeFromObjectiveC, _unconditionallyBridgeFromObjectiveC,
// _toCustomAnyHashable, _getObjectiveCType and _nsError onto its bridged
// value types; all are runtime hooks, none is callable API. A name list would
// rot as the SDK adds more, so the prefix is the rule and the two named cases
// below are the exceptions the prefix does not reach.
func apiClass(name, identity string, kind swiftinterface.DeclKind) string {
	if strings.HasPrefix(name, "_") {
		return "objc-bridging"
	}
	switch name {
	case "==", "hash", "hashValue", "encode", "description", "debugDescription":
		return "protocol-witness"
	case "customPlaygroundQuickLook":
		return "playground"
	}
	if kind == swiftinterface.KindInit {
		switch {
		case strings.Contains(identity, "from: any Swift.Decoder"):
			return "protocol-witness"
		case strings.Contains(identity, "fileReferenceLiteralResourceName:"):
			// _ExpressibleByFileReferenceLiteral; the compiler calls
			// it for a #fileReference literal, not a caller.
			return "protocol-witness"
		}
	}
	return ""
}

// boilerplateEntry names the exclusion entry a declaration matches, at the
// granularity swiftgen/testdata/url-family.json pins: one entry per witness
// name, and one entry for the whole ObjC bridging class. The strings are the
// generator's urlFamilyBoilerplateEntries verbatim, because the pin compares
// the breakdown entry by entry.
func boilerplateEntry(name, identity string, kind swiftinterface.DeclKind) string {
	switch apiClass(name, identity, kind) {
	case "":
		return ""
	case "objc-bridging":
		return "objc-bridging"
	}
	if kind == swiftinterface.KindInit {
		switch {
		case strings.Contains(identity, "from: any Swift.Decoder"):
			return "init(from: any Swift.Decoder)"
		case strings.Contains(identity, "fileReferenceLiteralResourceName:"):
			return "init(fileReferenceLiteralResourceName: Swift.String)"
		}
	}
	return name
}

var families = map[string]family{"URL": urlFamily}

// familyNames lists the selectable families for the flag's error message.
func familyNames() []string {
	var names []string
	for name := range families {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// A familyReport is one family's census. RealAPI is the population with the
// boilerplate exclusion removed, and is the denominator worth quoting: a
// conformance requirement the compiler writes for every Codable type says
// nothing about how much of URL swiftgo expresses.
type familyReport struct {
	Name              string
	Total             int
	Accepted          int
	Refused           int
	Boilerplate       int
	RealAPI           int
	RealAPIAccepted   int
	BoilerplateByName map[string]int
	Refusals          map[string]int
	// RefusalsRealAPI counts, per reason, only the refused declarations
	// apiClass calls real. A reason is ranked as work, so counting a
	// bridging hook under it sizes a lever that has nothing behind it:
	// "member of extension Foundation.URL; extension has conformance" is
	// 8 rows and 0 of them are API.
	RefusalsRealAPI map[string]int
	// Examples holds, per reason, up to examples real-API identities that
	// hit it. A reason is a sentence about a shape, and the shape is
	// usually only legible from the declarations it refused: "extension
	// has conformance" reads as a parser limit until the rows turn out to
	// be bridging hooks. Real-API rows only, for the same reason the
	// histogram is split -- an example that no caller would call teaches
	// the reader nothing about the lever.
	Examples map[string][]string
	examples int
}

func newFamilyReport(name string, examples int) *familyReport {
	return &familyReport{
		Name:              name,
		BoilerplateByName: map[string]int{},
		Refusals:          map[string]int{},
		RefusalsRealAPI:   map[string]int{},
		Examples:          map[string][]string{},
		examples:          examples,
	}
}

// add records one declaration. reason is empty for an accepted declaration.
func (f *familyReport) add(fam family, name, identity, reason string, kind swiftinterface.DeclKind) {
	f.Total++
	entry := fam.Boilerplate(name, identity, kind)
	if entry != "" {
		f.Boilerplate++
		f.BoilerplateByName[entry]++
	} else {
		f.RealAPI++
	}
	if reason == "" {
		f.Accepted++
		if entry == "" {
			f.RealAPIAccepted++
		}
		return
	}
	f.Refused++
	f.Refusals[reason]++
	if apiClass(name, identity, kind) == "" {
		f.RefusalsRealAPI[reason]++
		if len(f.Examples[reason]) < f.examples {
			f.Examples[reason] = append(f.Examples[reason], identity)
		}
	}
}

// Report renders the family section. The refusal histogram is first-blocker
// only and says so: lifting one clause off a group has repeatedly exposed a
// second blocker standing behind it, so a group's size is the size of an
// investigation and not of a fix. TestURLFamilyCensus in package swiftgen is
// the gate that does that decomposition.
func (f *familyReport) Report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s family: %d declarations | %d accepted | %d refused\n",
		f.Name, f.Total, f.Accepted, f.Refused)
	fmt.Fprintf(&b, "  real API: %d accepted of %d (%.2f%%), excluding %d boilerplate\n",
		f.RealAPIAccepted, f.RealAPI, percent(f.RealAPIAccepted, f.RealAPI), f.Boilerplate)

	b.WriteString("\n  boilerplate excluded:\n")
	for _, p := range sortedCounts(f.BoilerplateByName) {
		fmt.Fprintf(&b, "    %4d  %s\n", p.count, p.name)
	}

	b.WriteString("\n  first-blocker refusals, real API of all (investigation size, not unlockable count):\n")
	for _, p := range sortedCounts(f.Refusals) {
		fmt.Fprintf(&b, "    %4d of %4d  %s\n", f.RefusalsRealAPI[p.name], p.count, p.name)
		for _, id := range f.Examples[p.name] {
			fmt.Fprintf(&b, "                  %s\n", id)
		}
	}
	return b.String()
}

func percent(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d) * 100
}

type countedName struct {
	name  string
	count int
}

// sortedCounts orders by count and then by name, so that a report of two runs
// with the same counts is byte-identical and a diff shows only real movement.
func sortedCounts(m map[string]int) []countedName {
	var out []countedName
	for name, count := range m {
		out = append(out, countedName{name, count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].count != out[j].count {
			return out[i].count > out[j].count
		}
		return out[i].name < out[j].name
	})
	return out
}
