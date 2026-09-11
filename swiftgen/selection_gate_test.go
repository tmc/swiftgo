//go:build darwin

package swiftgen

// F0 selection gate: the frozen selection manifest (testdata/f0/f0-selection.json)
// records one CryptoKit and one CoreML scenario selected from one pinned SDK.
// The manifest names that SDK by the build it stamps itself with, and the gate
// SEARCHES this host for the SDK carrying that build rather than trusting an
// absolute path, because the path and the version both resolved on two hosts
// holding two different SDKs. A host carrying some other build is a named
// refusal (skip) that names both builds, and it happens before any interface is
// read. A host without the SDK is not a failure.
// The gate reads the manifest and the pinned SDK back from disk and requires the
// declaration closure, interface hash, ObjC header selectors, model asset,
// oracle program/output, and expected identity to agree. The mutation teeth
// then prove the readback bites: each tooth changes one input declaration, one
// SDK interface hash, the model or hash vector, or the expected identity on a
// scratch copy and requires the readback to go RED before any generation.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// selectionManifestPath is the checked-in frozen F0 selection. The gate reads it
// back from disk rather than from an in-memory result, so a stale or missing
// file is a failure, not a skipped check.
const selectionManifestPath = "testdata/f0/f0-selection.json"

type selectionManifest struct {
	SchemaVersion int                 `json:"schema_version"`
	SDK           selectionSDK        `json:"sdk"`
	Scenarios     []selectionScenario `json:"scenarios"`
}

// selectionSDK names the SDK the manifest was frozen against.
//
// Build is the identity. Version is a release train and Path is a location:
// two SDKs on two hosts both reported version 27.0 at this same path while
// their CryptoKit interfaces hashed differently, so the pin resolved on both
// and the disagreement surfaced only as a hex digest downstream. Build is the
// ProductBuildVersion the SDK carries inside itself, and it separates them:
// 26A5406c against 26A5368f.
//
// Build is strictly finer than Version. It is NOT a digest of the SDK's
// content -- it names the OS release the SDK ships for, and two SDKs stamped
// with one build and different interface bytes would refute it. So it narrows
// the candidate set and nothing more: the frozen content hashes still decide.
// Path is a hint used only to break ties among SDKs that already answered to
// Build; it selects nothing on its own.
type selectionSDK struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Build   string `json:"build"`
}

type selectionScenario struct {
	ID                 string             `json:"id"`
	Module             string             `json:"module"`
	Name               string             `json:"name"`
	ModuleTotal        int                `json:"module_total"`
	InterfaceRelative  string             `json:"interface_relative"`
	InterfaceSHA256    string             `json:"interface_sha256"`
	ClosureDenominator int                `json:"closure_denominator"`
	Closure            []scenarioDecl     `json:"closure"`
	Anchors            []scenarioAnchor   `json:"anchors"`
	ObjCSelectors      []scenarioSelector `json:"objc_selectors"`
	Headers            []scenarioHeader   `json:"headers"`
	Model              *scenarioModel     `json:"model"`
	Oracle             scenarioOracle     `json:"oracle"`
}

type scenarioDecl struct {
	Index    int    `json:"index"`
	Identity string `json:"identity"`
}

type scenarioAnchor struct {
	InterfaceLine int    `json:"interface_line"`
	Needle        string `json:"needle"`
	Kind          string `json:"kind"`
	Note          string `json:"note"`
}

type scenarioSelector struct {
	Class    string `json:"class"`
	Selector string `json:"selector"`
	Header   string `json:"header"`
	Line     int    `json:"line"`
	Needle   string `json:"needle"`
}

type scenarioHeader struct {
	RelativePath string `json:"relative_path"`
	SHA256       string `json:"sha256"`
}

type scenarioModel struct {
	Relative string `json:"relative"`
	SHA256   string `json:"sha256"`
}

type scenarioOracle struct {
	Program          string `json:"program"`
	ProgramSHA256    string `json:"program_sha256"`
	Output           string `json:"output"`
	OutputSHA256     string `json:"output_sha256"`
	ExpectedIdentity string `json:"expected_identity"`
}

// selectionCheckArgs carries the inputs a readback run checks. Empty overrides fall
// back to the manifest's frozen paths resolved against the discovered SDK,
// so a tooth can substitute one scratch copy while everything else stays
// frozen.
type selectionCheckArgs struct {
	man         selectionManifest
	sdkRoot     string
	ifacePaths  map[string]string // module -> interface file
	headerPaths map[string]string // header relative path -> file
	modelPath   string

	// reads counts the files the content half opened. It exists so the
	// order tooth can assert that a refused pin read NOTHING, rather than
	// assert that it returned an error -- both orders return an error, and
	// an order that is only assumed drifts.
	reads *int

	// indexMoved records a closure declaration whose recorded index no
	// longer matches where it parses. Movement is reported, never asserted:
	// see the identity join in checkSelection. nil is the ordinary case.
	indexMoved func(scenario, identity string, was, now int)
}

// noteIndexMove reports a moved closure index if anyone is listening.
func (a selectionCheckArgs) noteIndexMove(scenario, identity string, was, now int) {
	if a.indexMoved != nil {
		a.indexMoved(scenario, identity, was, now)
	}
}

// readFile is the only way the content half reads a file.
func (args selectionCheckArgs) readFile(path string) ([]byte, error) {
	if args.reads != nil {
		*args.reads++
	}
	return os.ReadFile(path)
}

// readSelectionManifest loads the frozen selection from disk.
func readSelectionManifest(t *testing.T) selectionManifest {
	t.Helper()
	return readSelectionManifestFile(t, selectionManifestPath)
}

// readSelectionManifestFile loads a selection manifest from path. The teeth point it
// at a mutated scratch copy so the mutation is read back from disk rather than
// applied to an in-memory value.
func readSelectionManifestFile(t *testing.T, path string) selectionManifest {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read F0 selection manifest: %v", err)
	}
	var man selectionManifest
	if err := json.Unmarshal(data, &man); err != nil {
		t.Fatalf("parse F0 selection manifest: %v", err)
	}
	if man.SchemaVersion != 1 {
		t.Fatalf("F0 selection manifest schema version %d, want 1", man.SchemaVersion)
	}
	if len(man.Scenarios) != 2 {
		t.Fatalf("F0 selection manifest has %d scenarios, want 2", len(man.Scenarios))
	}
	return man
}

// xcrunSDKRoot reports the SDK the ambient toolchain would select. It is used
// only to name what the host has when the pinned SDK is absent; the gate never
// verifies against it.
func xcrunSDKRoot() string {
	out, err := exec.Command("xcrun", "--sdk", "macosx", "--show-sdk-path").Output()
	if err != nil {
		return "none (" + err.Error() + ")"
	}
	return strings.TrimSpace(string(out))
}

// sdkSettingsVersion reads the Version field of an SDK's SDKSettings.json.
func sdkSettingsVersion(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "SDKSettings.json"))
	if err != nil {
		return "", fmt.Errorf("read SDKSettings.json: %w", err)
	}
	var settings struct {
		Version string `json:"Version"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return "", fmt.Errorf("parse SDKSettings.json: %w", err)
	}
	return settings.Version, nil
}

// sdkSystemVersionRelative is where an SDK carries the OS build it ships for.
// The file is a regular file inside the SDK directory, not a symlink into the
// host's /System, so what it reports is a property of the SDK and not of the
// machine reading it. That is the whole reason it can name an SDK when
// SDKSettings.json cannot: ProductBuildVersion appears nowhere in
// SDKSettings.plist, so this is not another key in the file the pin used to
// read -- it is a file the pin never opened.
const sdkSystemVersionRelative = "System/Library/CoreServices/SystemVersion.plist"

// plistStringValue returns the <string> that follows the named <key> in a
// flat XML property list. It is the smallest thing that reads one field out of
// SystemVersion.plist; nothing here needs a plist library.
func plistStringValue(data []byte, want string) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var lastKey string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "key":
			if err := dec.DecodeElement(&lastKey, &start); err != nil {
				return "", err
			}
		case "string":
			var value string
			if err := dec.DecodeElement(&value, &start); err != nil {
				return "", err
			}
			if lastKey == want {
				return value, nil
			}
			lastKey = ""
		}
	}
	return "", fmt.Errorf("no %s key", want)
}

// sdkProductBuildVersion reads the build an SDK stamps itself with.
func sdkProductBuildVersion(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, sdkSystemVersionRelative))
	if err != nil {
		return "", fmt.Errorf("read SystemVersion.plist: %w", err)
	}
	build, err := plistStringValue(data, "ProductBuildVersion")
	if err != nil {
		return "", fmt.Errorf("parse SystemVersion.plist: %w", err)
	}
	return build, nil
}

// sdkCandidate is one SDK the host carries, named by everything the SDK says
// about itself.
type sdkCandidate struct {
	root    string
	version string
	build   string
}

func (c sdkCandidate) String() string {
	return fmt.Sprintf("%s (version %s, build %s)", c.root, c.version, c.build)
}

// searchSDKs enumerates the SDKs installed on this host. Symlinked
// duplicates collapse to one entry, because MacOSX.sdk is usually
// MacOSX27.0.sdk under another name and counting it twice would make a search
// look wider than it is. An SDK that cannot name itself is skipped: it can
// never match a pin, and a parse failure on some unrelated SDK must not stop
// the search from reaching the right one.
//
// hint is searched first so that when several names denote one SDK, the
// surviving entry is the name the manifest uses. Ordering only: an SDK reached
// by the hint is admitted on the same terms as any other and matches on its
// build like the rest. Without this the pinned name loses the dedupe to
// whichever alias sorts first, and the pin's own path never appears among the
// candidates it is compared against.
func searchSDKs(hint string) []sdkCandidate {
	var found []sdkCandidate
	seen := make(map[string]bool)
	globbed := [][]string{{hint}}
	for _, glob := range sdkSearchGlobs {
		matches, _ := filepath.Glob(glob)
		sort.Strings(matches)
		globbed = append(globbed, matches)
	}
	for _, matches := range globbed {
		for _, cand := range matches {
			if cand == "" {
				continue
			}
			real, err := filepath.EvalSymlinks(cand)
			if err != nil || seen[real] {
				continue
			}
			seen[real] = true
			version, err := sdkSettingsVersion(cand)
			if err != nil {
				continue
			}
			build, err := sdkProductBuildVersion(cand)
			if err != nil {
				continue
			}
			found = append(found, sdkCandidate{root: cand, version: version, build: build})
		}
	}
	return found
}

// resolveSelectionSDK returns the SDK root the manifest was frozen against, found by
// searching this host for the SDK carrying the frozen build.
//
// It searches rather than trusting man.SDK.Path, and that is the difference
// between a pin and an identity. The path resolved on two hosts holding two
// different SDKs; the build does not. A host whose SDKs all carry some other
// build is REFUSED HERE, by name, naming both builds -- before a single byte
// of any interface is read, so that such a host learns which SDK it has rather
// than learning that a hex digest disagreed.
//
// What this does not claim: the build is the OS release the SDK ships for, not
// a summary of its bytes. Matching it means only that the right SDK is the one
// being read. checkSelection still compares every frozen hash, and a build
// match with a disagreeing digest is a failure and not a pass.
func resolveSelectionSDK(man selectionManifest) (string, error) {
	if man.SDK.Build == "" {
		return "", fmt.Errorf("manifest pins no sdk.build; the frozen SDK has no identity to search for")
	}
	found := searchSDKs(man.SDK.Path)
	var matches []sdkCandidate
	for _, c := range found {
		if c.build != man.SDK.Build {
			continue
		}
		if c.version != man.SDK.Version {
			return "", fmt.Errorf("SDK %s carries the pinned build %s but reports version %s, manifest froze version %s",
				c.root, c.build, c.version, man.SDK.Version)
		}
		matches = append(matches, c)
	}
	if len(matches) == 0 {
		var names []string
		for _, c := range found {
			names = append(names, c.String())
		}
		if len(names) == 0 {
			return "", fmt.Errorf("pinned build %s not found: this host carries no readable macOS SDK; xcrun selects %s",
				man.SDK.Build, xcrunSDKRoot())
		}
		return "", fmt.Errorf("pinned build %s is on no SDK this host carries; host has %s",
			man.SDK.Build, strings.Join(names, ", "))
	}
	// Among SDKs that already answered to the build, prefer the pinned path.
	// It decides nothing -- every candidate here is the right SDK -- but it
	// keeps the root stable across runs and across the several names one SDK
	// is installed under.
	for _, c := range matches {
		if c.root == man.SDK.Path {
			return c.root, nil
		}
	}
	return matches[0].root, nil
}

// selectionSDKRoot resolves the pinned SDK or skips with a named refusal. A host
// without the frozen SDK cannot verify the freeze; that is a missing
// toolchain, not a regression, so it must neither pass silently nor fail.
func selectionSDKRoot(t *testing.T, man selectionManifest) string {
	t.Helper()
	root, err := resolveSelectionSDK(man)
	if err != nil {
		t.Skipf("F0 pinned SDK unavailable: %v", err)
	}
	return root
}

// sdkSearchGlobs are the places a macOS SDK is installed. They are globs
// rather than one path because a host carries as many as it has Xcodes.
var sdkSearchGlobs = []string{
	"/Applications/Xcode*.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/*.sdk",
	"/Library/Developer/CommandLineTools/SDKs/*.sdk",
}

// secondSDK finds an SDK on this host whose BUILD differs from the one the
// manifest froze, for the teeth that need a different SDK to point at.
//
// It keys on build rather than version because build is what the pin now
// resolves by, and because the SDK this gate must refuse is precisely one that
// agrees on version and disagrees on build -- that pair exists across the two
// rows and a version-keyed search would call such an SDK the same SDK.
//
// It is chosen by difference from the pin rather than by asking xcrun, because
// xcrun's answer is a property of the host and not of the freeze. On the H27
// row xcrun selects an SDK reporting the frozen version 27.0, and both teeth
// below then tested nothing: one resolved where it expected a refusal, and the
// other correctly refused to credit a mutation whose premise had evaporated.
// Neither was a regression and neither was evidence.
//
// A candidate carrying the scenario interfaces is preferred, so the readback
// tooth fails on hashes that disagree rather than on a file that is absent.
// Both are RED, but only the first is the failure that tooth is about.
func secondSDK(man selectionManifest) (sdkCandidate, error) {
	var searched []string
	var best sdkCandidate
	for _, c := range searchSDKs(man.SDK.Path) {
		searched = append(searched, c.String())
		if c.build == man.SDK.Build {
			continue
		}
		if best.root == "" {
			best = c
		}
		if _, err := os.Stat(filepath.Join(c.root, man.Scenarios[0].InterfaceRelative)); err == nil {
			return c, nil
		}
	}
	if best.root != "" {
		return best, nil
	}
	return sdkCandidate{}, fmt.Errorf("no SDK on this host carries a build other than the frozen %s; searched %s",
		man.SDK.Build, strings.Join(searched, ", "))
}

// sameSDK reports whether two roots name one SDK directory. One SDK is
// installed under several names -- MacOSX.sdk, MacOSX27.sdk, MacOSX27.0.sdk --
// and a test that compared the strings would be asserting which name the
// search happened to reach first.
func sameSDK(t *testing.T, a, b string) bool {
	t.Helper()
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		t.Fatalf("resolve %s: %v", a, err)
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		t.Fatalf("resolve %s: %v", b, err)
	}
	return ra == rb
}

func scenarioByID(t *testing.T, man selectionManifest, id string) *selectionScenario {
	t.Helper()
	for i := range man.Scenarios {
		if man.Scenarios[i].ID == id {
			return &man.Scenarios[i]
		}
	}
	t.Fatalf("scenario %s not in manifest", id)
	return nil
}

// cloneManifest deep-copies the manifest so that each mutation tooth mutates
// an isolated copy. The manifest's scenarios share one backing array; without
// a clone, one tooth's mutation would leak into the next and the readback
// would fail for the wrong reason.
func cloneManifest(t *testing.T, man selectionManifest) selectionManifest {
	t.Helper()
	data, err := json.Marshal(man)
	if err != nil {
		t.Fatalf("clone manifest: %v", err)
	}
	var out selectionManifest
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("clone manifest: %v", err)
	}
	return out
}

// repoPath resolves a repo-root-relative path from the package directory, the
// working directory go test runs in.
func repoPath(rel string) string {
	return filepath.Join("..", rel)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (args selectionCheckArgs) checkFileSHA256(path, want, label string) error {
	data, err := args.readFile(path)
	if err != nil {
		return fmt.Errorf("%s: read: %w", label, err)
	}
	if got := sha256Hex(data); got != want {
		return fmt.Errorf("%s sha256: got %s, want %s", label, got, want)
	}
	return nil
}

// stripSpace removes whitespace so that ObjC declarations that split their
// arguments across lines with varying indentation can be matched by needle.
func stripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, s)
}

// parseInterface parses an interface file with module's identity prefix.
func parseInterface(path, module string) ([]swiftinterface.Decl, error) {
	f, err := swiftinterface.ParseModuleFile(path, module)
	if err != nil {
		return nil, err
	}
	return f.Decls, nil
}

// checkSelection is the selection readback. It fails on the first
// divergence: a changed module total, a closure declaration at the wrong
// index or with the wrong identity, a missing interface anchor, a header
// hash or selector change, a model or oracle asset hash change, or a missing
// expected identity. It runs before generation; in F0 no generation of these
// modules exists because the interface header is refused.
func checkSelection(args selectionCheckArgs) error {
	for i := range args.man.Scenarios {
		s := &args.man.Scenarios[i]
		iface := args.ifacePaths[s.Module]
		if iface == "" {
			iface = filepath.Join(args.sdkRoot, s.InterfaceRelative)
		}
		if err := args.checkFileSHA256(iface, s.InterfaceSHA256, s.ID+" interface"); err != nil {
			return err
		}
		decls, err := parseInterface(iface, s.Module)
		if err != nil {
			return fmt.Errorf("%s: parse interface: %w", s.ID, err)
		}
		if len(decls) != s.ModuleTotal {
			return fmt.Errorf("%s: module total: got %d, want %d", s.ID, len(decls), s.ModuleTotal)
		}
		// Join the frozen closure to the parse BY IDENTITY, not by index.
		//
		// Index is a position in a parse; identity is the declaration. Any
		// parser change that makes a declaration visible shifts every index
		// after it -- the initDeclAt restore inserted 101 initializers into
		// CryptoKit and 25 into CoreML, moving most of these -- while the
		// closure itself did not change at all. Worse, an index join does not
		// merely go stale: it reports a verdict for whatever declaration moved
		// into the slot, so it can pass on the wrong declaration as easily as
		// it can fail on the right one.
		//
		// The sibling gate already learned this and says so at
		// swiftgen/coreaiclosure_admission_darwin_test.go:14-34: "A join on index
		// would report a status for whatever moved into the slot." F0 was
		// still joining by index. What F0 asserts is SELECTION -- that these
		// declarations are the ones the module presents -- and presence is
		// what is checked here. The recorded index is kept in the manifest and
		// reported when it moves, so the movement stays visible without being
		// asserted.
		byIdentity := make(map[string]int, len(decls))
		for i := range decls {
			byIdentity[declIdentity(&decls[i])] = i
		}
		for _, d := range s.Closure {
			at, ok := byIdentity[d.Identity]
			if !ok {
				return fmt.Errorf("%s: closure declaration %q is not in the parse", s.ID, d.Identity)
			}
			if at != d.Index {
				args.noteIndexMove(s.ID, d.Identity, d.Index, at)
			}
		}
		raw, err := args.readFile(iface)
		if err != nil {
			return fmt.Errorf("%s: read interface: %w", s.ID, err)
		}
		for _, a := range s.Anchors {
			// A not-in-interface anchor documents an absence; it has no needle.
			if a.Needle == "" {
				continue
			}
			if !strings.Contains(string(raw), a.Needle) {
				return fmt.Errorf("%s: interface anchor missing: %q (%s)", s.ID, a.Needle, a.Kind)
			}
		}
		headerText := make(map[string]string)
		for _, h := range s.Headers {
			p := args.headerPaths[h.RelativePath]
			if p == "" {
				p = filepath.Join(args.sdkRoot, "System/Library/Frameworks/CoreML.framework/Versions/A/", h.RelativePath)
			}
			if err := args.checkFileSHA256(p, h.SHA256, s.ID+" header "+h.RelativePath); err != nil {
				return err
			}
			data, err := args.readFile(p)
			if err != nil {
				return fmt.Errorf("%s: read header %s: %w", s.ID, h.RelativePath, err)
			}
			headerText[h.RelativePath] = stripSpace(string(data))
		}
		for _, sel := range s.ObjCSelectors {
			norm, ok := headerText[sel.Header]
			if !ok {
				return fmt.Errorf("%s: selector %s references header %s, which is not in the manifest", s.ID, sel.Selector, sel.Header)
			}
			if !strings.Contains(norm, stripSpace(sel.Needle)) {
				return fmt.Errorf("%s: selector %s missing from %s", s.ID, sel.Selector, sel.Header)
			}
		}
		if s.Model != nil {
			mp := args.modelPath
			if mp == "" {
				mp = repoPath(s.Model.Relative)
			}
			if err := args.checkFileSHA256(mp, s.Model.SHA256, s.ID+" model"); err != nil {
				return err
			}
		}
		program := s.Oracle.Program
		if !filepath.IsAbs(program) {
			program = repoPath(program)
		}
		if err := args.checkFileSHA256(program, s.Oracle.ProgramSHA256, s.ID+" oracle program"); err != nil {
			return err
		}
		output := s.Oracle.Output
		if !filepath.IsAbs(output) {
			output = repoPath(output)
		}
		if err := args.checkFileSHA256(output, s.Oracle.OutputSHA256, s.ID+" oracle output"); err != nil {
			return err
		}
		out, err := args.readFile(output)
		if err != nil {
			return fmt.Errorf("%s: read oracle output: %w", s.ID, err)
		}
		if !strings.Contains(string(out), s.Oracle.ExpectedIdentity) {
			return fmt.Errorf("%s: expected identity %q absent from the oracle output", s.ID, s.Oracle.ExpectedIdentity)
		}
	}
	return nil
}

func writeScratch(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write scratch %s: %v", name, err)
	}
	return path
}

// verifySelection runs the gate's two halves in the one order they may run in, and
// reports how many files the second half opened.
//
// Identity first: the host is searched for the SDK carrying the frozen build,
// and a host carrying a different one is refused by name here. Content second:
// the frozen hashes are compared, against that SDK and no other. The division
// is the point. Metadata narrows the candidate set and the digest decides, so
// a build match is never on its own a pass -- reading a matching build as
// proof and dropping the hash is the failure this shape guards against.
//
// It exists as one function so the order can be asserted. reads is 0 for a
// refusal exactly when the refusal came first.
func verifySelection(man selectionManifest) (root string, reads int, err error) {
	root, err = resolveSelectionSDK(man)
	if err != nil {
		return "", reads, err
	}
	return root, reads, checkSelection(selectionCheckArgs{man: man, sdkRoot: root, reads: &reads})
}

// TestF0SelectionGate is the F0 gate: the frozen manifest and the live SDK
// both read back from disk must agree on every frozen fact.
func TestF0SelectionGate(t *testing.T) {
	man := readSelectionManifest(t)
	args := selectionCheckArgs{man: man, sdkRoot: selectionSDKRoot(t, man)}
	if err := checkSelection(args); err != nil {
		t.Fatalf("F0 selection readback RED: %v", err)
	}
}

// TestF0SelectionMutationTeeth applies the four mutation kinds to scratch
// copies and requires each to make the readback RED: an input declaration
// change (swiftinterface and ObjC header), the SDK interface hash, the model
// or hash vector, and the expected identity. Each tooth fails if its mutation
// target is absent (a mutation that never applied proves nothing) and must
// fail the readback after mutation.
func TestF0SelectionMutationTeeth(t *testing.T) {
	man := readSelectionManifest(t)
	live := selectionCheckArgs{man: man, sdkRoot: selectionSDKRoot(t, man)}
	if err := checkSelection(live); err != nil {
		t.Fatalf("live selection RED before teeth: %v", err)
	}

	t.Run("change input declaration (CryptoKit swiftinterface)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := scenarioByID(t, args.man, "CK-F0-1")
		src := filepath.Join(live.sdkRoot, ck.InterfaceRelative)
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read CryptoKit interface: %v", err)
		}
		old := "authenticationCode<D>(for data: D, using key: CryptoKit::SymmetricKey)"
		if !strings.Contains(string(data), old) {
			t.Fatalf("mutation target %q absent from the CryptoKit interface; this tooth never applied", old)
		}
		mut := strings.Replace(string(data), old, "authenticationCode<D>(for data: D, usingKey key: CryptoKit::SymmetricKey)", 1)
		args.ifacePaths = map[string]string{ck.Module: writeScratch(t, "ck-mutated.swiftinterface", mut)}
		// Match the frozen hash to the mutated file so the only thing that
		// can fail is the declaration closure readback, not the hash.
		ck.InterfaceSHA256 = sha256Hex([]byte(mut))
		if err := checkSelection(args); err == nil {
			t.Fatal("changing the authenticationCode declaration label left the readback green")
		}
	})

	t.Run("change input declaration (CoreML ObjC header)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		hdr := "Headers/MLModel.h"
		src := filepath.Join(live.sdkRoot, "System/Library/Frameworks/CoreML.framework/Versions/A/", hdr)
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read MLModel.h: %v", err)
		}
		old := "predictionFromFeatures:(id<MLFeatureProvider>)input"
		if !strings.Contains(string(data), old) {
			t.Fatalf("mutation target %q absent from MLModel.h; this tooth never applied", old)
		}
		mut := strings.ReplaceAll(string(data), old, "predictionFromFeaturesX:(id<MLFeatureProvider>)input")
		args.headerPaths = map[string]string{hdr: writeScratch(t, "MLModel-mutated.h", mut)}
		// Match the frozen header hash to the mutated file so the only thing
		// that can fail is the selector presence readback, not the hash.
		for i := range args.man.Scenarios {
			for j := range args.man.Scenarios[i].Headers {
				if args.man.Scenarios[i].Headers[j].RelativePath == hdr {
					args.man.Scenarios[i].Headers[j].SHA256 = sha256Hex([]byte(mut))
				}
			}
		}
		if err := checkSelection(args); err == nil {
			t.Fatal("renaming predictionFromFeatures in the header left the readback green")
		}
	})

	t.Run("SDK interface hash (CryptoKit)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := scenarioByID(t, args.man, "CK-F0-1")
		if ck.InterfaceSHA256 == "" {
			t.Fatal("CryptoKit interface hash is empty; this tooth never applied")
		}
		ck.InterfaceSHA256 = strings.Repeat("0", 64)
		if err := checkSelection(args); err == nil {
			t.Fatal("changing the frozen CryptoKit interface hash left the readback green")
		}
	})

	t.Run("SDK interface hash (CoreML)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ml := scenarioByID(t, args.man, "ML-F0-1")
		if ml.InterfaceSHA256 == "" {
			t.Fatal("CoreML interface hash is empty; this tooth never applied")
		}
		ml.InterfaceSHA256 = strings.Repeat("0", 64)
		if err := checkSelection(args); err == nil {
			t.Fatal("changing the frozen CoreML interface hash left the readback green")
		}
	})

	t.Run("model hash (CoreML asset)", func(t *testing.T) {
		ml := scenarioByID(t, man, "ML-F0-1")
		data, err := os.ReadFile(repoPath(ml.Model.Relative))
		if err != nil {
			t.Fatalf("read CoreML model: %v", err)
		}
		if len(data) == 0 {
			t.Fatal("CoreML model is empty; this tooth never applied")
		}
		data[0] ^= 0xff
		args := live
		args.modelPath = writeScratch(t, "f0-linear-mutated.mlmodel", string(data))
		if err := checkSelection(args); err == nil {
			t.Fatal("corrupting the model asset left the readback green")
		}
	})

	t.Run("oracle output hash vector (CryptoKit)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := scenarioByID(t, args.man, "CK-F0-1")
		data, err := os.ReadFile(repoPath(ck.Oracle.Output))
		if err != nil {
			t.Fatalf("read CryptoKit oracle output: %v", err)
		}
		if !strings.Contains(string(data), ck.Oracle.ExpectedIdentity) {
			t.Fatal("frozen CryptoKit oracle output lacks its expected identity; this tooth never applied")
		}
		ck.Oracle.Output = writeScratch(t, "f0-cryptokit-oracle-mutated.out", string(data)+"\n")
		if err := checkSelection(args); err == nil {
			t.Fatal("changing the oracle output bytes left the readback green")
		}
	})

	t.Run("expected identity (CryptoKit)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := scenarioByID(t, args.man, "CK-F0-1")
		if ck.Oracle.ExpectedIdentity == "" {
			t.Fatal("CryptoKit expected identity is empty; this tooth never applied")
		}
		ck.Oracle.ExpectedIdentity = "deadbeefdeadbeef"
		if err := checkSelection(args); err == nil {
			t.Fatal("changing the expected identity left the readback green")
		}
	})

	t.Run("expected identity (CoreML)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ml := scenarioByID(t, args.man, "ML-F0-1")
		if ml.Oracle.ExpectedIdentity == "" {
			t.Fatal("CoreML expected identity is empty; this tooth never applied")
		}
		ml.Oracle.ExpectedIdentity = "x"
		if err := checkSelection(args); err == nil {
			t.Fatal("changing the expected identity left the readback green")
		}
	})
}

// writeMutatedManifest writes man to a scratch file and returns the path, so
// a tooth's mutation is read back from disk like any other frozen input.
func writeMutatedManifest(t *testing.T, man selectionManifest) string {
	t.Helper()
	data, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		t.Fatalf("marshal mutated manifest: %v", err)
	}
	return writeScratch(t, "f0-selection-mutated.json", string(data))
}

// TestF0SDKPinMutationTeeth proves the SDK pin has force. Each tooth mutates
// the pinned SDK identifier on a scratch copy of the manifest, reads that copy
// back from disk, and requires the pin to refuse or the readback to go RED.
// The failure this guards against is a gate that quietly resolves to whatever
// xcrun returns; the first two teeth assert the resolver does not return the
// xcrun root, and the third asserts a coherent but wrong pin fails loudly
// instead of being tolerated.
func TestF0SDKPinMutationTeeth(t *testing.T) {
	man := readSelectionManifest(t)

	// Whether this host can run these teeth is decided by scanning for the
	// frozen build directly, NOT by asking resolveSelectionSDK. The teeth mutate the
	// resolver, and a resolver that refuses everything would otherwise make
	// the whole test SKIP -- which is a mutation surviving by making its own
	// gate disappear. That is not hypothetical: it is how the search tooth
	// first came back green.
	var frozen string
	var host []string
	for _, c := range searchSDKs(man.SDK.Path) {
		host = append(host, c.String())
		if c.build == man.SDK.Build && frozen == "" {
			frozen = c.root
		}
	}
	if frozen == "" {
		t.Skipf("F0 pinned build %s is on no SDK this host carries; host has %s",
			man.SDK.Build, strings.Join(host, ", "))
	}

	t.Run("unmutated pin resolves to the frozen SDK", func(t *testing.T) {
		got := readSelectionManifestFile(t, writeMutatedManifest(t, man))
		root, err := resolveSelectionSDK(got)
		if err != nil {
			t.Fatalf("unmutated pin refused: %v; this tooth's control never applied", err)
		}
		if root != frozen {
			t.Fatalf("unmutated pin resolved to %s, want %s", root, frozen)
		}
	})

	// absent pinned SDK path: this case previously required a refusal, and it
	// now requires the opposite. The mutation is unchanged -- the pinned path
	// is made absent -- but the path no longer decides anything, so refusing
	// on it would be the old defect preserved as a test. What the same
	// mutation now proves is stronger and is the case the fix rests on: the
	// resolver SEARCHES. Without it the search is untested and the code is a
	// path pin wearing a search.
	t.Run("absent pinned SDK path, matching build found by search", func(t *testing.T) {
		mut := cloneManifest(t, man)
		if mut.SDK.Path == "" {
			t.Fatal("manifest pins no SDK path; this tooth never applied")
		}
		mut.SDK.Path = filepath.Join(t.TempDir(), "MacOSX-absent.sdk")
		got := readSelectionManifestFile(t, writeMutatedManifest(t, mut))
		root, err := resolveSelectionSDK(got)
		if err != nil {
			t.Fatalf("the search refused when only the path hint was wrong: %v", err)
		}
		if root == mut.SDK.Path {
			t.Fatalf("resolved to the pinned path %s, which does not exist", root)
		}
		// Compared as SDKs, not as strings. With the hint unusable the search
		// reaches the same SDK under whichever of its names it finds first,
		// and requiring the frozen spelling would be requiring the path to
		// decide again.
		if !sameSDK(t, root, frozen) {
			t.Fatalf("searched to %s, want the SDK carrying build %s (%s)", root, man.SDK.Build, frozen)
		}
	})

	// A build no SDK carries. The frozen build with one character changed is
	// the shape of the failure this gate exists for -- a plausible sibling of
	// the real one -- and it is checked against the host so the tooth cannot
	// silently name an SDK that is actually installed.
	absentBuild := man.SDK.Build + "-absent"

	t.Run("a host carrying a different build is refused BY NAME", func(t *testing.T) {
		mut := cloneManifest(t, man)
		mut.SDK.Build = absentBuild
		got := readSelectionManifestFile(t, writeMutatedManifest(t, mut))
		root, err := resolveSelectionSDK(got)
		if err == nil {
			t.Fatalf("pinning the absent build %s resolved to %s instead of refusing", absentBuild, root)
		}
		// The refusal must name BOTH builds. Naming only the pinned one
		// leaves the host reading a hex digest to find out which SDK it
		// has, which is the defect this replaced.
		if !strings.Contains(err.Error(), absentBuild) {
			t.Fatalf("refusal did not name the pinned build %s: %v", absentBuild, err)
		}
		if !strings.Contains(err.Error(), man.SDK.Build) {
			t.Fatalf("refusal did not name the build this host actually has (%s): %v", man.SDK.Build, err)
		}
	})

	t.Run("the refusal happens BEFORE any content is read", func(t *testing.T) {
		mut := cloneManifest(t, man)
		mut.SDK.Build = absentBuild
		got := readSelectionManifestFile(t, writeMutatedManifest(t, mut))
		_, reads, err := verifySelection(got)
		if err == nil {
			t.Fatal("the absent build did not refuse; this tooth never applied")
		}
		// An error alone is the outcome of BOTH orders. Only the read count
		// separates refusing first from hashing first and refusing after.
		if reads != 0 {
			t.Fatalf("the refusal opened %d files; identity must be settled before any byte of content is read", reads)
		}
		// And the control: the same call on the unmutated manifest must read
		// something, or a count of zero above would mean nothing.
		if _, reads, err := verifySelection(man); err != nil || reads == 0 {
			t.Fatalf("unmutated verify read %d files (err=%v); the read counter is not wired to the content half", reads, err)
		}
	})

	t.Run("a build match still compares the content digest", func(t *testing.T) {
		// The build matches and the frozen hash does not. If this passes,
		// the gate has been reduced to trusting metadata, which is exactly
		// the reading this shape must not permit.
		mut := cloneManifest(t, man)
		ck := scenarioByID(t, mut, "CK-F0-1")
		ck.InterfaceSHA256 = strings.Repeat("0", 64)
		got := readSelectionManifestFile(t, writeMutatedManifest(t, mut))
		root, reads, err := verifySelection(got)
		if root != frozen {
			t.Fatalf("resolved to %s, want %s; this tooth needs the build to MATCH", root, frozen)
		}
		if err == nil {
			t.Fatal("a matching build with a disagreeing interface hash left the gate green")
		}
		if reads == 0 {
			t.Fatal("the gate failed without reading anything; that is a refusal, not a digest comparison")
		}
	})

	second, secondErr := secondSDK(man)

	t.Run("an SDK with a different build is refused, whatever it is pinned at", func(t *testing.T) {
		if secondErr != nil {
			t.Skipf("this tooth needs a second SDK: %v", secondErr)
		}
		mut := cloneManifest(t, man)
		mut.SDK.Path = second.root
		mut.SDK.Version = second.version
		mut.SDK.Build = second.build
		got := readSelectionManifestFile(t, writeMutatedManifest(t, mut))
		root, reads, err := verifySelection(got)
		if err == nil {
			t.Fatalf("verifying against %s left the gate green; the frozen hashes belong to %s", second, frozen)
		}
		if root != second.root {
			t.Fatalf("a coherent pin at %s resolved to %s instead", second, root)
		}
		// Present and disagreeing: the SDK resolved, so this stays in the
		// failure channel. A skip here would be the gate going quiet on the
		// one case it exists to catch.
		if reads == 0 {
			t.Fatalf("verifying %s refused before reading; a resolvable wrong SDK must FAIL, not skip", second)
		}
	})
}
