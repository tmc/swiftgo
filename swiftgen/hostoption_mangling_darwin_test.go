//go:build darwin && arm64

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

func TestFoundationHostDisplayOptionNestedNominalKinds(t *testing.T) {
	path := foundationInterfacePath(t)
	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var target swiftinterface.Decl
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		d.Module = "Foundation"
		swiftinterface.Classify(d, 0)
		if d.Kind == swiftinterface.KindFunc && d.ParentType == "URL.FormatStyle.HostDisplayOption" && d.Name == "omitSpecificSubdomains" && len(d.Params) == 2 {
			target = *d
		}
	}
	if target.Name == "" {
		t.Fatal("missing two-argument HostDisplayOption constructor")
	}
	g := &Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: parsed.Decls, Probe: resolveAll}
	b, why := g.bindStaticMethod(&target)
	if why != "" {
		t.Fatalf("nested static constructor refused: %s", why)
	}
	if b.Symbol != "$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV22omitSpecificSubdomains_017includeMultiLevelJ0AGShySSG_SbtFZ" {
		t.Fatalf("symbol=%q", b.Symbol)
	}
	if b.GoName != "URLFormatStyleHostDisplayOptionOmitSpecificSubdomains" {
		t.Fatalf("GoName=%q", b.GoName)
	}
	// The Swift oracle confirms that the selected overload is callable and
	// distinguishes its Bool argument; this is independent of symbol assembly.
	if err := runSwiftHostDisplayOptionOracle(t); err != nil {
		t.Fatal(err)
	}
}

func runSwiftHostDisplayOptionOracle(t *testing.T) error {
	t.Helper()
	source := `import Foundation
let a = URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains(["example.com"], includeMultiLevelSubdomains: false)
let b = URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains(["example.com"], includeMultiLevelSubdomains: true)
print(a == b)
`
	dir := t.TempDir()
	src := filepath.Join(dir, "main.swift")
	bin := filepath.Join(dir, "oracle")
	if err := os.WriteFile(src, []byte(source), 0600); err != nil {
		return err
	}
	if out, err := exec.Command("swiftc", src, "-o", bin).CombinedOutput(); err != nil {
		return fmt.Errorf("swiftc: %v: %s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		return fmt.Errorf("oracle: %v: %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "false" {
		return fmt.Errorf("oracle output %q, want false", out)
	}
	return nil
}
