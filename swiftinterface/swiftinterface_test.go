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

func TestClassifyRefusesFloatAndVector(t *testing.T) {
	// swiftcall writes general-purpose registers only, so anything routed
	// to v0-v7 must be refused rather than bound. A bound one would read a
	// stale register and return a plausible wrong number.
	tests := []struct {
		name string
		decl Decl
		want Verdict
	}{
		{"doubleParam", Decl{Params: []Param{{Type: "Double"}}}, VerdictUnsupportedType},
		{"floatParam", Decl{Params: []Param{{Type: "Float"}}}, VerdictUnsupportedType},
		{"cgFloatParam", Decl{Params: []Param{{Type: "CoreGraphics.CGFloat"}}}, VerdictUnsupportedType},
		{"optionalDouble", Decl{Params: []Param{{Type: "Double?"}}}, VerdictUnsupportedType},
		{"simdParam", Decl{Params: []Param{{Type: "SIMD4<Float>"}}}, VerdictUnsupportedType},
		{"mixedParams", Decl{Params: []Param{{Type: "Int"}, {Type: "Double"}}}, VerdictUnsupportedType},
		{"doubleResult", Decl{Results: []string{"Double"}}, VerdictUnsupportedType},
		{"intOnly", Decl{Params: []Param{{Type: "Int"}}, Results: []string{"Int"}}, VerdictDirect},
		{"stringOnly", Decl{Params: []Param{{Type: "String"}}}, VerdictDirect},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := tt.decl
			Classify(&d, 0)
			if d.Verdict != tt.want {
				t.Errorf("Verdict = %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
		})
	}
}
