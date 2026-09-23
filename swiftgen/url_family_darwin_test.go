//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// urlFamilyRecord is the committed denominator for Foundation.URL.
//
// The campaign sized its levers against the whole SDK for weeks. That is the
// wrong denominator for the question the project is actually asking, which is
// how much of Foundation.URL's own API surface swiftgo can express. This
// record is that denominator, re-derived on every run and compared here, so
// a lever aimed at URL can be sized against URL.
type urlFamilyRecord struct {
	SDK string `json:"sdk"`

	// Total, Accepted and Refused count every declaration the selection
	// predicate admits, conformance boilerplate included.
	Total    int `json:"total"`
	Accepted int `json:"accepted"`
	Refused  int `json:"refused"`

	// Boilerplate counts the rows the exclusion below removes, and RealAPI
	// the rows that remain. RealAPIAccepted over RealAPI is the number to
	// quote: it is the share of URL's own API that binds.
	Boilerplate     int `json:"boilerplate"`
	RealAPI         int `json:"real_api"`
	RealAPIAccepted int `json:"real_api_accepted"`

	// BoilerplateByEntry is the exclusion decomposed by the entry that
	// matched. A single total hides an entry that has gone dead behind the
	// entries that still match, so each entry's own count is pinned.
	BoilerplateByEntry map[string]int `json:"boilerplate_by_entry"`

	// AcceptedIdentities pins the acceptance by identity rather than by a
	// count, so a row swapped for another row is a failure and not a tie.
	AcceptedIdentities []string `json:"accepted_identities"`

	// ExtensionShape is the extension-shape refusal group: each row's
	// identity mapped to the reason it still carries when the shape clause
	// is lifted. A row whose value is "" binds once the clause is lifted
	// and is the only kind of row the group is actually worth.
	ExtensionShape map[string]string `json:"extension_shape"`
}

// urlFamilyDecl is the selection predicate, stated once and used everywhere.
//
// A declaration is in the URL family when its parent type is URL or nested in
// URL, or when its identity names URL or a type nested in URL as the type it
// is written on -- which is what an extension member has instead of a parent.
func urlFamilyDecl(d *swiftinterface.Decl) bool {
	parent := strings.TrimPrefix(d.ParentType, "Foundation.")
	if parent == "URL" || strings.HasPrefix(parent, "URL.") {
		return true
	}
	id := declIdentity(d)
	return strings.HasPrefix(id, "Foundation.URL.") || strings.HasPrefix(id, "Foundation.ext:URL.")
}

// The two exclusion entries that are not bare names. An initializer has no
// name to match, so each is recognised by its identity.
const (
	boilerplateDecoderInit       = "init(from: any Swift.Decoder)"
	boilerplateFileReferenceInit = "init(fileReferenceLiteralResourceName: Swift.String)"
)

// boilerplateObjCBridging is the entry for the whole underscore-prefixed
// class rather than one entry per name. Foundation writes
// _bridgeToObjectiveC, _forceBridgeFromObjectiveC,
// _conditionallyBridgeFromObjectiveC, _unconditionallyBridgeFromObjectiveC,
// _toCustomAnyHashable, _getObjectiveCType and _nsError onto its bridged
// value types and adds more over time; enumerating them would put the
// per-entry guard below in the position of failing every time the SDK grows
// a hook URL happens not to have.
const boilerplateObjCBridging = "objc-bridging"

// urlFamilyBoilerplateEntries is every entry of the exclusion, listed once so
// that the matcher below and the per-entry guard in the test cannot drift
// apart. The bare names are the spelling the parser records -- "hash", not
// "hash(into:)"; a name-matching predicate written in the source spelling
// matches nothing.
var urlFamilyBoilerplateEntries = []string{
	"==", "hash", "hashValue", "encode", "description", "debugDescription",
	"customPlaygroundQuickLook",
	boilerplateObjCBridging,
	boilerplateDecoderInit,
	boilerplateFileReferenceInit,
}

// urlFamilyBoilerplateEntry reports which exclusion entry a row matches, and
// "" for a row that is URL's own API.
//
// A row matches because no Go caller would ever call it. Two kinds qualify.
// A row can be there because URL conforms to a standard-library protocol
// rather than because URL has that API: Equatable, Hashable and Codable say
// the same thing on every type that conforms, description and
// debugDescription are CustomStringConvertible's, customPlaygroundQuickLook
// is the playground protocol's, and init(fileReferenceLiteralResourceName:)
// is the witness the compiler calls for a #fileReference literal. Or a row
// can be an ObjC bridging hook, which the runtime calls and nothing else
// does. They are excluded from the real-API denominator and counted
// separately, never silently dropped.
//
// It reports the entry rather than a bool so that the test can require every
// entry to match at least one row. An exclusion is a list of independent
// patterns, and one of them going dead leaves the others matching and the
// denominator quietly inflated -- which is how this slice was first reported
// as 84 of 185 rather than 82 of 169. An aggregate "did anything match"
// check does not see that; only a per-entry one does.
func urlFamilyBoilerplateEntry(d *swiftinterface.Decl) string {
	if strings.HasPrefix(d.Name, "_") {
		return boilerplateObjCBridging
	}
	switch d.Name {
	case "==", "hash", "hashValue", "encode", "description", "debugDescription",
		"customPlaygroundQuickLook":
		return d.Name
	}
	if d.Kind == swiftinterface.KindInit {
		switch id := declIdentity(d); {
		case strings.Contains(id, "from: any Swift.Decoder"):
			return boilerplateDecoderInit
		case strings.Contains(id, "fileReferenceLiteralResourceName:"):
			return boilerplateFileReferenceInit
		}
	}
	return ""
}

// foundationInterface is the pinned arm64e Foundation interface of this host.
func foundationInterface(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		fixture.SkipOrFail(t, "xcrun --show-sdk-path: %v", err)
	}
	return strings.TrimSpace(string(out)) + "/System/Library/Frameworks/Foundation.framework/" +
		"Versions/C/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface"
}

func foundationSDKVersion() string {
	out, _ := exec.Command("xcrun", "--show-sdk-version").Output()
	return strings.TrimSpace(string(out))
}

// extensionShapeClauses are the three resolution clauses that make up the
// extension-shape refusal group for the URL family.
//
// They are matched on [swiftinterface.Decl.ExtensionResolutionWhy], which is
// the field the resolver writes, not on the composed refusal sentence. A
// predicate keyed to a refusal string breaks silently the next time someone
// rewords one, and several already have been.
// dlsymHandle matches the library handle a failed probe prints. The handle
// is a runtime address that nothing holds fixed across boots or hosts, so a
// pinned reason carrying it would pin one machine's address space.
var dlsymHandle = regexp.MustCompile(`dlsym\(0x[0-9a-f]+,`)

var extensionShapeClauses = map[string]bool{
	"nested extension":                         true,
	"extension has conformance":                true,
	"extension target is missing or ambiguous": true,
}

// TestURLFamilyCensus pins how much of Foundation.URL swiftgo expresses, and
// decomposes the largest refusal group in that population.
//
// The second half is the part with teeth. The extension-shape group looks
// like 40 rows of one mechanism, and the sentence those rows carry says so.
// It is not one mechanism: this test lifts the clause on exactly those rows
// and re-runs the generator, and records what each row then says. Nearly all
// of them name a second blocker that the extension shape was standing in
// front of -- receiver construction for URL.FormatStyle and URL.ParseStrategy,
// nominal and variadic parameter lowering, NSURL bridging. Sizing the group
// at 40 rows is sizing those blockers under someone else's name.
func TestURLFamilyCensus(t *testing.T) {
	iface := foundationInterface(t)
	g, ok := blockerGenerator(iface, "Foundation")
	if !ok {
		fixture.SkipOrFail(t, "building the Foundation generator")
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generating Foundation: %v", err)
	}

	got := urlFamilyRecord{
		SDK:                foundationSDKVersion(),
		ExtensionShape:     map[string]string{},
		BoilerplateByEntry: map[string]int{},
	}
	for _, a := range res.Accepted {
		d := &g.Decls[a.Index]
		if !urlFamilyDecl(d) {
			continue
		}
		got.Total++
		got.Accepted++
		got.AcceptedIdentities = append(got.AcceptedIdentities, declIdentity(d))
		if entry := urlFamilyBoilerplateEntry(d); entry != "" {
			got.Boilerplate++
			got.BoilerplateByEntry[entry]++
			continue
		}
		got.RealAPI++
		got.RealAPIAccepted++
	}
	for _, r := range res.Refused {
		d := &g.Decls[r.Index]
		if !urlFamilyDecl(d) {
			continue
		}
		got.Total++
		got.Refused++
		if entry := urlFamilyBoilerplateEntry(d); entry != "" {
			got.Boilerplate++
			got.BoilerplateByEntry[entry]++
			continue
		}
		got.RealAPI++
	}
	sort.Strings(got.AcceptedIdentities)

	// A walk that selected nothing satisfies every comparison below for
	// free, so an empty population is a failure and not a pass.
	t.Logf("URL family: %d declarations, %d accepted, %d refused", got.Total, got.Accepted, got.Refused)
	t.Logf("URL family real API (conformance boilerplate excluded): %d of %d accepted",
		got.RealAPIAccepted, got.RealAPI)
	if got.Total == 0 || got.RealAPI == 0 {
		t.Fatalf("empty population: %d declarations, %d real-API rows", got.Total, got.RealAPI)
	}
	// Per entry, not in aggregate. The failure this exists to catch is one
	// entry going dead while the rest keep matching: the total stays
	// plausible, the denominator silently gains that entry's rows, and a
	// "did the exclusion match anything" check passes. Naming the dead
	// entry is the whole point of the guard.
	for _, entry := range urlFamilyBoilerplateEntries {
		if got.BoilerplateByEntry[entry] == 0 {
			t.Errorf("boilerplate exclusion entry %q matched no row; "+
				"it is spelled wrong or its rows are gone, and the real-API denominator is inflated by however many it should have matched", entry)
		}
	}
	if t.Failed() {
		t.Fatalf("boilerplate exclusion is not intact; %d of %d entries matched",
			len(got.BoilerplateByEntry), len(urlFamilyBoilerplateEntries))
	}

	// The counterfactual. Same parse, the shape clause lifted on exactly
	// the URL-family rows that carry it, everything downstream untouched.
	cf, ok := blockerGenerator(iface, "Foundation")
	if !ok {
		t.Fatal("building the counterfactual generator")
	}
	lifted := 0
	for i := range cf.Decls {
		d := &cf.Decls[i]
		if d.Scope != swiftinterface.ScopeExtension || d.ExtensionResolved ||
			!urlFamilyDecl(d) || !extensionShapeClauses[d.ExtensionResolutionWhy] {
			continue
		}
		d.ExtensionResolved = true
		d.ExtensionResolutionWhy = ""
		d.ExtensionNominalKind = swiftinterface.KindStruct
		d.Verdict = ""
		d.Reason = ""
		swiftinterface.Classify(d, 0)
		got.ExtensionShape[declIdentity(d)] = ""
		lifted++
	}
	t.Logf("extension-shape group: %d declarations", lifted)
	if lifted == 0 {
		t.Fatal("empty extension-shape population: the clause selection measured nothing")
	}
	cres, err := cf.Generate()
	if err != nil {
		t.Fatalf("generating the counterfactual: %v", err)
	}
	for _, r := range cres.Refused {
		id := declIdentity(&cf.Decls[r.Index])
		if _, ok := got.ExtensionShape[id]; ok {
			got.ExtensionShape[id] = dlsymHandle.ReplaceAllString(r.Reason, "dlsym(HANDLE,")
		}
	}
	binds := 0
	for _, why := range got.ExtensionShape {
		if why == "" {
			binds++
		}
	}
	t.Logf("extension-shape group: %d of %d rows bind once the clause is lifted", binds, lifted)
	if binds == lifted {
		t.Fatal("every row bound: the counterfactual is not reaching the downstream gates")
	}

	path := filepath.Join("testdata", "url-family.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var want urlFamilyRecord
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	if want.SDK != got.SDK {
		t.Fatalf("%s records SDK %s, this host has %s; re-pin before reading the counts", path, want.SDK, got.SDK)
	}
	if diff := urlFamilyDiff(want, got); diff != "" {
		encoded, _ := json.MarshalIndent(got, "", "\t")
		t.Fatalf("%s is stale:\n%s\nre-derive it -- do not merge -- with:\n%s", path, diff, encoded)
	}
}

// urlFamilyDiff reports every way the derived record differs from the pinned
// one. It reports all of them: a diff that stops at the first disagreement
// hides the rest behind one line, and this record has five independent parts.
func urlFamilyDiff(want, got urlFamilyRecord) string {
	var b strings.Builder
	num := func(name string, w, g int) {
		if w != g {
			fmt.Fprintf(&b, "%s: pinned %d, derived %d\n", name, w, g)
		}
	}
	num("total", want.Total, got.Total)
	num("accepted", want.Accepted, got.Accepted)
	num("refused", want.Refused, got.Refused)
	num("boilerplate", want.Boilerplate, got.Boilerplate)
	for _, entry := range urlFamilyBoilerplateEntries {
		num("boilerplate["+entry+"]", want.BoilerplateByEntry[entry], got.BoilerplateByEntry[entry])
	}
	num("real_api", want.RealAPI, got.RealAPI)
	num("real_api_accepted", want.RealAPIAccepted, got.RealAPIAccepted)
	wantIDs := map[string]bool{}
	for _, id := range want.AcceptedIdentities {
		wantIDs[id] = true
	}
	for _, id := range got.AcceptedIdentities {
		if !wantIDs[id] {
			fmt.Fprintf(&b, "accepted, not pinned: %s\n", id)
		}
		delete(wantIDs, id)
	}
	for id := range wantIDs {
		fmt.Fprintf(&b, "pinned as accepted, now refused: %s\n", id)
	}
	for id, why := range got.ExtensionShape {
		w, ok := want.ExtensionShape[id]
		switch {
		case !ok:
			fmt.Fprintf(&b, "extension-shape row not pinned: %s\n", id)
		case w != why:
			fmt.Fprintf(&b, "extension-shape row %s: pinned %q, derived %q\n", id, w, why)
		}
	}
	for id := range want.ExtensionShape {
		if _, ok := got.ExtensionShape[id]; !ok {
			fmt.Fprintf(&b, "pinned extension-shape row is gone: %s\n", id)
		}
	}
	return b.String()
}
