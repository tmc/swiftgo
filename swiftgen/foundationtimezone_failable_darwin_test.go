//go:build darwin

package swiftgen

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// The two hand-written semantic gates carried beside the generated packages.
// Each is a table of rows measured on this host with swiftc, and each asserts
// its own population size before it reports work, so a gate that stopped
// executing rows cannot report the count it claims.
//
//go:embed testdata/v1timezone_failable/zz_timezone_identifier_test.go
var timeZoneIdentifierGate []byte

//go:embed testdata/v1timezone_failable/zz_timezone_secondsfromgmt_test.go
var timeZoneSecondsGate []byte

// A timeZoneFailableAdmission is one Foundation.TimeZone failable initializer
// this package admits, and everything the admission has to produce.
//
// Both were reported as already satisfying [Generator.failableInitializerAdmitted]
// as it is written, and both do: TimeZone is a non-frozen, non-generic struct,
// neither initializer is generic, throwing or async, and each takes exactly one
// parameter of a type [valueChainParamType] answers for, annotated as that
// type's words require -- __shared for the String, bare for the Int. Nothing in
// the gate had to change to admit them. What each needed was the thing the
// refusal clause in swiftinterface.Classify names: a measurement of ITS
// parameter list, against Swift, on rows where the answer is known.
type timeZoneFailableAdmission struct {
	// identity is the spelling -failableinits takes.
	identity string
	// labels is the initializer signature the receiver selects.
	labels []string
	// symbol is the mangled name the admission must produce. An admission
	// that resolved the sibling initializer instead would mangle a
	// different name, so this is the admission stated as a symbol.
	symbol string
	// param is the lowering the plan must give the single argument.
	param string
	// gate is the hand-written semantic gate carried beside the package,
	// and gateTests are the tests it declares. Every one of them is run:
	// a test carried into the package and never named is a file that
	// compiles and asserts nothing.
	gate      []byte
	gateTests []string
	// rows are the differential's argument rows, in one of the two forms
	// VerifySamples takes. Exactly one is set.
	stringRows [][]string
	intRows    [][]int
	// none and some are how many of those rows Swift answers .none and
	// .some for, measured with swiftc. Their sum is len(rows), and the
	// split is what the case is worth: a table of .none rows alone is
	// passed by a binding that answers nil unconditionally.
	none, some int
}

// timeZoneFailableAdmissions is the population this file measures.
//
// A String parameter and an Int parameter are two lowerings, not one. The
// String is two words -- a count-and-flags word and an object word -- and is
// printed __shared, so the callee borrows it and the caller releases after the
// call. The Int is one integer word with no ownership at all. Every failable
// initializer bound before this one took a String, a Bool or an Optional of
// the receiver's own type; secondsFromGMT is the first with a bare integer
// word, which is exactly the per-identity argument measurement the refusal
// clause says each row is waiting on.
var timeZoneFailableAdmissions = []timeZoneFailableAdmission{
	{
		identity:  "Foundation.TimeZone.init?(identifier: Swift.String)",
		labels:    []string{"identifier"},
		symbol:    "$s10Foundation8TimeZoneV10identifierACSgSSh_tcfC",
		param:     "string",
		gate:      timeZoneIdentifierGate,
		gateTests: []string{"TestTimeZoneFailableIdentifier"},
		stringRows: [][]string{
			{""}, {"america/new_york"}, {"Not/AZone"}, {"Z"},
			{"UTC"}, {"GMT"}, {"America/New_York"}, {"GMT+0100"}, {"US/Pacific"},
		},
		none: 4,
		some: 5,
	},
	{
		identity:  "Foundation.TimeZone.init?(secondsFromGMT: Swift.Int)",
		labels:    []string{"secondsFromGMT"},
		symbol:    "$s10Foundation8TimeZoneV14secondsFromGMTACSgSi_tcfC",
		param:     "int",
		gate:      timeZoneSecondsGate,
		gateTests: []string{"TestTimeZoneFailableSecondsFromGMT"},
		intRows:   [][]int{{0}, {1}, {3600}, {-3600}, {50400}, {86399}, {86400}, {100000}, {-100000}},
		none:      4,
		some:      5,
	},
}

// foundationTimeZoneDecls returns the Foundation declarations the TimeZone
// receiver is built from: the struct, the one admitted initializer, and the
// identifier property the differential reads back.
//
// Only the initializer under test is kept. TimeZone prints three failable
// initializers of the same arity, and a package carrying all three could pass
// on a shape that was already measured.
func foundationTimeZoneDecls(t *testing.T, all []swiftinterface.Decl, identity string) []swiftinterface.Decl {
	t.Helper()
	var decls []swiftinterface.Decl
	sawInit := false
	for i := range all {
		d := &all[i]
		if d.Name == "TimeZone" && d.Kind == swiftinterface.KindStruct {
			decls = append(decls, *d)
			continue
		}
		if d.ParentType != "TimeZone" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && declIdentity(d) == identity:
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && d.Name == "identifier":
			decls = append(decls, *d)
		}
	}
	if !sawInit {
		t.Fatalf("Foundation declares no %s", identity)
	}
	return decls
}

// generateTimeZoneFailablePackage generates the receiver for one admission and
// returns the result and the package files, the semantic gate included.
//
// It asserts the PLAN before anything runs. A differential that passes says the
// two sides agree; it does not say which symbol was called or where the
// argument was placed, and those are the two things an admission decides.
func generateTimeZoneFailablePackage(t *testing.T, a timeZoneFailableAdmission) (*Result, map[string][]byte) {
	t.Helper()
	path := foundationInterfacePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))

	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	all := parsed.Decls
	for i := range all {
		all[i].Module = "Foundation"
		swiftinterface.Classify(&all[i], 0)
	}

	g := &Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                foundationTimeZoneDecls(t, all, a.identity),
		Probe:                resolveAll,
		ConformingReceivers:  []string{"TimeZone"},
		ReceiverInitializers: map[string][]string{"TimeZone": a.labels},
		FailableInitializers: []string{a.identity},
		VerifySamples: &VerifySamples{
			Module: "Foundation",
			Bindings: []BindingSample{{
				Identity:   a.identity,
				Source:     "rows measured on this host with swiftc against the live Foundation; see testdata/v1timezone_failable",
				Rows:       a.intRows,
				StringRows: a.stringRows,
			}},
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate %s: %v", a.identity, err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "TimeZone" {
		t.Fatalf("generated %d receivers, want exactly TimeZone", len(res.Receivers))
	}
	r := res.Receivers[0]
	if r.Initializer != a.symbol {
		t.Fatalf("initializer symbol %s, want %s: the admission resolved a different declaration than it named", r.Initializer, a.symbol)
	}
	if len(r.InitParams) != 1 || r.InitParams[0] != a.param {
		t.Fatalf("initializer parameters %v, want one %s", r.InitParams, a.param)
	}
	if len(r.Initializers) != 1 || !r.Initializers[0].Failable {
		t.Fatalf("receiver initializers %#v, want exactly one failable initializer", r.Initializers)
	}
	// The Optional return travels in memory: the caller allocates an
	// Optional<TimeZone> and passes its address, and the plan says so by
	// carrying an indirect result and no direct one.
	plan := r.Initializers[0].Plan
	if !plan.IndirectResult {
		t.Fatalf("plan for %s has no indirect result, so the Optional is being read out of a register", a.identity)
	}
	if len(plan.Args) != 1 {
		t.Fatalf("plan for %s has %d arguments, want 1", a.identity, len(plan.Args))
	}
	if plan.Args[0].Reg != 0 || plan.Args[0].Stack != -1 {
		t.Fatalf("argument placed at reg=%d stack=%d, want reg=0 on no stack slot", plan.Args[0].Reg, plan.Args[0].Stack)
	}
	// A String is two integer words, an Int is one. This is where the two
	// admissions differ, and it is the whole of what "each parameter list
	// needs its own measured lowering" means here.
	//
	// Count is the number of registers the argument spends and is left zero
	// for the one-register case, so it is read as words rather than
	// compared raw: a zero Count and a Count of one are the same placement,
	// and an assertion that could not tell them apart from a two-word
	// String would not be measuring the difference this test is about.
	words := plan.Args[0].Count
	if words == 0 {
		words = 1
	}
	wantWords := 1
	if a.param == "string" {
		wantWords = 2
	}
	if plan.Args[0].Kind != swiftcall.KindInt || words != wantWords {
		t.Fatalf("argument lowered as kind=%v words=%d, want KindInt over %d word(s)", plan.Args[0].Kind, words, wantWords)
	}

	files := make(map[string][]byte, len(res.Files)+1)
	for name, content := range res.Files {
		files[name] = content
	}
	files["zz_timezone_failable_test.go"] = a.gate

	// The differential must carry one case per row, and it must carry the
	// rows in both directions. swiftgen.Verify fatals on an empty case
	// list, but a case list built only from arguments Swift accepts would
	// pass while measuring nothing about the .none half, and one built only
	// from arguments it rejects would pass while measuring nothing about
	// the .some half.
	gen := string(files["foundation.gen_test.go"])
	if gen == "" {
		t.Fatalf("generated package for %s has no differential file", a.identity)
	}
	if got := strings.Count(gen, `{Name: "TimeZone.identifier"`); got != a.none+a.some {
		t.Fatalf("differential carries %d cases, want %d: the rows this test claims are not the rows it generated", got, a.none+a.some)
	}
	return res, files
}

// runTimeZoneFailableChild runs one named test in a generated package and
// reports whether it ran and passed.
//
// It requires BOTH the RUN line and the PASS line, and refuses "no tests to
// run": `go test -run` exits 0 when its filter matches nothing, so exit status
// alone would report a renamed or deleted test as a pass. The generated
// TestMain also SKIPs every test when the image does not open, which is a
// second way for a zero exit status to mean nothing ran.
func runTimeZoneFailableChild(t *testing.T, dir, name string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^"+name+"$", "-timeout=300s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	text := string(out)
	switch {
	case strings.Contains(text, "no tests to run"):
		t.Errorf("%s in %s: the -run filter matched nothing, so the exit status reports an empty population", name, dir)
	case !strings.Contains(text, "=== RUN   "+name):
		t.Errorf("%s in %s never ran", name, dir)
	case strings.Contains(text, "--- SKIP: "+name):
		t.Errorf("%s in %s skipped, and a skip is not a pass", name, dir)
	case err != nil:
		return false, text
	case !strings.Contains(text, "--- PASS: "+name):
		t.Errorf("%s in %s exited 0 without reporting PASS", name, dir)
	default:
		return true, text
	}
	return false, text
}

// TestV1FoundationTimeZoneFailableAdmissions admits two new failable
// initializer identities and measures each against the Swift compiler.
//
// It is the green path the tagged teeth in
// foundationtimezone_failable_teeth_darwin_test.go are read against. A
// mutation tooth reports that a planted fault was caught; it cannot report
// that the unmutated binding still runs, and a binding that has stopped
// executing catches every mutant for the wrong reason.
//
// It applies no mutation. For each admission it runs two children: the
// generated differential, which compares the Go binding against the same
// declaration compiled into a separate Swift process over the generated row
// schedule, and the hand-written semantic gate, which pins the exact answer
// Swift gave on this host for every row including the ones where that answer
// is .none.
func TestV1FoundationTimeZoneFailableAdmissions(t *testing.T) {
	rows, none, some, differentials, gates := 0, 0, 0, 0, 0
	for _, a := range timeZoneFailableAdmissions {
		t.Run(a.param, func(t *testing.T) {
			_, files := generateTimeZoneFailablePackage(t, a)
			dir := writeTempPackage(t, files)
			if ok, text := runTimeZoneFailableChild(t, dir, "TestDifferential"); !ok {
				t.Fatalf("the differential for %s does not pass:\n%s", a.identity, text)
			}
			differentials++
			for _, name := range a.gateTests {
				ok, text := runTimeZoneFailableChild(t, dir, name)
				if !ok {
					t.Fatalf("the semantic gate %s for %s does not pass:\n%s", name, a.identity, text)
				}
				// The gate's own sentinel, which it prints
				// only after asserting the population it ran.
				// A skip, a non-match or a build failure
				// cannot produce it.
				if !strings.Contains(text, " work: ") {
					t.Fatalf("%s reported no work line, so what it ran is unknown:\n%s", name, text)
				}
				gates++
			}
			rows += a.none + a.some
			none += a.none
			some += a.some
		})
	}
	wantGates := 0
	for _, a := range timeZoneFailableAdmissions {
		wantGates += len(a.gateTests)
	}
	if differentials != len(timeZoneFailableAdmissions) || gates != wantGates {
		t.Fatalf("ran %d differentials and %d semantic gates over %d admissions, want %d and %d",
			differentials, gates, len(timeZoneFailableAdmissions), len(timeZoneFailableAdmissions), wantGates)
	}
	t.Logf("timezone failable admissions: identities=%d rows=%d none=%d some=%d differentials=%d gates=%d",
		len(timeZoneFailableAdmissions), rows, none, some, differentials, gates)
}
