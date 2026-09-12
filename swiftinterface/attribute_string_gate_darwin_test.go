//go:build darwin

package swiftinterface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// The attribute-string gate.
//
// This is the second family of invented declarations, and the brace-scope gate
// beside it cannot see it: these come out at a KNOWN scope, inside the very
// type whose deprecated member the attribute is talking about.
//
// A .swiftinterface quotes declarations in prose. swiftc prints
//
//	@available(macOS, deprecated: 100000.0, message: "Use init(filePath:directoryHint:relativeTo:) instead")
//	public init(fileURLWithPath path: __shared Swift.String)
//
// and the declaration scan read the first line as well as the second, because
// the attribute-only branch tests for the "init" keyword and found one inside
// the sentence. What it built is not a declaration Foundation declares: its
// single parameter is labelled filePath and typed "directoryHint:relativeTo:",
// the rest of the quoted signature. Measured on the shipped arm64e interfaces
// of macOS 26, before [maskStringLiterals]:
//
//	Foundation   6690 decls, 58 invented (20 on URL alone)
//	SwiftUI      6162 decls, 118 invented
//
// Every one was counted as a declaration and refused as an ambiguous
// initializer, so the refusal census reported work to do on members of URL
// that do not exist.
//
// The property: a parameter type read off a shipped interface is a type. It is
// never empty, and it never ends in a colon — that shape is what is left when a
// label list is read as one. The two are the residue every invented
// declaration in the measured set carries, and no declaration in four shipped
// interfaces carries either.
// Foundation is not in the list: its framework is versioned C and
// [fixture.FindInterface] addresses Versions/A. Its 58 are pinned instead by
// swiftgen's TestInitializerCensus, which asserts the module total.
var attributeStringGateModules = []string{"Foundation", "SwiftUI", "SwiftUICore", "CryptoKit"}

// attributeStringMinimumDecls is the nonzero-population floor, far below the
// smallest measured total (CryptoKit's 617) so that an SDK revision does not
// move it. Without it a parse that returned nothing would satisfy "no
// declaration carries a label-list parameter type" by carrying nothing.
const attributeStringMinimumDecls = 400

// labelListParams returns the parameters whose type cannot be one: empty, or a
// label list left over from a signature quoted in prose.
func labelListParams(decls []Decl) []Decl {
	var out []Decl
	for _, d := range decls {
		for _, p := range d.Params {
			if t := strings.TrimSpace(p.Type); t == "" || strings.HasSuffix(t, ":") {
				out = append(out, d)
				break
			}
		}
	}
	return out
}

func TestAttributeStringGate(t *testing.T) {
	parsedAny := false
	for _, module := range attributeStringGateModules {
		path, searched, ok := fixture.FindInterface(module)
		if !ok {
			fixture.SkipOrFail(t, "%s.swiftinterface unavailable; searched %s", module, strings.Join(searched, " "))
			continue
		}
		parsed, err := ParseModuleFile(path, module)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		parsedAny = true
		t.Logf("%s: %s: %d declarations", module, path, len(parsed.Decls))
		if len(parsed.Decls) < attributeStringMinimumDecls {
			t.Fatalf("%s: parse produced %d declarations, want at least %d; a parse that found nothing cannot witness this property", module, len(parsed.Decls), attributeStringMinimumDecls)
		}
		if bad := labelListParams(parsed.Decls); len(bad) != 0 {
			for i, d := range bad {
				if i == 20 {
					t.Errorf("%s: ... and %d more", module, len(bad)-20)
					break
				}
				t.Errorf("%s: %s %s.%s has parameters %v, which no signature spells", module, d.Kind, d.ParentType, d.Name, d.Params)
			}
			t.Fatalf("%s: %d declarations read out of quoted prose, want 0", module, len(bad))
		}
	}
	if !parsedAny {
		t.Fatal("gate enumerated no interfaces")
	}

	// PLANTED POSITIVE, same run, on a real interface: a gate that stopped
	// reading the file fails here rather than passing by finding nothing.
	// The plant is the exact pair swiftc prints, and it is the deprecated
	// initializer that must survive — the checker must flag the sentence
	// and not the declaration under it.
	t.Run("planted quoted signature", func(t *testing.T) {
		path, _, ok := fixture.FindInterface("CryptoKit")
		if !ok {
			fixture.SkipOrFail(t, "CryptoKit.swiftinterface unavailable")
			return
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		planted := string(src) + "\npublic struct ZzAttributeStringGatePlant {\n" +
			`  @available(macOS, deprecated: 100000.0, message: "Use init(filePath:directoryHint:relativeTo:) instead")` + "\n" +
			"  public init(fileURLWithPath path: Swift.String)\n}\n"
		p := filepath.Join(t.TempDir(), "planted.swiftinterface")
		if err := os.WriteFile(p, []byte(planted), 0o644); err != nil {
			t.Fatal(err)
		}
		parsed, err := ParseModuleFile(p, "CryptoKit")
		if err != nil {
			t.Fatalf("parse planted: %v", err)
		}
		var plant []Decl
		for _, d := range parsed.Decls {
			if d.ParentType == "ZzAttributeStringGatePlant" {
				plant = append(plant, d)
			}
		}
		if len(plant) != 1 {
			for _, d := range plant {
				t.Logf("read %s %s params=%v", d.Kind, d.Name, d.Params)
			}
			t.Fatalf("planted type read %d declarations, want 1", len(plant))
		}
		if len(plant[0].Params) != 1 || plant[0].Params[0].Label != "fileURLWithPath" {
			t.Fatalf("planted initializer read as %v, want one parameter labelled fileURLWithPath", plant[0].Params)
		}
		// The checker itself must fire on the shape, or its zero above
		// is a checker that cannot answer.
		invented := Decl{Kind: KindInit, ParentType: "ZzAttributeStringGatePlant",
			Params: []Param{{Label: "filePath", Type: "directoryHint:relativeTo:"}}}
		if got := labelListParams([]Decl{invented}); len(got) != 1 {
			t.Fatalf("checker found %d on the invented shape, want 1", len(got))
		}
	})
}
