//go:build darwin && arm64

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// nsErrorSpelling is the qualified spelling a swiftinterface prints for the
// Objective-C class NSError when it appears as a parameter type. It is a type
// identity and not a refusal reason: the refusal strings are being reworded by
// neighbouring lanes, and a population keyed on one silently empties.
const nsErrorSpelling = "Foundation.NSError"

// TestNSErrorConstructionLeverRows re-derives, without reading
// testdata/receiver-param-shapes.json, the blocked instance extension
// properties whose nominal cannot have a receiver built because some
// initializer of it wants an NSError.
//
// The census pin records 21 such rows under foundationNeeds. This test does
// not consult that file: it walks the SDK itself, installs [receiverInitTrace]
// on the pass that does the refusing, and keys every row on identity --
// module, extended nominal, and property name -- so that a reworded refusal
// cannot move the number in either direction.
//
// Two things are measured that the pin cannot distinguish:
//
//   - rowsWantingNSError is every blocked row some initializer of whose nominal
//     has a refused NSError parameter. It is the upper bound.
//   - rowsWantingOnlyNSError is the subset with an initializer whose EVERY
//     refused parameter is an NSError, which is the only subset construction of
//     NSError alone could move. The two being equal is the claim that NSError
//     closes a cluster rather than one column of a multi-argument initializer,
//     and it is checked here rather than asserted.
func TestNSErrorConstructionLeverRows(t *testing.T) {
	interfaces := nsErrorInterfaces(t)

	type refusedInit struct {
		// refusedTypes is the spelling of every parameter the receiver
		// path refused on one considered initializer.
		refusedTypes []string
		// wideRefused reports, per refused parameter, that the wider
		// top-level parameter path refuses the spelling too, and
		// notStruct that the wider path does not classify it as a
		// resilient struct. Both bear on whether constructing the
		// argument would be enough: a parameter no path lowers needs a
		// lowering before it needs a value.
		wideRefused, notStruct []bool
	}
	type rowTrace struct {
		inits    []refusedInit
		allShape bool
	}
	var seen map[string][]refusedInit
	var everyStep map[string][]string
	var tracing *Generator
	receiverInitTrace = func(nominal string, in *swiftinterface.Decl, step, detail string) {
		everyStep[nominal] = append(everyStep[nominal], step)
		if step != "param shapes refused" || tracing == nil {
			return
		}
		var e refusedInit
		for i, p := range in.Params {
			if _, why := tracing.receiverParamWhy(nominal, i, p); why == "" {
				continue
			}
			e.refusedTypes = append(e.refusedTypes,
				strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p.Type), "sending ")))
			_, wideWhy := tracing.paramShapeOf(p)
			e.wideRefused = append(e.wideRefused, wideWhy != "")
			e.notStruct = append(e.notStruct, tracing.argumentNominal(p) == "")
		}
		seen[nominal] = append(seen[nominal], e)
	}
	defer func() { receiverInitTrace = nil }()

	population, blocked, tracedInits, admittedInits := 0, 0, 0, 0
	wanting := map[string]int{}     // module.Nominal -> rows wanting an NSError
	onlyWanting := map[string]int{} // ... whose every refused param on some init is one
	var wantingIDs []string         // module.Nominal.property#index, the identity of each row
	wideRefusedParams, notStructParams, nsErrorParams := 0, 0, 0
	frameworks := 0
	for _, iface := range interfaces {
		module := strings.TrimSuffix(filepath.Base(filepath.Dir(iface)), ".swiftmodule")
		g, ok := nsErrorGenerator(iface, module)
		if !ok {
			continue
		}
		seen, everyStep = map[string][]refusedInit{}, map[string][]string{}
		tracing = &g
		res, err := g.Generate()
		if err != nil {
			continue
		}
		frameworks++
		refused := make(map[int]bool, len(res.Refused))
		for _, ref := range res.Refused {
			refused[ref.Index] = true
		}
		for _, steps := range everyStep {
			for _, s := range steps {
				tracedInits++
				if s == "" {
					admittedInits++
				}
			}
		}
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Kind != swiftinterface.KindVar || d.Scope != swiftinterface.ScopeExtension || d.IsStatic || !refused[i] {
				continue
			}
			population++
			steps := everyStep[d.ExtensionNominal]
			if len(steps) == 0 {
				continue
			}
			row := rowTrace{inits: seen[d.ExtensionNominal], allShape: true}
			for _, s := range steps {
				if s != "param shapes refused" {
					row.allShape = false
				}
			}
			if !row.allShape {
				continue
			}
			blocked++
			any, only := false, false
			for _, in := range row.inits {
				if len(in.refusedTypes) == 0 {
					continue
				}
				all := true
				for j, rt := range in.refusedTypes {
					if rt == nsErrorSpelling {
						any = true
						nsErrorParams++
						if in.wideRefused[j] {
							wideRefusedParams++
						}
						if in.notStruct[j] {
							notStructParams++
						}
					} else {
						all = false
					}
				}
				if all {
					only = true
				}
			}
			key := module + "." + d.ExtensionNominal
			if any {
				wanting[key]++
				wantingIDs = append(wantingIDs, fmt.Sprintf("%s.%s#%d", key, d.Name, i))
			}
			if only {
				onlyWanting[key]++
			}
		}
	}

	total, onlyTotal := 0, 0
	for _, n := range wanting {
		total += n
	}
	for _, n := range onlyWanting {
		onlyTotal += n
	}
	sort.Strings(wantingIDs)
	t.Logf("%d frameworks walked, %d refused instance extension vars, %d traced initializers (%d admitted), %d blocked at parameter shape",
		frameworks, population, tracedInits, admittedInits, blocked)
	t.Logf("rows wanting %s: %d over %v", nsErrorSpelling, total, wanting)
	t.Logf("rows whose every refused parameter on some initializer is one: %d over %v", onlyTotal, onlyWanting)
	t.Logf("row identities: %s", strings.Join(wantingIDs, " "))
	t.Logf("%s parameter observations on those rows: %d, of which the wider top-level parameter path also refuses %d and classifies %d as something other than a resilient struct",
		nsErrorSpelling, nsErrorParams, wideRefusedParams, notStructParams)

	// Vacuity guards. A walk that produced nothing satisfies every count
	// below for free, and this campaign has shipped such a gate.
	if frameworks == 0 || population == 0 {
		t.Fatalf("empty population: %d frameworks, %d refused instance extension vars", frameworks, population)
	}
	if tracedInits == 0 {
		t.Fatalf("receiverInitTrace never fired; every count here is about a hook that is not installed")
	}
	if admittedInits == 0 {
		t.Fatalf("receiverInitTrace reported %d drops and no admission; it is installed on one arm only", tracedInits)
	}
	if blocked == 0 {
		t.Fatalf("no row was blocked at parameter shape; the NSError count below would be zero for the wrong reason")
	}
	if total == 0 {
		t.Fatalf("no blocked row wants an %s; either the lever is gone or this walk is not seeing the parameter spellings", nsErrorSpelling)
	}
	if len(wantingIDs) != total {
		t.Fatalf("identity list holds %d rows and the count is %d", len(wantingIDs), total)
	}
	distinct := map[string]bool{}
	for _, id := range wantingIDs {
		distinct[id] = true
	}
	if len(distinct) != total {
		t.Fatalf("identity list holds %d distinct keys for %d rows; the key is not an identity", len(distinct), total)
	}
	if nsErrorParams == 0 {
		t.Fatalf("no %s parameter observation; the shape classification below is about nothing", nsErrorSpelling)
	}
	// The lever is about producing a value. These two say a value would
	// not be enough: the wider top-level parameter path, which lowers far
	// more than the receiver path, refuses this spelling as well, and does
	// not see a resilient struct behind it.
	if wideRefusedParams != nsErrorParams {
		t.Errorf("the wider parameter path lowers %d of %d %s parameters; it refused all of them when this was measured",
			nsErrorParams-wideRefusedParams, nsErrorParams, nsErrorSpelling)
	}
	if notStructParams != nsErrorParams {
		t.Errorf("%d of %d %s parameters are classified as a resilient struct; none were when this was measured",
			nsErrorParams-notStructParams, nsErrorParams, nsErrorSpelling)
	}

	const wantRows = 21
	if total != wantRows {
		t.Errorf("re-derived %d rows wanting %s, the census pin records %d; the discrepancy is the finding",
			total, nsErrorSpelling, wantRows)
	}
	if onlyTotal != total {
		t.Errorf("%d of %d %s rows have an initializer whose every refusal is one; "+
			"the remaining %d are multi-argument and constructing %s alone does not reach them",
			onlyTotal, total, nsErrorSpelling, total-onlyTotal, nsErrorSpelling)
	}
}

// TestNSErrorIsNotDeclaredInAnySwiftinterface is the crux of the lever. Every
// receiver this generator builds is built by calling an initializer it read
// out of a .swiftinterface. NSError is an Objective-C class: it is extended by
// the Foundation overlay but declared nowhere in Swift's textual interfaces,
// and its Swift symbol mangles in the clang module __C ($sSo8NSErrorC
// demangles to __C.NSError), which no interface in this SDK spells.
//
// The test scans every framework interface for a declaration of the nominal
// and for any initializer of it, and carries a positive control: the same scan
// must find both the nominal and the initializer of CocoaError, the Swift
// struct whose own initializer takes the NSError. Without that control a
// scanner that matched nothing would prove the negative for free.
func TestNSErrorIsNotDeclaredInAnySwiftinterface(t *testing.T) {
	interfaces := nsErrorInterfaces(t)

	files, decls := 0, 0
	mentions := 0 // declarations naming NSError anywhere in a parameter or result
	var nominalDecls, initDecls []string
	controlNominal, controlInit := 0, 0
	for _, iface := range interfaces {
		module := strings.TrimSuffix(filepath.Base(filepath.Dir(iface)), ".swiftmodule")
		parsed, err := swiftinterface.ParseModuleFile(iface, module)
		if err != nil {
			continue
		}
		files++
		for i := range parsed.Decls {
			d := &parsed.Decls[i]
			decls++
			named := func(name string) bool {
				switch d.Kind {
				case swiftinterface.KindClass, swiftinterface.KindStruct, swiftinterface.KindEnum:
					return d.Name == name
				}
				return false
			}
			inited := func(name string) bool {
				return d.Kind == swiftinterface.KindInit &&
					(d.ParentType == name || d.ExtensionNominal == name)
			}
			if named("NSError") {
				nominalDecls = append(nominalDecls, fmt.Sprintf("%s.%s (%s) in %s", module, d.Name, d.Kind, iface))
			}
			if inited("NSError") {
				initDecls = append(initDecls, fmt.Sprintf("%s.NSError.init%v in %s", module, d.Labels, iface))
			}
			if named("CocoaError") {
				controlNominal++
			}
			if inited("CocoaError") {
				controlInit++
			}
			for _, p := range d.Params {
				if strings.Contains(p.Type, "NSError") {
					mentions++
					break
				}
			}
		}
	}

	t.Logf("%d interfaces parsed, %d declarations; %d declarations take an NSError-spelled parameter",
		files, decls, mentions)
	t.Logf("declarations OF the NSError nominal: %d %v", len(nominalDecls), nominalDecls)
	t.Logf("initializers of NSError: %d %v", len(initDecls), initDecls)
	t.Logf("positive control CocoaError: %d nominal declarations, %d initializers", controlNominal, controlInit)

	if files == 0 || decls == 0 {
		t.Fatalf("empty scan: %d interfaces, %d declarations", files, decls)
	}
	if controlNominal == 0 || controlInit == 0 {
		t.Fatalf("positive control failed: the scan found %d CocoaError nominals and %d initializers, "+
			"so its finding nothing for NSError says nothing", controlNominal, controlInit)
	}
	if mentions == 0 {
		t.Fatalf("no declaration in the SDK spells an NSError parameter; the scan is not reading parameter types")
	}
	if len(nominalDecls) != 0 || len(initDecls) != 0 {
		t.Errorf("NSError IS declared in a swiftinterface (%d nominals, %d initializers); "+
			"the lever is not closed by declaration and must be re-sized", len(nominalDecls), len(initDecls))
	}
}

// nsErrorInterfaces lists the arm64e macOS interfaces of the SDK's frameworks.
func nsErrorInterfaces(t *testing.T) []string {
	t.Helper()
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		fixture.SkipOrFail(t, "xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	root := filepath.Join(sdk, "System", "Library", "Frameworks")
	var out []string
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && info.Name() == "arm64e-apple-macos.swiftinterface" {
			out = append(out, path)
		}
		return nil
	})
	if err != nil || len(out) == 0 {
		fixture.SkipOrFail(t, "finding arm64e-apple-macos.swiftinterface under %s: %v (%d found)", root, err, len(out))
	}
	sort.Strings(out)
	return out
}

// nsErrorGenerator builds this test's own generator for one framework. It is a
// copy of the census's on purpose: this walk must not move when a neighbouring
// test's helper does.
func nsErrorGenerator(iface, module string) (Generator, bool) {
	parsed, err := swiftinterface.ParseModuleFile(iface, module)
	if err != nil {
		return Generator{}, false
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	library := "/System/Library/Frameworks/" + module + ".framework/" + module
	probe, err := ProbeImage(library)
	if err != nil {
		return Generator{}, false
	}
	require, err := RequirementsFor(module, "arm64e")
	if err != nil {
		require = Requirements(module)
	}
	return Generator{
		Module: module, Library: library, Interface: iface, Header: parsed.Header,
		MinimumMacOS: "26.0", Decls: parsed.Decls, Protocols: parsed.Protocols,
		Typealiases: parsed.Typealiases, Probe: probe, Require: &require,
		skipSoleMetrics: true,
	}, true
}

// TestNSErrorRefusalIsDerivedNotDefaulted asks whether the refusal of an
// NSError parameter is produced by something that examined NSError, or is a
// fall-through label that would say the same for any spelling.
//
// The question is not rhetorical. This campaign's largest single refusal, 576
// rows, turned out to be a classifier DEFAULT written before anything was
// looked at, naming a mechanism that refused exactly zero rows. Before "NSError
// is refused" is accepted as a cause, the refusal has to be shown to move when
// a fact about the type moves.
//
// The probe is an A/B over spellings against Foundation's own generator, with
// each arm's own control:
//
//   - Foundation.CocoaError and Foundation.URL are declared structs in the
//     module being generated;
//   - Foundation.NSError is declared nowhere;
//   - Foundation.NoSuchTypeZZ is a spelling of nothing at all.
//
// A path whose answer is the same for all four examined none of them.
func TestNSErrorRefusalIsDerivedNotDefaulted(t *testing.T) {
	interfaces := nsErrorInterfaces(t)
	var foundation string
	for _, iface := range interfaces {
		if strings.Contains(iface, "/Foundation.framework/") {
			foundation = iface
		}
	}
	if foundation == "" {
		fixture.SkipOrFail(t, "no Foundation interface among the %d found", len(interfaces))
	}
	g, ok := nsErrorGenerator(foundation, "Foundation")
	if !ok {
		fixture.SkipOrFail(t, "building a generator for %s", foundation)
	}

	spellings := []string{
		"Foundation.CocoaError",
		"Foundation.URL",
		nsErrorSpelling,
		"Foundation.NoSuchTypeZZ",
		"Swift.Int",
	}
	wide := map[string]string{}
	narrow := map[string]string{}
	for _, s := range spellings {
		p := swiftinterface.Param{Type: s, Ownership: "__shared"}
		shp, why := g.paramShapeOf(p)
		if why == "" {
			why = "lowered: " + shapeKindName(shp.kind)
		}
		wide[s] = why
		if _, nw := g.receiverParamWhy("CocoaError", 0, p); nw == "" {
			narrow[s] = "lowered"
		} else {
			narrow[s] = nw
		}
		// Both paths interpolate the spelling into the message, so two
		// answers that differ only there are the SAME answer. Comparing
		// them raw reports a difference that is only the type's own
		// name, which is how this probe first read the NSError arm.
		wide[s] = strings.ReplaceAll(wide[s], s, "<T>")
		narrow[s] = strings.ReplaceAll(narrow[s], s, "<T>")
		t.Logf("%-28s wide=%q receiver=%q", s, wide[s], narrow[s])
	}

	if len(wide) != len(spellings) {
		t.Fatalf("probed %d spellings and recorded %d answers", len(spellings), len(wide))
	}
	// Vacuity: the probe must be able to produce a lowering at all, or
	// "everything is refused" would be true of a broken generator.
	if narrow["Swift.Int"] != "lowered" {
		t.Fatalf("the receiver path refused Swift.Int (%q); this generator is not working and no answer below means anything",
			narrow["Swift.Int"])
	}

	// The wide path is the one that consults the declaration table. If it
	// answers a declared struct and an undeclared class identically, it
	// examined neither and its reason is a label rather than a cause.
	if wide["Foundation.CocoaError"] == wide[nsErrorSpelling] {
		t.Errorf("the wider parameter path gives a declared struct and %s the same answer %q; "+
			"the refusal is not derived from anything about the type",
			nsErrorSpelling, wide[nsErrorSpelling])
	}
	// It is sensitive to declaredness and to nothing finer. Modulo the
	// interpolated name, NSError draws the same fall-through as a spelling
	// of a type that does not exist: the path has no NSError-specific
	// finding, it simply never saw a declaration. That is a true answer and
	// not a false default -- the 576-row failure was a reason naming a
	// mechanism that refused nothing -- but it names no mechanism, so it
	// cannot be cited as a cause beyond "undeclared".
	if wide[nsErrorSpelling] != wide["Foundation.NoSuchTypeZZ"] {
		t.Errorf("%s draws %q and a spelling of nothing draws %q; the path has gained a finding "+
			"specific to NSError and the verdict must be re-read",
			nsErrorSpelling, wide[nsErrorSpelling], wide["Foundation.NoSuchTypeZZ"])
	}
	// The receiver path is a closed table of scalar spellings:
	// receiverParamType consults no declaration at all. It refuses
	// Foundation.URL -- a type this tree builds a receiver for and can
	// construct -- with the same answer it gives NSError. This is why
	// producing an NSError would not be enough: the parameter needs a
	// nominal lowering on the receiver path before it needs a value.
	if narrow["Foundation.URL"] != narrow[nsErrorSpelling] {
		t.Errorf("the receiver parameter path answers Foundation.URL %q and %s %q; "+
			"they were the same answer when the 21 rows were sized",
			narrow["Foundation.URL"], nsErrorSpelling, narrow[nsErrorSpelling])
	}

	if narrow["Foundation.URL"] == "lowered" {
		t.Errorf("the receiver parameter path now lowers Foundation.URL; it admitted only scalars and String "+
			"when the 21 %s rows were sized, and they must be re-derived", nsErrorSpelling)
	}
}
