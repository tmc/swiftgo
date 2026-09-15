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
