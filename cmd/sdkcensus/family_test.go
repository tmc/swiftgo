package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// urlFamilyPin is the committed denominator TestURLFamilyCensus maintains in
// package swiftgen. This package reaches the same population by a different
// route -- the SDK walk rather than the generator's own -- so holding the two
// equal is a real cross-check and not a restatement.
const urlFamilyPin = "../../swiftgen/testdata/url-family.json"

type urlFamilyRecord struct {
	Total             int            `json:"total"`
	Accepted          int            `json:"accepted"`
	Refused           int            `json:"refused"`
	Boilerplate       int            `json:"boilerplate"`
	RealAPI           int            `json:"real_api"`
	RealAPIAccepted   int            `json:"real_api_accepted"`
	BoilerplateByName map[string]int `json:"boilerplate_by_entry"`
	AcceptedIdentity  []string       `json:"accepted_identities"`
}

func readURLFamilyPin(t *testing.T) urlFamilyRecord {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(urlFamilyPin))
	if err != nil {
		t.Fatalf("read %s: %v", urlFamilyPin, err)
	}
	var rec urlFamilyRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("parse %s: %v", urlFamilyPin, err)
	}
	return rec
}

// TestURLFamilyMatchesTheCommittedCensus replays the pinned accepted
// identities through this package's predicates and requires the derived
// totals to be the pinned ones.
//
// It is offline on purpose. The walk that produces the family report needs an
// SDK and minutes; the predicates it applies do not, and a predicate is what
// drifts. The one thing this cannot see is a declaration the pin does not
// list, which is why the arithmetic below is checked against the pin's own
// totals rather than against the length of the identity list.
func TestURLFamilyMatchesTheCommittedCensus(t *testing.T) {
	rec := readURLFamilyPin(t)

	if got, want := rec.Total-rec.Boilerplate, rec.RealAPI; got != want {
		t.Errorf("pin is not self-consistent: total-boilerplate = %d, real_api = %d", got, want)
	}
	if got, want := rec.Total-rec.Accepted, rec.Refused; got != want {
		t.Errorf("pin is not self-consistent: total-accepted = %d, refused = %d", got, want)
	}
	sum := 0
	for _, n := range rec.BoilerplateByName {
		sum += n
	}
	if sum != rec.Boilerplate {
		t.Errorf("boilerplate_by_entry sums to %d, boilerplate = %d", sum, rec.Boilerplate)
	}

	// Every pinned accepted identity must be selected by this package's
	// member predicate. A predicate that narrowed would silently shrink the
	// family and flatter every rate derived from it.
	//
	// Only membership is replayed here. The boilerplate split needs the
	// declaration's base name, and a name cannot be recovered from an
	// identity: the grammar puts dots inside type spellings, so
	// Foundation.URL.==:lhs=Foundation.URL#false:rhs=... ends in a type,
	// not in a name. Reconstructing it got 11 of the 14 boilerplate rows
	// and missed both == overloads and hash(into:). Anything that needs the
	// name is held by the live walk, which reads it from the parsed
	// declaration, and by TestURLFamilyCensus in package swiftgen.
	if len(rec.AcceptedIdentity) != rec.Accepted {
		t.Fatalf("pin lists %d accepted identities, accepted = %d", len(rec.AcceptedIdentity), rec.Accepted)
	}
	for _, id := range rec.AcceptedIdentity {
		if !urlFamily.Member("", id) {
			t.Errorf("member predicate rejects a pinned accepted identity: %s", id)
		}
	}
}

// TestURLFamilyExcludesTheOtherURLTypes holds the trailing dot in the
// identity prefixes. Without it the family also selects URLSession,
// URLRequest, URLComponents and URLError: 597 declarations rather than 220.
func TestURLFamilyExcludesTheOtherURLTypes(t *testing.T) {
	for _, id := range []string{
		"Foundation.URLSession.shared.getter",
		"Foundation.URLRequest.httpMethod.getter",
		"Foundation.URLComponents.string.getter",
		"Foundation.ext:URLError.Code.hashValue.getter",
	} {
		if urlFamily.Member("", id) {
			t.Errorf("member predicate selects %s, which is not in the URL family", id)
		}
	}
	for _, id := range []string{
		"Foundation.URL.absoluteString.getter",
		"Foundation.ext:URL.FormatStyle.host.getter",
	} {
		if !urlFamily.Member("", id) {
			t.Errorf("member predicate rejects %s, which is in the URL family", id)
		}
	}
	if !urlFamily.Member("Foundation.URL.FormatStyle", "anything") {
		t.Error("member predicate ignores a nested parent type")
	}
}

// TestURLFamilyUnknownNameIsRejected holds the flag's validation: an
// unrecognised family must be an error, not an empty section that reads as a
// family with nothing in it.
func TestURLFamilyUnknownNameIsRejected(t *testing.T) {
	if _, ok := families["Url"]; ok {
		t.Error("family lookup is case-insensitive; the flag would accept a name the report cannot render")
	}
	if _, ok := families["URL"]; !ok {
		t.Fatal("URL is not a registered family")
	}
}

// TestAPIClassNamesTheBridgingHooks holds the rule that made the refusal
// histogram readable. "member of extension Foundation.URL; extension has
// conformance" is 8 refused declarations and none is callable API: four ObjC
// bridging hooks, customPlaygroundQuickLook, encode, init(from:) and the
// file-reference literal witness. A reader ranking levers off the unsplit
// count sizes that group at 8 and gets zero.
func TestAPIClassNamesTheBridgingHooks(t *testing.T) {
	tests := []struct {
		name     string
		identity string
		kind     swiftinterface.DeclKind
		want     string
	}{
		{"_bridgeToObjectiveC", "Foundation.ext:URL._bridgeToObjectiveC->Foundation.NSURL", swiftinterface.KindFunc, "objc-bridging"},
		{"_nsError", "Foundation.ext:URL._nsError", swiftinterface.KindVar, "objc-bridging"},
		{"customPlaygroundQuickLook", "Foundation.ext:URL.customPlaygroundQuickLook", swiftinterface.KindVar, "playground"},
		{"encode", "Foundation.ext:URL.encode:to=any Swift.Encoder#false", swiftinterface.KindFunc, "protocol-witness"},
		{"", "Foundation.ext:URL.init(from: any Swift.Decoder)", swiftinterface.KindInit, "protocol-witness"},
		{"", "Foundation.ext:URL.init(fileReferenceLiteralResourceName: Swift.String)", swiftinterface.KindInit, "protocol-witness"},
		{"appending", "Foundation.ext:URL.appending:path=S#false->Foundation.URL", swiftinterface.KindFunc, ""},
		{"", "Foundation.URL.init?(string: Swift.String)", swiftinterface.KindInit, ""},
		{"absoluteString", "Foundation.URL.absoluteString", swiftinterface.KindVar, ""},
	}
	for _, tt := range tests {
		if got := apiClass(tt.name, tt.identity, tt.kind); got != tt.want {
			t.Errorf("apiClass(%q, %q) = %q, want %q", tt.name, tt.identity, got, tt.want)
		}
	}
}
