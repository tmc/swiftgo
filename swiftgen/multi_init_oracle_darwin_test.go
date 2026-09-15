//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestMultiInitializerDifferentialAndPolarityOracle tests multi-initializer support
// on resilient structs, ensuring that:
//  1. Overloaded initializers (init(left: Int), init(right: Int)) emit distinct constructors
//     (NewOverloadFixtureWithLeft, NewOverloadFixtureWithRight) and evaluate to asymmetric values.
//  2. Collision initializers (init(value: Int), init(value: String)) disambiguate to
//     NewCollisionFixtureWithValueInt and NewCollisionFixtureWithValueString with asymmetric values.
//  3. GREEN arm: Differential testing against compiled Swift library passes.
//  4. RED arm 1 (Cross-wiring overload): Swapping left/right constructor plans fails differential testing.
//  5. RED arm 2 (Cross-wiring collision): Swapping Int/String constructor plans fails differential testing.
func TestMultiInitializerDifferentialAndPolarityOracle(t *testing.T) {
	swiftSrc := `
import Foundation

public struct OverloadFixture {
    public var value: Int

    public init(left: Int) {
        self.value = left * 10
    }

    public init(right: Int) {
        self.value = right * 100
    }
}

public struct CollisionFixture {
    public var value: Int

    public init(value: Int) {
        self.value = value * 3
    }

    public init(value: String) {
        self.value = value.utf8.count + 100
    }
}
`

	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))

	tmpdir := t.TempDir()
	srcPath := filepath.Join(tmpdir, "MultiInit.swift")
	if err := os.WriteFile(srcPath, []byte(swiftSrc), 0644); err != nil {
		t.Fatal(err)
	}

	dylibPath := filepath.Join(tmpdir, "libMultiInit.dylib")
	ifacePath := filepath.Join(tmpdir, "MultiInit.swiftinterface")
	moduleDir := filepath.Join(tmpdir, "MultiInit.swiftmodule")
	if err := os.MkdirAll(moduleDir, 0755); err != nil {
		t.Fatal(err)
	}
	archIface := filepath.Join(moduleDir, "arm64-apple-macos.swiftinterface")

	cmd := exec.Command("swiftc",
		"-emit-library",
		"-emit-module",
		"-emit-module-interface-path", ifacePath,
		"-enable-library-evolution",
		"-module-name", "MultiInit",
		"-sdk", sdk,
		"-o", dylibPath,
		srcPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc build failed: %v\n%s", err, string(out))
	}

	ifaceBytes, err := os.ReadFile(ifacePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archIface, ifaceBytes, 0644); err != nil {
		t.Fatal(err)
	}

	parsed, err := swiftinterface.ParseModuleFile(archIface, "MultiInit")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "MultiInit"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}

	probe, err := ProbeImage(dylibPath)
	if err != nil {
		t.Fatal(err)
	}

	g := Generator{
		Module:       "MultiInit",
		Library:      dylibPath,
		Interface:    archIface,
		Header:       parsed.Header,
		MinimumMacOS: "26.0",
		Decls:        parsed.Decls,
		Protocols:    parsed.Protocols,
		Typealiases:  parsed.Typealiases,
		Probe:        probe,
		SwiftFlags:   []string{"-I", tmpdir, "-L", tmpdir, "-lMultiInit"},
	}

	res, err := g.Generate()
	if err != nil {
		t.Fatalf("g.Generate() failed: %v", err)
	}

	genDir := filepath.Join(tmpdir, "multiinitgen")
	if err := os.MkdirAll(genDir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0644); err != nil {
			t.Fatal(err)
		}
	}

	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod := fmt.Sprintf("module multiinitgen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)

	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	goSumPath := filepath.Join(root, "go.sum")
	if sumBytes, err := os.ReadFile(goSumPath); err == nil {
		if err := os.WriteFile(filepath.Join(genDir, "go.sum"), sumBytes, 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Prepare an explicit go test differential driver
	testDriver := `package multiinit_test

import (
	"testing"
	"multiinitgen"
)

func TestDifferential(t *testing.T) {
	lib, err := multiinit.Open("` + dylibPath + `")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer lib.Close()

	// 1. Test OverloadFixture
	oLeft, err := lib.NewOverloadFixtureWithLeft(5)
	if err != nil {
		t.Fatalf("NewOverloadFixtureWithLeft failed: %v", err)
	}
	defer oLeft.Close()
	gotLeft, err := oLeft.Value()
	if err != nil {
		t.Fatalf("oLeft.Value() failed: %v", err)
	}
	if gotLeft != 50 {
		t.Fatalf("gotLeft = %d, want 50 (5 * 10)", gotLeft)
	}

	oRight, err := lib.NewOverloadFixtureWithRight(5)
	if err != nil {
		t.Fatalf("NewOverloadFixtureWithRight failed: %v", err)
	}
	defer oRight.Close()
	gotRight, err := oRight.Value()
	if err != nil {
		t.Fatalf("oRight.Value() failed: %v", err)
	}
	if gotRight != 500 {
		t.Fatalf("gotRight = %d, want 500 (5 * 100)", gotRight)
	}

	// 2. Test CollisionFixture
	cInt, err := lib.NewCollisionFixtureWithValueInt(5)
	if err != nil {
		t.Fatalf("NewCollisionFixtureWithValueInt failed: %v", err)
	}
	defer cInt.Close()
	gotInt, err := cInt.Value()
	if err != nil {
		t.Fatalf("cInt.Value() failed: %v", err)
	}
	if gotInt != 15 {
		t.Fatalf("gotInt = %d, want 15 (5 * 3)", gotInt)
	}

	cStr, err := lib.NewCollisionFixtureWithValueString("hello")
	if err != nil {
		t.Fatalf("NewCollisionFixtureWithValueString failed: %v", err)
	}
	defer cStr.Close()
	gotStr, err := cStr.Value()
	if err != nil {
		t.Fatalf("cStr.Value() failed: %v", err)
	}
	if gotStr != 105 {
		t.Fatalf("gotStr = %d, want 105 (len(\"hello\") + 100)", gotStr)
	}
}
`
	if err := os.WriteFile(filepath.Join(genDir, "driver_test.go"), []byte(testDriver), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Run GREEN arm
	goTestCmd := exec.Command("go", "test", "-timeout=900s", "-v", ".")
	goTestCmd.Dir = genDir
	goTestCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := goTestCmd.CombinedOutput(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, string(out))
	}
	t.Logf("GREEN arm passed: all overloaded and collision constructors evaluated to expected values")

	// 2. Run RED arm 1: Cross-wire overload initializers (swap left and right symbols)
	genGoPath := filepath.Join(genDir, "multiinit.gen.go")
	originalGen, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}

	origStr := string(originalGen)
	// Mutate constructor plans: swap the symbols between planNewOverloadFixtureWithLeft and planNewOverloadFixtureWithRight
	leftSym := "$s9MultiInit15OverloadFixtureV4leftACSi_tcfC"
	rightSym := "$s9MultiInit15OverloadFixtureV5rightACSi_tcfC"
	mutatedOverload := strings.Replace(origStr, leftSym, "TEMP_SYM", 1)
	mutatedOverload = strings.Replace(mutatedOverload, rightSym, leftSym, 1)
	mutatedOverload = strings.Replace(mutatedOverload, "TEMP_SYM", rightSym, 1)

	if err := os.WriteFile(genGoPath, []byte(mutatedOverload), 0644); err != nil {
		t.Fatal(err)
	}
	goTestCmd = exec.Command("go", "test", "-timeout=900s", "-v", ".")
	goTestCmd.Dir = genDir
	goTestCmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := goTestCmd.CombinedOutput()
	if err == nil {
		t.Fatalf("RED arm 1 (Overload cross-wire) failed to fail: output:\n%s", string(out))
	}
	if !strings.Contains(string(out), "gotLeft = 500, want 50") && !strings.Contains(string(out), "gotRight = 50, want 500") {
		t.Fatalf("RED arm 1 failed with unexpected message:\n%s", string(out))
	}
	t.Logf("RED arm 1 (Overload cross-wire) successfully caught by oracle: %s", strings.TrimSpace(string(out)))

	// 3. Run RED arm 2: Cross-wire collision initializers (swap Int and String symbols)
	intSym := "$s9MultiInit16CollisionFixtureV5valueACSi_tcfC"
	strSym := "$s9MultiInit16CollisionFixtureV5valueACSS_tcfC"
	mutatedCollision := strings.Replace(origStr, intSym, "TEMP_SYM", 1)
	mutatedCollision = strings.Replace(mutatedCollision, strSym, intSym, 1)
	mutatedCollision = strings.Replace(mutatedCollision, "TEMP_SYM", strSym, 1)

	if err := os.WriteFile(genGoPath, []byte(mutatedCollision), 0644); err != nil {
		t.Fatal(err)
	}
	goTestCmd = exec.Command("go", "test", "-timeout=900s", "-v", ".")
	goTestCmd.Dir = genDir
	goTestCmd.Env = append(os.Environ(), "GOWORK=off")
	out, err = goTestCmd.CombinedOutput()
	if err == nil {
		t.Fatalf("RED arm 2 (Collision cross-wire) failed to fail: output:\n%s", string(out))
	}
	t.Logf("RED arm 2 (Collision cross-wire) successfully caught by oracle")

	// Restore original
	_ = os.WriteFile(genGoPath, originalGen, 0644)
}
