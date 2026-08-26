//go:build darwin

// The F1 running consumer, and the four mutation teeth the milestone names.
//
// F1's record (docs/specs/f1-closure-admission-2026-08-25.md) publishes an
// ADMISSION: the planner accepts 3 of the 18 declarations F0 froze for the
// CryptoKit scenario CK-F0-1. Section 4.1 of that record says flatly that
// admission does not imply callability, and section 4.3 says the milestone's
// four mutation teeth are not run because, with no running consumer, there is
// nothing for them to bite.
//
// This file supplies the missing join and the teeth.
//
// WHAT IS JOINED. The three accepted declarations are
//
//	CryptoKit.SHA256.init()
//	CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false
//	CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest
//
// and this package already CALLS three CryptoKit entry points to compute a
// SHA-256 digest from Go (K2). Nobody had asserted that those are the same
// three. The join is made on the MANGLED SYMBOL, which is the only thing both
// sides independently produce: the planner mangles a symbol for each accepted
// declaration, and the running chain resolves a symbol in the live framework
// image and jumps to it. Joining on a name either side could have copied from
// the other would prove nothing.
//
// WHAT IT DOES NOT CLAIM. Only the SHA256 sub-path of CK-F0-1 runs. The
// scenario's oracle is HMAC-SHA256, every HMAC declaration in the closure is
// still refused, and this file does not change that. It converts F1's "no
// running consumer for either scenario" into "a running consumer for the three
// accepted CryptoKit declarations, and none for the other fifteen or for
// CoreML". That is a narrower statement than the milestone wants and it is
// stated as such.
//
// PLANTED-POSITIVE DISCIPLINE. [TestF1ConsumerPlantedPositives] runs in the
// same invocation: an enumerator decoy drawn from the LIVE parse must be found,
// and a planted symbol violation must make the checker go RED. A gate whose
// accepted population could be empty passes by finding nothing, which is this
// project's dominant failure mode, so f1ConsumerCheck refuses an empty
// population outright.
package cryptokit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftinterface"
)

// The frozen inputs, read back from disk. Neither is written by this file.
const (
	f1ManifestPath  = "../../swiftgen/testdata/f0/f0-selection.json"
	f1AdmissionPath = "../../swiftgen/testdata/f1/f1-closure-admission.json"
	f1ScenarioID    = "CK-F0-1"
	f1Config        = "binding"
)

// Only the fields this file reads are declared. A partial decode is deliberate:
// the F0 and F1 schemas belong to the swiftgen gates, and re-declaring them
// whole here would create a second copy to drift.

type f1Decl struct {
	Index    int    `json:"index"`
	Identity string `json:"identity"`
}

type f1Scenario struct {
	ID                string   `json:"id"`
	Module            string   `json:"module"`
	InterfaceRelative string   `json:"interface_relative"`
	Closure           []f1Decl `json:"closure"`
}

type f1Manifest struct {
	SDK struct {
		Path  string `json:"path"`
		Build string `json:"build"`
	} `json:"sdk"`
	Scenarios []f1Scenario `json:"scenarios"`
}

type f1AdmissionRow struct {
	Identity string `json:"identity"`
	Status   string `json:"status"`
}

type f1AdmissionRecord struct {
	ScenarioID string           `json:"scenario_id"`
	Config     string           `json:"config"`
	Accepted   int              `json:"closure_accepted"`
	Rows       []f1AdmissionRow `json:"rows"`
}

type f1AdmissionFile struct {
	Records []f1AdmissionRecord `json:"records"`
}

func readF1Manifest(t *testing.T) f1Manifest {
	t.Helper()
	data, err := os.ReadFile(f1ManifestPath)
	if err != nil {
		t.Fatalf("read F0 selection manifest: %v", err)
	}
	var man f1Manifest
	if err := json.Unmarshal(data, &man); err != nil {
		t.Fatalf("parse F0 selection manifest: %v", err)
	}
	if len(man.Scenarios) == 0 {
		t.Fatal("F0 selection manifest has no scenarios")
	}
	return man
}

// f1FrozenAccepted is the accepted identity set F1 published for CK-F0-1 under
// the binding configuration, read back from the frozen admission record.
//
// The expectation the consumer join is held to comes from F1's own frozen file
// and not from a list written here, so a planner change that moves admission
// moves this gate's expectation with it -- and the swiftgen F1 gate, which
// compares that same file against a live measurement, is what stops the file
// from being edited to match a result.
func f1FrozenAccepted(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(f1AdmissionPath)
	if err != nil {
		t.Fatalf("read frozen F1 admission: %v", err)
	}
	var f f1AdmissionFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("parse frozen F1 admission: %v", err)
	}
	for _, r := range f.Records {
		if r.ScenarioID != f1ScenarioID || r.Config != f1Config {
			continue
		}
		var out []string
		for _, row := range r.Rows {
			if row.Status == "accepted" {
				out = append(out, row.Identity)
			}
		}
		if len(out) != r.Accepted {
			t.Fatalf("frozen record says %d accepted and lists %d accepted rows", r.Accepted, len(out))
		}
		if len(out) == 0 {
			t.Fatalf("frozen record accepts nothing for %s/%s; a consumer join over an empty accepted set cannot fail",
				f1ScenarioID, f1Config)
		}
		sort.Strings(out)
		return out
	}
	t.Fatalf("frozen admission has no %s/%s record", f1ScenarioID, f1Config)
	return nil
}

// f1SDKRoot finds the SDK carrying the frozen build. The manifest's path is a
// hint that is checked like any other candidate: what selects an SDK is the
// ProductBuildVersion it stamps itself with. A host carrying another build
// SKIPS BY NAME, which is not a pass.
func f1SDKRoot(t *testing.T, man f1Manifest) string {
	t.Helper()
	var candidates []string
	if man.SDK.Path != "" {
		candidates = append(candidates, man.SDK.Path)
	}
	for _, pattern := range []string{
		"/Applications/*/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/*.sdk",
		"/Library/Developer/CommandLineTools/SDKs/*.sdk",
	} {
		found, _ := filepath.Glob(pattern)
		candidates = append(candidates, found...)
	}
	var saw []string
	for _, root := range candidates {
		build, err := f1SDKBuild(root)
		if err != nil {
			continue
		}
		saw = append(saw, root+" ("+build+")")
		if build == man.SDK.Build {
			return root
		}
	}
	t.Skipf("SKIP, which is not a pass: no SDK on this host stamps build %s; saw %v", man.SDK.Build, saw)
	return ""
}

// f1SDKBuild reads the OS build an SDK ships for out of the SDK's own
// SystemVersion.plist. The file is a regular file inside the SDK, so what it
// reports is a property of the SDK and not of the host reading it.
func f1SDKBuild(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "System/Library/CoreServices/SystemVersion.plist"))
	if err != nil {
		return "", err
	}
	const key = "<key>ProductBuildVersion</key>"
	i := strings.Index(string(data), key)
	if i < 0 {
		return "", fmt.Errorf("no ProductBuildVersion key")
	}
	rest := string(data)[i+len(key):]
	open := strings.Index(rest, "<string>")
	if open < 0 {
		return "", fmt.Errorf("ProductBuildVersion has no string value")
	}
	rest = rest[open+len("<string>"):]
	close := strings.Index(rest, "</string>")
	if close < 0 {
		return "", fmt.Errorf("ProductBuildVersion string is unterminated")
	}
	return strings.TrimSpace(rest[:close]), nil
}

// f1ValueChains derives the value-chain admission list from the frozen closure
// by rule, exactly as the swiftgen F1 gate's f1ClosureValueChains does: every
// closure identity of the form "Module..Name" is a nominal the closure itself
// named. Nothing is added by hand, because a hand-picked chain list is a
// self-defined population.
func f1ValueChains(module string, closure []f1Decl) []string {
	prefix := module + ".."
	var out []string
	for _, d := range closure {
		if !strings.HasPrefix(d.Identity, prefix) {
			continue
		}
		name := strings.TrimPrefix(d.Identity, prefix)
		if strings.ContainsAny(name, ".<>") {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// f1ConsumerArgs is everything the join reads. Every field a tooth mutates is
// here, so a tooth substitutes one scratch input and leaves the rest frozen;
// nothing in the tracked tree is written or reverted.
type f1ConsumerArgs struct {
	scenario f1Scenario
	sdkRoot  string

	// ifacePath overrides the interface the planner reads. Empty means the
	// pinned SDK's own file.
	ifacePath string
	// probe overrides the symbol probe. Nil means the live framework image.
	probe func(string) error
	// expected is the accepted identity set the join is held to.
	expected []string
	// plans is the running chain, by what it is: the three swiftcall plans
	// this package executes to compute a digest.
	plans map[string]*swiftcall.Plan
	// witnessSize reads the digest value's size from its value witness
	// table. It is a seam so the value-witness tooth can hand the checker a
	// corrupted witness; the real reader is f1WitnessSize.
	witnessSize func() (int, error)
}

// f1Admit runs the planner over the scenario's interface and returns the
// accepted set RESTRICTED TO THE FROZEN CLOSURE, with each accepted
// declaration's mangled symbols.
//
// The Generator is built exactly as cmd/swiftgo census builds it, plus the
// binding configuration the F1 record publishes: the interface's protocols and
// typealiases and the value chain of every nominal the closure itself names.
// Anything else would measure a different planner than the one F1 froze.
func f1Admit(args f1ConsumerArgs) (accepted, all []string, symbolOf map[string][]string, probe func(string) error, err error) {
	s := args.scenario
	path := args.ifacePath
	if path == "" {
		path = filepath.Join(args.sdkRoot, s.InterfaceRelative)
	}
	f, err := swiftinterface.ParseModuleFile(path, s.Module)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for i := range f.Decls {
		f.Decls[i].Module = s.Module
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	if f.Header.MinimumOS == "" {
		return nil, nil, nil, nil, fmt.Errorf("%s: interface header names no minimum OS", s.Module)
	}
	probe = args.probe
	if probe == nil {
		probe, err = swiftgen.ProbeImage(libraryPath)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("probe %s: %w", libraryPath, err)
		}
	}
	counting := swiftinterface.Requirements{Module: s.Module}
	g := swiftgen.Generator{
		Module: s.Module, Library: libraryPath, Header: f.Header,
		Require: &counting, MinimumMacOS: f.Header.MinimumOS,
		Decls: f.Decls, Probe: probe,
		Protocols:   f.Protocols,
		Typealiases: f.Typealiases,
		ValueChains: f1ValueChains(s.Module, s.Closure),
	}
	res, err := g.Generate()
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("generate %s: %w", s.Module, err)
	}
	inClosure := map[string]bool{}
	for _, d := range s.Closure {
		inClosure[d.Identity] = true
	}
	symbolOf = map[string][]string{}
	for _, a := range res.Accepted {
		all = append(all, a.Identity)
		if !inClosure[a.Identity] {
			continue
		}
		accepted = append(accepted, a.Identity)
		symbolOf[a.Identity] = a.Symbols
	}
	sort.Strings(accepted)
	return accepted, all, symbolOf, probe, nil
}

// f1ConsumerCheck is the checker. It returns every finding rather than the
// first, because a reader repairing a planner change wants the whole delta,
// and because a tooth must be able to assert WHICH finding fired -- that is how
// a caught mutation is told from a build error.
func f1ConsumerCheck(h *Handle, args f1ConsumerArgs) []string {
	var bad []string
	accepted, _, symbolOf, probe, err := f1Admit(args)
	if err != nil {
		return []string{err.Error()}
	}
	// An empty accepted set is a refusal and not a green: a join over
	// nothing cannot fail.
	if len(accepted) == 0 {
		return []string{"admission: the closure's accepted set is EMPTY; a consumer join over zero accepted declarations cannot fail"}
	}

	// 1. Admission agrees with what F1 froze.
	want := append([]string(nil), args.expected...)
	sort.Strings(want)
	if strings.Join(accepted, "\n") != strings.Join(want, "\n") {
		bad = append(bad, fmt.Sprintf("admission: accepted %v, frozen %v", accepted, want))
	}

	// 2. Every accepted declaration mangles to at least one symbol, and the
	//    symbol resolves in the image the consumer actually calls into.
	var symbols []string
	for _, id := range accepted {
		syms := symbolOf[id]
		if len(syms) == 0 {
			bad = append(bad, fmt.Sprintf("admission: %s was accepted with no mangled symbol", id))
			continue
		}
		symbols = append(symbols, syms...)
		for _, sym := range syms {
			if err := probe(sym); err != nil {
				bad = append(bad, fmt.Sprintf("symbol: %s mangles to %s, which does not resolve: %v", id, sym, err))
			}
		}
	}
	sort.Strings(symbols)

	// 3. THE JOIN. The symbols the planner mangled and the symbols the
	//    running chain jumps to are the same set. Neither side copied the
	//    other: one comes from a swiftinterface declaration, the other from
	//    this package's committed plans.
	var running []string
	for _, p := range args.plans {
		running = append(running, p.Symbol)
	}
	sort.Strings(running)
	if strings.Join(symbols, "\n") != strings.Join(running, "\n") {
		bad = append(bad, fmt.Sprintf("join: the planner mangled %v, the running chain calls %v", symbols, running))
	}

	// 4. The chain RUNS, through those symbols, and answers what two
	//    implementations outside swiftgo say it must.
	if h != nil {
		for _, c := range []struct{ in, want string }{
			{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
			{"abc", nistABC},
		} {
			got, err := f1RunChain(h, []byte(c.in))
			if err != nil {
				bad = append(bad, fmt.Sprintf("run: SHA256(%q): %v", c.in, err))
				continue
			}
			sum := sha256.Sum256([]byte(c.in))
			if got != c.want || got != hex.EncodeToString(sum[:]) {
				bad = append(bad, fmt.Sprintf("run: SHA256(%q) = %s, NIST %s, crypto/sha256 %s",
					c.in, got, c.want, hex.EncodeToString(sum[:])))
			}
		}

		// 5. The value witness. The storage the consumer reads is sized by
		//    SHA256Digest's value witness table, and the only thing that
		//    says that size is the digest is the framework's own byteCount.
		size, err := args.witnessSize()
		if err != nil {
			bad = append(bad, fmt.Sprintf("witness: %v", err))
		} else {
			byteCount, err := h.SHA256DigestByteCount()
			if err != nil {
				bad = append(bad, fmt.Sprintf("witness: SHA256DigestByteCount: %v", err))
			} else if size != byteCount {
				bad = append(bad, fmt.Sprintf("witness: the value witness table reports size %d and CryptoKit reports byteCount %d",
					size, byteCount))
			}
		}
	}
	sort.Strings(bad)
	return bad
}

// f1RunChain computes one digest through the three accepted declarations and
// returns it as lowercase hex.
func f1RunChain(h *Handle, message []byte) (string, error) {
	s, err := h.NewSHA256()
	if err != nil {
		return "", fmt.Errorf("SHA256.init(): %w", err)
	}
	defer s.Close()
	if err := s.Update(message); err != nil {
		return "", fmt.Errorf("SHA256.update(bufferPointer:): %w", err)
	}
	d, err := s.Finalize()
	if err != nil {
		return "", fmt.Errorf("SHA256.finalize(): %w", err)
	}
	defer d.Close()
	raw, err := d.StorageBytes()
	if err != nil {
		return "", fmt.Errorf("digest storage: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// f1WitnessSize reads SHA256Digest's size from its value witness table, on
// this host, at run time. It is the real witness read the corruption tooth
// substitutes for.
func f1WitnessSize(h *Handle) func() (int, error) {
	return func() (int, error) {
		s, err := h.NewSHA256()
		if err != nil {
			return 0, err
		}
		defer s.Close()
		d, err := s.Finalize()
		if err != nil {
			return 0, err
		}
		defer d.Close()
		return d.Size()
	}
}

// f1RunningPlans is the running chain, named by the declaration each plan
// implements. The keys are the frozen closure identities, so a change on
// either side of the join shows up as a set difference and not as a silent
// re-pairing.
func f1RunningPlans() map[string]*swiftcall.Plan {
	return map[string]*swiftcall.Plan{
		"CryptoKit.SHA256.init()": &planSHA256Init,
		"CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": &planSHA256Update,
		"CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest":                       &planSHA256Finalize,
	}
}

// f1LiveArgs assembles the unmutated inputs. It is the null control every
// tooth is compared against, and every tooth asserts it green in the same run.
func f1LiveArgs(t *testing.T, h *Handle) f1ConsumerArgs {
	t.Helper()
	man := readF1Manifest(t)
	root := f1SDKRoot(t, man)
	var s f1Scenario
	for _, sc := range man.Scenarios {
		if sc.ID == f1ScenarioID {
			s = sc
		}
	}
	if s.ID == "" {
		t.Fatalf("F0 manifest has no scenario %s", f1ScenarioID)
	}
	if len(s.Closure) == 0 {
		t.Fatalf("%s: frozen closure is empty", s.ID)
	}
	return f1ConsumerArgs{
		scenario:    s,
		sdkRoot:     root,
		expected:    f1FrozenAccepted(t),
		plans:       f1RunningPlans(),
		witnessSize: f1WitnessSize(h),
	}
}

// TestF1CryptoKitRunningConsumer is the gate: the three declarations F1
// admitted are the three this package calls, they resolve in the live image,
// the chain runs through them, and the digest storage is the size the
// framework's own byteCount reports.
func TestF1CryptoKitRunningConsumer(t *testing.T) {
	h := k1Open(t)
	defer h.Close()
	args := f1LiveArgs(t, h)
	if bad := f1ConsumerCheck(h, args); len(bad) != 0 {
		t.Fatalf("F1 consumer join RED:\n%s", strings.Join(bad, "\n"))
	}
	var syms []string
	for id, p := range args.plans {
		syms = append(syms, fmt.Sprintf("%s -> %s", id, p.Symbol))
	}
	sort.Strings(syms)
	t.Logf("CK-F0-1: %d of %d frozen closure declarations accepted, all %d running:\n%s",
		len(args.expected), len(args.scenario.Closure), len(args.plans), strings.Join(syms, "\n"))
}

// TestF1ConsumerPlantedPositives is the same-run proof that the gate above can
// fail, in both of the ways it could pass by finding nothing.
//
// Plant 1 (enumerator). A value chain drawn from the LIVE parse at run time --
// not written here -- is added to the admission input. The enumerator must
// produce MORE accepted closure declarations than the frozen set, and the
// checker must say so. An enumerator that found nothing, or that ignored what
// it was given, leaves this green and fails the plant.
//
// Plant 2 (checker). One running plan's symbol is replaced with a sibling's.
// The join must go RED and must name the symbol.
func TestF1ConsumerPlantedPositives(t *testing.T) {
	h := k1Open(t)
	defer h.Close()
	live := f1LiveArgs(t, h)
	if bad := f1ConsumerCheck(h, live); len(bad) != 0 {
		t.Fatalf("null control RED before the plants:\n%s", strings.Join(bad, "\n"))
	}

	// Plant 1: a decoy declaration drawn from the live parse.
	decoyID, decoyChain, decoyClosure := f1LiveDecoy(t, live)
	planted := live
	planted.scenario = f1CloneScenario(live.scenario)
	planted.scenario.Closure = decoyClosure
	bad := f1ConsumerCheck(h, planted)
	if len(bad) == 0 {
		t.Fatalf("enumerator decoy %q (value chain %q) produced no finding; the accepted set did not grow, "+
			"so the enumerator is not enumerating", decoyID, decoyChain)
	}
	if !strings.Contains(strings.Join(bad, "\n"), decoyID) {
		t.Fatalf("enumerator fired but did not name the decoy %q: %v", decoyID, bad)
	}
	t.Logf("decoy: adding the live value chain %q admitted %q; checker fired: %s", decoyChain, decoyID, bad[0])

	// Plant 2: a flipped symbol in the running chain.
	violated := live
	violated.plans = f1ClonePlans(live.plans)
	const swapped = "$s9CryptoKit6SHA384VACycfC"
	p := *violated.plans["CryptoKit.SHA256.init()"]
	original := p.Symbol
	if original == swapped {
		t.Fatalf("the planted symbol equals the real one; this plant never applied")
	}
	p.Symbol = swapped
	violated.plans["CryptoKit.SHA256.init()"] = &p
	bad = f1ConsumerCheck(h, violated)
	if len(bad) == 0 {
		t.Fatalf("replacing %s with %s in the running chain left the join green", original, swapped)
	}
	if !strings.Contains(strings.Join(bad, "\n"), swapped) {
		t.Fatalf("join fired but did not name the planted symbol %s: %v", swapped, bad)
	}
	t.Logf("planted violation: %s", bad[0])
}

// f1LiveDecoy picks a nominal struct that the live parse of the pinned
// interface produces, that is not already in the frozen closure, and whose
// value chain the planner admits. It returns the identity that admitting it
// adds and the value-chain name that adds it.
//
// It is chosen at run time from the live parse. A decoy written into this file
// would be a decoy the enumerator could be tuned to.
func f1LiveDecoy(t *testing.T, args f1ConsumerArgs) (identity, chain string, closure []f1Decl) {
	t.Helper()
	inClosure := map[string]bool{}
	for _, d := range args.scenario.Closure {
		inClosure[d.Identity] = true
	}
	path := filepath.Join(args.sdkRoot, args.scenario.InterfaceRelative)
	f, err := swiftinterface.ParseModuleFile(path, args.scenario.Module)
	if err != nil {
		t.Fatalf("parse for decoy: %v", err)
	}
	for i := range f.Decls {
		f.Decls[i].Module = args.scenario.Module
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	// Group the live parse by enclosing nominal, and try each nominal that
	// the frozen closure does not already name.
	order := []string{}
	members := map[string][]int{}
	for i := range f.Decls {
		p := f.Decls[i].ParentType
		if p == "" || strings.ContainsAny(p, ".<>") {
			continue
		}
		if inClosure[args.scenario.Module+".."+p] {
			continue
		}
		if _, ok := members[p]; !ok {
			order = append(order, p)
		}
		members[p] = append(members[p], i)
	}
	for _, nominal := range order {
		// Step 1: widen the closure by the nominal alone, and look at the
		// planner's UNRESTRICTED accepted set for something the nominal's
		// value chain brought in that the frozen closure does not name.
		trial := args
		trial.scenario = f1CloneScenario(args.scenario)
		trial.scenario.Closure = append(trial.scenario.Closure,
			f1Decl{Identity: args.scenario.Module + ".." + nominal})
		_, all, _, _, err := f1Admit(trial)
		if err != nil {
			continue
		}
		for _, id := range all {
			if inClosure[id] || !strings.Contains(id, "."+nominal+".") {
				continue
			}
			// Step 2: the planted closure names both, so the restricted
			// accepted set must grow by exactly this identity.
			planted := append(append([]f1Decl(nil), trial.scenario.Closure...), f1Decl{Identity: id})
			return id, nominal, planted
		}
	}
	t.Fatal("no live nominal outside the frozen closure admits anything; there is no decoy to plant")
	return "", "", nil
}

func f1CloneScenario(s f1Scenario) f1Scenario {
	out := s
	out.Closure = append([]f1Decl(nil), s.Closure...)
	return out
}

func f1ClonePlans(in map[string]*swiftcall.Plan) map[string]*swiftcall.Plan {
	out := map[string]*swiftcall.Plan{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

// TestF1ConsumerMutationTeeth is the four teeth the F1 milestone row names:
// rename each fixture-isomorphic module, corrupt one value witness, remove one
// symbol, and swap one selected type. Each must make the running consumer's
// join go RED without any module exception being added to make it do so.
//
// Every tooth obeys four rules:
//
//  1. It asserts its mutation target is PRESENT before mutating. A mutation
//     that never applied proves nothing.
//  2. It mutates a SCRATCH COPY. Nothing in the tracked tree is written, and
//     nothing is restored with git.
//  3. It asserts WHICH finding fired, so a caught mutation is distinguished
//     from a build or parse error that would have failed anyway.
//  4. It re-runs the null control in the same subtest, so a green control is
//     proved beside every red.
func TestF1ConsumerMutationTeeth(t *testing.T) {
	h := k1Open(t)
	defer h.Close()
	live := f1LiveArgs(t, h)
	if bad := f1ConsumerCheck(h, live); len(bad) != 0 {
		t.Fatalf("null control RED before the teeth:\n%s", strings.Join(bad, "\n"))
	}
	t.Logf("null control: green, %d accepted and running", len(live.expected))

	// Tooth 1: rename the fixture-isomorphic module.
	//
	// The whole interface is copied to scratch with every occurrence of the
	// module name replaced, and the probe is made isomorphic too: a symbol
	// of the renamed module resolves exactly when the corresponding
	// CryptoKit symbol resolves. So the mutated module is a faithful copy of
	// CryptoKit under another name, and the ONLY thing that can catch it is
	// that its mangled symbols are not the symbols the running chain calls.
	// A gate that caught this by refusing an unknown module name -- a module
	// exception -- would be caught here instead: the tooth requires the
	// finding to be the join, naming both symbol spellings.
	t.Run("rename the fixture-isomorphic module", func(t *testing.T) {
		const from, to = "CryptoKit", "FixtureKit"
		src := filepath.Join(live.sdkRoot, live.scenario.InterfaceRelative)
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read pinned interface: %v", err)
		}
		if !strings.Contains(string(data), from) {
			t.Fatalf("module name %q absent from %s; this tooth never applied", from, src)
		}
		mut := strings.ReplaceAll(string(data), from, to)
		if !strings.Contains(mut, to) || strings.Contains(mut, from) {
			t.Fatalf("the rename did not apply cleanly; this tooth never applied")
		}
		args := live
		args.ifacePath = f1Scratch(t, "renamed.swiftinterface", mut)
		args.scenario = f1CloneScenario(live.scenario)
		args.scenario.Module = to
		args.expected = nil
		for _, id := range live.expected {
			args.expected = append(args.expected, strings.ReplaceAll(id, from, to))
		}
		args.scenario.Closure = nil
		for _, d := range live.scenario.Closure {
			args.scenario.Closure = append(args.scenario.Closure,
				f1Decl{Index: d.Index, Identity: strings.ReplaceAll(d.Identity, from, to)})
		}
		// The isomorphic image: same symbols, other module name.
		real, err := swiftgen.ProbeImage(libraryPath)
		if err != nil {
			t.Fatalf("probe: %v", err)
		}
		args.probe = func(sym string) error {
			return real(strings.Replace(sym, "$s10FixtureKit", "$s9CryptoKit", 1))
		}
		bad := f1ConsumerCheck(h, args)
		if len(bad) == 0 {
			t.Fatal("renaming the module left the consumer join green")
		}
		joined := strings.Join(bad, "\n")
		if !strings.Contains(joined, "join:") {
			t.Fatalf("the tooth fired, but not on the join -- this is a build or parse failure and not a caught mutation:\n%s", joined)
		}
		if !strings.Contains(joined, "FixtureKit") {
			t.Fatalf("the join fired without naming the renamed module's symbols:\n%s", joined)
		}
		t.Logf("RED as required: %s", f1Find(bad, "join:"))
		if ctrl := f1ConsumerCheck(h, live); len(ctrl) != 0 {
			t.Fatalf("null control RED in the same run:\n%s", strings.Join(ctrl, "\n"))
		}
	})

	// Tooth 2: corrupt one value witness.
	//
	// The consumer reads the digest out of storage whose SIZE comes from
	// SHA256Digest's value witness table, and nothing but CryptoKit's own
	// byteCount says that size is the digest. The witness read is a seam:
	// the tooth hands the checker a witness reporting one byte fewer.
	//
	// HONEST SCOPE. The system framework's real value witness table lives on
	// a read-only page and is not corrupted here. What is corrupted is the
	// witness VALUE the checker consumes, at the seam the real read comes
	// through. It proves the size comparison has force; it does not prove
	// the runtime would survive a genuinely corrupt table.
	t.Run("corrupt one value witness", func(t *testing.T) {
		size, err := live.witnessSize()
		if err != nil {
			t.Fatalf("the real value witness read failed; this tooth never applied: %v", err)
		}
		if size == 0 {
			t.Fatal("the value witness reports size 0; this tooth never applied")
		}
		args := live
		args.witnessSize = func() (int, error) { return size - 1, nil }
		bad := f1ConsumerCheck(h, args)
		if len(bad) == 0 {
			t.Fatalf("a value witness reporting %d instead of %d left the consumer green", size-1, size)
		}
		joined := strings.Join(bad, "\n")
		if !strings.Contains(joined, "witness:") {
			t.Fatalf("the tooth fired, but not on the witness:\n%s", joined)
		}
		t.Logf("RED as required: %s", f1Find(bad, "witness:"))
		if ctrl := f1ConsumerCheck(h, live); len(ctrl) != 0 {
			t.Fatalf("null control RED in the same run:\n%s", strings.Join(ctrl, "\n"))
		}
	})

	// Tooth 3: remove one symbol.
	//
	// One of the three accepted declarations' symbols is made unresolvable
	// in the image the planner probes -- the image losing an export is what
	// a framework update does. The target is asserted to resolve first, so a
	// typo in the mangling would fail the tooth rather than silently satisfy
	// it, and the finding must be the admission set shrinking rather than
	// the whole module failing to build.
	t.Run("remove one symbol", func(t *testing.T) {
		real, err := swiftgen.ProbeImage(libraryPath)
		if err != nil {
			t.Fatalf("probe: %v", err)
		}
		const gone = "$s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF"
		if err := real(gone); err != nil {
			t.Fatalf("mutation target %s does not resolve in %s to begin with; this tooth never applied: %v",
				gone, libraryPath, err)
		}
		args := live
		args.probe = func(sym string) error {
			if sym == gone {
				return fmt.Errorf("symbol removed by the F1 remove-one-symbol tooth")
			}
			return real(sym)
		}
		bad := f1ConsumerCheck(h, args)
		if len(bad) == 0 {
			t.Fatalf("removing %s from the probed image left the consumer join green", gone)
		}
		joined := strings.Join(bad, "\n")
		if !strings.Contains(joined, "admission:") {
			t.Fatalf("the tooth fired, but not on admission:\n%s", joined)
		}
		if !strings.Contains(joined, "finalize") {
			t.Fatalf("admission fired without naming the declaration whose symbol was removed:\n%s", joined)
		}
		t.Logf("RED as required: %s", f1Find(bad, "admission:"))
		if ctrl := f1ConsumerCheck(h, live); len(ctrl) != 0 {
			t.Fatalf("null control RED in the same run:\n%s", strings.Join(ctrl, "\n"))
		}
	})

	// Tooth 4: swap one selected type.
	//
	// F0 selected SHA256. The frozen closure is copied to scratch with the
	// selected type swapped for a sibling that exists in the same module and
	// is a real hash function -- SHA384 -- so the swap is to something the
	// planner can genuinely admit rather than to a name that fails to
	// resolve. The consumer then binds a different hash and the join must
	// say so.
	t.Run("swap one selected type", func(t *testing.T) {
		const from, to = "SHA256", "SHA384"
		found := false
		for _, d := range live.scenario.Closure {
			if strings.Contains(d.Identity, from) {
				found = true
			}
		}
		if !found {
			t.Fatalf("no closure identity names %s; this tooth never applied", from)
		}
		args := live
		args.scenario = f1CloneScenario(live.scenario)
		args.scenario.Closure = nil
		for _, d := range live.scenario.Closure {
			args.scenario.Closure = append(args.scenario.Closure,
				f1Decl{Index: d.Index, Identity: strings.ReplaceAll(d.Identity, from, to)})
		}
		if f1ValueChains(args.scenario.Module, args.scenario.Closure)[0] == f1ValueChains(live.scenario.Module, live.scenario.Closure)[0] {
			t.Fatal("the swap did not change the derived value chains; this tooth never applied")
		}
		bad := f1ConsumerCheck(h, args)
		if len(bad) == 0 {
			t.Fatalf("swapping the selected type %s for %s left the consumer join green", from, to)
		}
		joined := strings.Join(bad, "\n")
		if !strings.Contains(joined, "admission:") && !strings.Contains(joined, "join:") {
			t.Fatalf("the tooth fired, but on neither admission nor the join:\n%s", joined)
		}
		if !strings.Contains(joined, to) {
			t.Fatalf("the finding does not name the swapped type %s:\n%s", to, joined)
		}
		t.Logf("RED as required: %s", bad[0])
		if ctrl := f1ConsumerCheck(h, live); len(ctrl) != 0 {
			t.Fatalf("null control RED in the same run:\n%s", strings.Join(ctrl, "\n"))
		}
	})
}

// f1Find returns the first finding carrying prefix, for a log line that shows
// the tooth's own finding rather than whatever sorted first.
func f1Find(bad []string, prefix string) string {
	for _, b := range bad {
		if strings.HasPrefix(b, prefix) {
			return b
		}
	}
	return strings.Join(bad, "; ")
}

// f1Scratch writes content to a scratch file under the test's own temporary
// directory and returns the path. Nothing in the tracked tree is written, so
// no mutation is ever restored with git.
func f1Scratch(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write scratch %s: %v", name, err)
	}
	return path
}
