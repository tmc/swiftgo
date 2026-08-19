//go:build darwin

package swiftgen

// F0 selection gate: the frozen selection manifest (testdata/f0/f0-selection.json)
// records one CryptoKit and one CoreML scenario selected from one pinned SDK.
// The manifest names that SDK by absolute path and version; the gate resolves
// exactly it and never falls back to whatever xcrun selects, because the frozen
// hashes belong to that SDK alone. A host without it is a named refusal (skip),
// not a failure.
// The gate reads the manifest and the pinned SDK back from disk and requires the
// declaration closure, interface hash, ObjC header selectors, model asset,
// oracle program/output, and expected identity to agree. The mutation teeth
// then prove the readback bites: each tooth changes one input declaration, one
// SDK interface hash, the model or hash vector, or the expected identity on a
// scratch copy and requires the readback to go RED before any generation.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// f0ManifestPath is the checked-in frozen F0 selection. The gate reads it
// back from disk rather than from an in-memory result, so a stale or missing
// file is a failure, not a skipped check.
const f0ManifestPath = "testdata/f0/f0-selection.json"

type f0Manifest struct {
	SchemaVersion int          `json:"schema_version"`
	SDK           f0SDK        `json:"sdk"`
	Scenarios     []f0Scenario `json:"scenarios"`
}

type f0SDK struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

type f0Scenario struct {
	ID                 string       `json:"id"`
	Module             string       `json:"module"`
	Name               string       `json:"name"`
	ModuleTotal        int          `json:"module_total"`
	InterfaceRelative  string       `json:"interface_relative"`
	InterfaceSHA256    string       `json:"interface_sha256"`
	ClosureDenominator int          `json:"closure_denominator"`
	Closure            []f0Decl     `json:"closure"`
	Anchors            []f0Anchor   `json:"anchors"`
	ObjCSelectors      []f0Selector `json:"objc_selectors"`
	Headers            []f0Header   `json:"headers"`
	Model              *f0Model     `json:"model"`
	Oracle             f0Oracle     `json:"oracle"`
}

type f0Decl struct {
	Index    int    `json:"index"`
	Identity string `json:"identity"`
}

type f0Anchor struct {
	InterfaceLine int    `json:"interface_line"`
	Needle        string `json:"needle"`
	Kind          string `json:"kind"`
	Note          string `json:"note"`
}

type f0Selector struct {
	Class    string `json:"class"`
	Selector string `json:"selector"`
	Header   string `json:"header"`
	Line     int    `json:"line"`
	Needle   string `json:"needle"`
}

type f0Header struct {
	RelativePath string `json:"relative_path"`
	SHA256       string `json:"sha256"`
}

type f0Model struct {
	Relative string `json:"relative"`
	SHA256   string `json:"sha256"`
}

type f0Oracle struct {
	Program          string `json:"program"`
	ProgramSHA256    string `json:"program_sha256"`
	Output           string `json:"output"`
	OutputSHA256     string `json:"output_sha256"`
	ExpectedIdentity string `json:"expected_identity"`
}

// f0CheckArgs carries the inputs a readback run checks. Empty overrides fall
// back to the manifest's frozen paths resolved against the discovered SDK,
// so a tooth can substitute one scratch copy while everything else stays
// frozen.
type f0CheckArgs struct {
	man         f0Manifest
	sdkRoot     string
	ifacePaths  map[string]string // module -> interface file
	headerPaths map[string]string // header relative path -> file
	modelPath   string
}

// readF0Manifest loads the frozen selection from disk.
func readF0Manifest(t *testing.T) f0Manifest {
	t.Helper()
	return readF0ManifestFile(t, f0ManifestPath)
}

// readF0ManifestFile loads a selection manifest from path. The teeth point it
// at a mutated scratch copy so the mutation is read back from disk rather than
// applied to an in-memory value.
func readF0ManifestFile(t *testing.T, path string) f0Manifest {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read F0 selection manifest: %v", err)
	}
	var man f0Manifest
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

// resolveF0SDK returns the SDK root the manifest was frozen against. The
// manifest pins the SDK by absolute path and version; the resolver requires
// both to hold on this host and never falls back to whatever xcrun selects,
// because the frozen interface hashes belong to that one SDK. A resolution
// failure is a named refusal, not a verification failure: the gate skips.
func resolveF0SDK(man f0Manifest) (string, error) {
	root := man.SDK.Path
	if root == "" {
		return "", fmt.Errorf("manifest pins no sdk.path")
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("pinned SDK %s (version %s) is not present; xcrun selects %s", root, man.SDK.Version, xcrunSDKRoot())
	}
	version, err := sdkSettingsVersion(root)
	if err != nil {
		return "", fmt.Errorf("pinned SDK %s: %w", root, err)
	}
	if version != man.SDK.Version {
		return "", fmt.Errorf("pinned SDK %s reports version %s, manifest froze version %s", root, version, man.SDK.Version)
	}
	return root, nil
}

// f0SDKRoot resolves the pinned SDK or skips with a named refusal. A host
// without the frozen SDK cannot verify the freeze; that is a missing
// toolchain, not a regression, so it must neither pass silently nor fail.
func f0SDKRoot(t *testing.T, man f0Manifest) string {
	t.Helper()
	root, err := resolveF0SDK(man)
	if err != nil {
		t.Skipf("F0 pinned SDK unavailable: %v", err)
	}
	return root
}

// f0SDKSearchGlobs are the places a macOS SDK is installed. They are globs
// rather than one path because a host carries as many as it has Xcodes.
var f0SDKSearchGlobs = []string{
	"/Applications/Xcode*.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/*.sdk",
	"/Library/Developer/CommandLineTools/SDKs/*.sdk",
}

// f0SecondSDK finds an SDK on this host whose version differs from the one the
// manifest froze, for the teeth that need somewhere else to point the pin.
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
// Symlinked duplicates resolve to one entry: MacOSX.sdk is usually
// MacOSX27.0.sdk under another name, and pointing the pin at the SDK it
// already names would prove nothing.
func f0SecondSDK(man f0Manifest) (root, version string, err error) {
	var searched []string
	seen := make(map[string]bool)
	var best, bestVersion string
	for _, glob := range f0SDKSearchGlobs {
		matches, _ := filepath.Glob(glob)
		sort.Strings(matches)
		for _, cand := range matches {
			real, err := filepath.EvalSymlinks(cand)
			if err != nil || seen[real] {
				continue
			}
			seen[real] = true
			v, err := sdkSettingsVersion(cand)
			if err != nil {
				continue
			}
			searched = append(searched, fmt.Sprintf("%s (%s)", cand, v))
			if v == man.SDK.Version {
				continue
			}
			if best == "" {
				best, bestVersion = cand, v
			}
			if _, err := os.Stat(filepath.Join(cand, man.Scenarios[0].InterfaceRelative)); err == nil {
				return cand, v, nil
			}
		}
	}
	if best != "" {
		return best, bestVersion, nil
	}
	return "", "", fmt.Errorf("no SDK on this host reports a version other than the frozen %s; searched %s",
		man.SDK.Version, strings.Join(searched, ", "))
}

func f0ScenarioByID(t *testing.T, man f0Manifest, id string) *f0Scenario {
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
func cloneManifest(t *testing.T, man f0Manifest) f0Manifest {
	t.Helper()
	data, err := json.Marshal(man)
	if err != nil {
		t.Fatalf("clone manifest: %v", err)
	}
	var out f0Manifest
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

func checkFileSHA256(path, want, label string) error {
	data, err := os.ReadFile(path)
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

// checkF0Selection is the selection readback. It fails on the first
// divergence: a changed module total, a closure declaration at the wrong
// index or with the wrong identity, a missing interface anchor, a header
// hash or selector change, a model or oracle asset hash change, or a missing
// expected identity. It runs before generation; in F0 no generation of these
// modules exists because the interface header is refused.
func checkF0Selection(args f0CheckArgs) error {
	for i := range args.man.Scenarios {
		s := &args.man.Scenarios[i]
		iface := args.ifacePaths[s.Module]
		if iface == "" {
			iface = filepath.Join(args.sdkRoot, s.InterfaceRelative)
		}
		if err := checkFileSHA256(iface, s.InterfaceSHA256, s.ID+" interface"); err != nil {
			return err
		}
		decls, err := parseInterface(iface, s.Module)
		if err != nil {
			return fmt.Errorf("%s: parse interface: %w", s.ID, err)
		}
		if len(decls) != s.ModuleTotal {
			return fmt.Errorf("%s: module total: got %d, want %d", s.ID, len(decls), s.ModuleTotal)
		}
		for _, d := range s.Closure {
			if d.Index < 0 || d.Index >= len(decls) {
				return fmt.Errorf("%s: closure declaration %q at index %d is out of range", s.ID, d.Identity, d.Index)
			}
			if got := declIdentity(&decls[d.Index]); got != d.Identity {
				return fmt.Errorf("%s: closure declaration at index %d: got identity %q, want %q", s.ID, d.Index, got, d.Identity)
			}
		}
		raw, err := os.ReadFile(iface)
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
			if err := checkFileSHA256(p, h.SHA256, s.ID+" header "+h.RelativePath); err != nil {
				return err
			}
			data, err := os.ReadFile(p)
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
			if err := checkFileSHA256(mp, s.Model.SHA256, s.ID+" model"); err != nil {
				return err
			}
		}
		program := s.Oracle.Program
		if !filepath.IsAbs(program) {
			program = repoPath(program)
		}
		if err := checkFileSHA256(program, s.Oracle.ProgramSHA256, s.ID+" oracle program"); err != nil {
			return err
		}
		output := s.Oracle.Output
		if !filepath.IsAbs(output) {
			output = repoPath(output)
		}
		if err := checkFileSHA256(output, s.Oracle.OutputSHA256, s.ID+" oracle output"); err != nil {
			return err
		}
		out, err := os.ReadFile(output)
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

// TestF0SelectionGate is the F0 gate: the frozen manifest and the live SDK
// both read back from disk must agree on every frozen fact.
func TestF0SelectionGate(t *testing.T) {
	man := readF0Manifest(t)
	args := f0CheckArgs{man: man, sdkRoot: f0SDKRoot(t, man)}
	if err := checkF0Selection(args); err != nil {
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
	man := readF0Manifest(t)
	live := f0CheckArgs{man: man, sdkRoot: f0SDKRoot(t, man)}
	if err := checkF0Selection(live); err != nil {
		t.Fatalf("live selection RED before teeth: %v", err)
	}

	t.Run("change input declaration (CryptoKit swiftinterface)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := f0ScenarioByID(t, args.man, "CK-F0-1")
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
		if err := checkF0Selection(args); err == nil {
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
		if err := checkF0Selection(args); err == nil {
			t.Fatal("renaming predictionFromFeatures in the header left the readback green")
		}
	})

	t.Run("SDK interface hash (CryptoKit)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := f0ScenarioByID(t, args.man, "CK-F0-1")
		if ck.InterfaceSHA256 == "" {
			t.Fatal("CryptoKit interface hash is empty; this tooth never applied")
		}
		ck.InterfaceSHA256 = strings.Repeat("0", 64)
		if err := checkF0Selection(args); err == nil {
			t.Fatal("changing the frozen CryptoKit interface hash left the readback green")
		}
	})

	t.Run("SDK interface hash (CoreML)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ml := f0ScenarioByID(t, args.man, "ML-F0-1")
		if ml.InterfaceSHA256 == "" {
			t.Fatal("CoreML interface hash is empty; this tooth never applied")
		}
		ml.InterfaceSHA256 = strings.Repeat("0", 64)
		if err := checkF0Selection(args); err == nil {
			t.Fatal("changing the frozen CoreML interface hash left the readback green")
		}
	})

	t.Run("model hash (CoreML asset)", func(t *testing.T) {
		ml := f0ScenarioByID(t, man, "ML-F0-1")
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
		if err := checkF0Selection(args); err == nil {
			t.Fatal("corrupting the model asset left the readback green")
		}
	})

	t.Run("oracle output hash vector (CryptoKit)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := f0ScenarioByID(t, args.man, "CK-F0-1")
		data, err := os.ReadFile(repoPath(ck.Oracle.Output))
		if err != nil {
			t.Fatalf("read CryptoKit oracle output: %v", err)
		}
		if !strings.Contains(string(data), ck.Oracle.ExpectedIdentity) {
			t.Fatal("frozen CryptoKit oracle output lacks its expected identity; this tooth never applied")
		}
		ck.Oracle.Output = writeScratch(t, "f0-cryptokit-oracle-mutated.out", string(data)+"\n")
		if err := checkF0Selection(args); err == nil {
			t.Fatal("changing the oracle output bytes left the readback green")
		}
	})

	t.Run("expected identity (CryptoKit)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ck := f0ScenarioByID(t, args.man, "CK-F0-1")
		if ck.Oracle.ExpectedIdentity == "" {
			t.Fatal("CryptoKit expected identity is empty; this tooth never applied")
		}
		ck.Oracle.ExpectedIdentity = "deadbeefdeadbeef"
		if err := checkF0Selection(args); err == nil {
			t.Fatal("changing the expected identity left the readback green")
		}
	})

	t.Run("expected identity (CoreML)", func(t *testing.T) {
		args := live
		args.man = cloneManifest(t, man)
		ml := f0ScenarioByID(t, args.man, "ML-F0-1")
		if ml.Oracle.ExpectedIdentity == "" {
			t.Fatal("CoreML expected identity is empty; this tooth never applied")
		}
		ml.Oracle.ExpectedIdentity = "x"
		if err := checkF0Selection(args); err == nil {
			t.Fatal("changing the expected identity left the readback green")
		}
	})
}

// writeMutatedManifest writes man to a scratch file and returns the path, so
// a tooth's mutation is read back from disk like any other frozen input.
func writeMutatedManifest(t *testing.T, man f0Manifest) string {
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
	man := readF0Manifest(t)
	frozen := f0SDKRoot(t, man)

	t.Run("unmutated pin resolves to the frozen SDK", func(t *testing.T) {
		got := readF0ManifestFile(t, writeMutatedManifest(t, man))
		root, err := resolveF0SDK(got)
		if err != nil {
			t.Fatalf("unmutated pin refused: %v; this tooth's control never applied", err)
		}
		if root != frozen {
			t.Fatalf("unmutated pin resolved to %s, want %s", root, frozen)
		}
	})

	t.Run("absent pinned SDK path", func(t *testing.T) {
		mut := cloneManifest(t, man)
		if mut.SDK.Path == "" {
			t.Fatal("manifest pins no SDK path; this tooth never applied")
		}
		mut.SDK.Path = filepath.Join(t.TempDir(), "MacOSX-absent.sdk")
		got := readF0ManifestFile(t, writeMutatedManifest(t, mut))
		root, err := resolveF0SDK(got)
		if err == nil {
			t.Fatalf("pointing the pin at an absent SDK resolved to %s instead of refusing", root)
		}
		if root != "" {
			t.Fatalf("refusal still returned an SDK root %q; the pin fell back instead of refusing", root)
		}
	})

	second, secondVersion, secondErr := f0SecondSDK(man)

	t.Run("pinned path present but version disagrees", func(t *testing.T) {
		if secondErr != nil {
			t.Skipf("this tooth needs a second SDK: %v", secondErr)
		}
		mut := cloneManifest(t, man)
		mut.SDK.Path = second // version left at the frozen value
		got := readF0ManifestFile(t, writeMutatedManifest(t, mut))
		root, err := resolveF0SDK(got)
		if err == nil {
			t.Fatalf("pinning %s (version %s) under the frozen version %s resolved to %s instead of refusing",
				second, secondVersion, man.SDK.Version, root)
		}
		if !strings.Contains(err.Error(), "version") {
			t.Fatalf("refusal did not name the version disagreement: %v", err)
		}
	})

	t.Run("coherent pin at the wrong SDK goes RED", func(t *testing.T) {
		if secondErr != nil {
			t.Skipf("this tooth needs a second SDK: %v", secondErr)
		}
		mut := cloneManifest(t, man)
		mut.SDK.Path = second
		mut.SDK.Version = secondVersion
		got := readF0ManifestFile(t, writeMutatedManifest(t, mut))
		root, err := resolveF0SDK(got)
		if err != nil {
			t.Fatalf("coherent pin at %s refused: %v; this tooth never reached the readback", second, err)
		}
		if err := checkF0Selection(f0CheckArgs{man: got, sdkRoot: root}); err == nil {
			t.Fatalf("verifying against %s left the readback green; the frozen hashes belong to %s", second, frozen)
		}
	})
}
