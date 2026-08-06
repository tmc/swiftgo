package swiftinterface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSnippet(t *testing.T) {
	snippet := `
@inlinable public func inlineFunc()
public func asyncFunc() async
public func genericFunc<T>(val: T)
public func manyArgs(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int, h: Int)
public func normalFunc()
`
	decls, err := Parse(strings.NewReader(snippet), "Test")
	if err != nil {
		t.Fatal(err)
	}

	if len(decls) != 5 {
		t.Fatalf("expected 5 decls, got %d", len(decls))
	}
}

func TestClassify(t *testing.T) {
	snippet := `
@inlinable public func inlineFunc()
public func asyncFunc() async
public func genericFunc<T>(val: T)
public func manyArgs(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int, h: Int)
public func normalFunc()
`
	decls, err := Parse(strings.NewReader(snippet), "Test")
	if err != nil {
		t.Fatal(err)
	}

	for i := range decls {
		Classify(&decls[i], 0)
	}

	if decls[0].Verdict != VerdictInlinable {
		t.Errorf("expected %s, got %s", VerdictInlinable, decls[0].Verdict)
	}
	if decls[1].Verdict != VerdictAsync {
		t.Errorf("expected %s, got %s", VerdictAsync, decls[1].Verdict)
	}
	if decls[2].Verdict != VerdictGeneric {
		t.Errorf("expected %s, got %s", VerdictGeneric, decls[2].Verdict)
	}
	if decls[3].Verdict != VerdictUnsupportedShape {
		t.Errorf("expected %s, got %s", VerdictUnsupportedShape, decls[3].Verdict)
	}
	if decls[4].Verdict != VerdictDirect {
		t.Errorf("expected %s, got %s", VerdictDirect, decls[4].Verdict)
	}
}

func TestP4GateSDK(t *testing.T) {
	sdkPath := "/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk/System/Library/Frameworks"
	if _, err := os.Stat(sdkPath); os.IsNotExist(err) {
		t.Skip("macOS SDK not found, skipping P4 gate test")
	}

	count := 0
	err := filepath.Walk(sdkPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(path, ".swiftinterface") {
			count++
			if count == 1 {
				decls, _ := ParseFile(path)
				for i := range decls {
					Classify(&decls[i], 0)
				}
			}
		}
		return nil
	})

	if err != nil {
		t.Fatal(err)
	}
	
	t.Logf("Found %d .swiftinterface files", count)
}
