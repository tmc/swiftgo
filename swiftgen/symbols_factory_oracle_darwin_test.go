//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestSymbolsFactoryOracle keeps the native initializer calls while giving
// Swift clients a public spelling for the same default receiver. The controls
// distinguish configuration accessors, but deliberately fail to distinguish
// sibling initializers and default effect hashes. Those are not witnesses.
func TestSymbolsFactoryOracle(t *testing.T) {
	dir := t.TempDir()
	if root := os.Getenv("SWIFTGO_ORACLE_ARTIFACTS"); root != "" {
		var err error
		dir, err = os.MkdirTemp(root, "symbols-")
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("artifacts: %s", dir)
	run := func(name string, env []string, args ...string) ([]byte, error) {
		t.Helper()
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "SWIFT_DETERMINISTIC_HASHING=", "SWIFTGO_SWAP_INIT=", "SWIFTGO_SWAP_SIBLING=", "SWIFTGO_ZERO_RESULT=")
		// An absent hashing variable selects randomized hashing, even if a caller
		// ran the parent under deterministic hashing.
		clean := cmd.Env[:0]
		for _, e := range cmd.Env {
			if !strings.HasPrefix(e, "SWIFT_DETERMINISTIC_HASHING=") {
				clean = append(clean, e)
			}
		}
		cmd.Env = append(clean, env...)
		out, err := cmd.CombinedOutput()
		if e := os.WriteFile(filepath.Join(dir, name+".log"), out, 0644); e != nil {
			t.Fatal(e)
		}
		t.Logf("%s: %v", name, err)
		return out, err
	}
	sdk, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	iface := filepath.Join(strings.TrimSpace(string(sdk)), "System/Library/Frameworks/Symbols.framework/Modules/Symbols.swiftmodule/arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, "Symbols")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	library := "/System/Library/Frameworks/Symbols.framework/Versions/A/Symbols"
	probe, err := ProbeImage(library)
	if err != nil {
		t.Fatal(err)
	}
	req, err := RequirementsFor("Symbols", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{Module: "Symbols", Library: library, Interface: iface, Header: parsed.Header, MinimumMacOS: "26.0", Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases, Probe: probe, Require: &req}
	before, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	g.SwiftReceiverFactories = map[string]string{}
	for _, name := range []string{"Pulse", "Bounce", "VariableColor", "Scale", "Appear", "Disappear", "Replace", "Automatic", "Wiggle", "Rotate", "Breathe", "DrawOn", "DrawOff"} {
		factory := strings.ToLower(name[:1]) + name[1:]
		g.SwiftReceiverFactories[name+"SymbolEffect"] = name + "SymbolEffect." + factory
	}
	after, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.Files["symbols.gen.go"], after.Files["symbols.gen.go"]) {
		t.Fatal("factory changed native binding bytes")
	}
	for name, body := range after.Files {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0644); err != nil {
			t.Fatal(err)
		}
	}
	fixture, err := os.ReadFile("testdata/symbols_configuration_test.go.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "configuration_test.go"), fixture, 0644); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	mod := fmt.Sprintf("module symbolsfixture\n\ngo 1.25.0\n\nrequire github.com/tmc/swiftgo v0.0.0\nreplace github.com/tmc/swiftgo => %s\n", filepath.Dir(cwd))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := run("build", nil, "go", "test", "-mod=mod", "-count=1", "-timeout", "90m", "-c", "-o", "built.test", "."); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, sdk := range []string{"12.0", "26.5"} {
		binary := filepath.Join(dir, "sdk"+sdk+".test")
		if out, err := run("stamp"+sdk, nil, "xcrun", "vtool", "-set-build-version", "macos", "12.0", sdk, "-replace", "-output", binary, "built.test"); err != nil {
			t.Fatalf("stamp: %v\n%s", err, out)
		}
		if out, err := run("sign"+sdk, nil, "codesign", "--force", "--sign", "-", binary); err != nil {
			t.Fatalf("sign: %v\n%s", err, out)
		}
		out, err := run("version"+sdk, nil, "xcrun", "vtool", "-show-build", binary)
		if err != nil || !strings.Contains(string(out), "minos 12.0") || !strings.Contains(string(out), "sdk "+sdk) {
			t.Fatalf("stamp: %v\n%s", err, out)
		}
		for _, arm := range []struct {
			name, test string
			env        []string
			mismatches int
		}{
			{"agreement", "TestConfigurationHashWitnesses", []string{"SWIFT_DETERMINISTIC_HASHING=1"}, 0},
			{"disagreement", "TestConfigurationHashWitnesses", nil, 0},
			{"configuration-swap", "TestConfigurationHashWitnesses", []string{"SWIFT_DETERMINISTIC_HASHING=1", "SWIFTGO_SWAP_SIBLING=1"}, 1},
			{"initializer-swap", "TestConfigurationHashWitnesses", []string{"SWIFT_DETERMINISTIC_HASHING=1", "SWIFTGO_SWAP_INIT=1"}, 0},
			{"effect-swap", "TestEffectHashSiblingSwap", []string{"SWIFT_DETERMINISTIC_HASHING=1"}, 0},
			{"all-hashes-agreement", "TestHashIntoDifferential", []string{"SWIFT_DETERMINISTIC_HASHING=1"}, 0},
			{"all-hashes-disagreement", "TestHashIntoDifferential", nil, 0},
		} {
			out, err := run(sdk+"-"+arm.name, arm.env, binary, "-test.v", "-test.count=1", "-test.timeout=90m", "-test.run=^"+arm.test+"$")
			text := string(out)
			if strings.Count(text, "=== RUN") != 1 || strings.Contains(text, "--- SKIP") || strings.Count(text, "Go = ") != arm.mismatches || (err != nil) != (arm.mismatches != 0) {
				t.Fatalf("%s/%s: %v\n%s", sdk, arm.name, err, out)
			}
		}
	}
}
