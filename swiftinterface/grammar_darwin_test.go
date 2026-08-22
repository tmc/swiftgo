package swiftinterface_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestHeaderStatesThePrinterItUsed makes the compiler on this host print a
// qualified name and checks that the grammar selected from the file's own
// swift-compiler-version line is the grammar the file is written in.
//
// This is the measurement the whole gate rests on, and it is the one that
// cannot be replaced by a checked-in fixture: it fails on the first toolchain
// whose printer changes without the language version changing, which is the
// only way version selection can be wrong. The extension subject is used
// because it is where the flip was first measured — 6.3.3 prints
// "extension qq.QBox : qq.QTag" and 6.4 prints "extension qq::QBox : qq::QTag"
// from identical source with identical flags.
func TestHeaderStatesThePrinterItUsed(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "GramProbe.swift")
	const source = `public protocol QTag {}
public struct QBox { public init() {} }
extension QBox { public func tagged() -> Swift.Int { 2 } }
extension QBox : QTag {}
public func qq(_ b: QBox) -> Swift.Int { 1 }
`
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	iface := filepath.Join(dir, "GramProbe.swiftinterface")
	cmd := exec.Command("swiftc",
		"-language-mode", "5",
		"-emit-library", "-enable-library-evolution", "-module-name", "GramProbe",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "GramProbe.swiftmodule"),
		"-emit-module-interface", "-emit-module-interface-path", iface,
		"-o", filepath.Join(dir, "libGramProbe.dylib"), src)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, b)
	}
	text, err := os.ReadFile(iface)
	if err != nil {
		t.Fatal(err)
	}
	f, err := swiftinterface.ParseModuleFile(iface, "GramProbe")
	if err != nil {
		t.Fatal(err)
	}

	// Every interface swiftc emits states its printer. There is no
	// fallback path on a real file.
	if f.Grammar.Fallback != "" {
		t.Fatalf("swiftc emitted an interface with no language version: %v", f.Grammar)
	}
	if f.Grammar.Separator == "" {
		t.Fatalf("grammar %v selected no separator", f.Grammar)
	}

	// The line the flip was measured on. Find it in this host's output and
	// check it is spelled the way the header says it is.
	var ext string
	for _, line := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "extension ") && strings.Contains(line, "QBox") {
			ext = strings.TrimSpace(line)
			break
		}
	}
	if ext == "" {
		t.Fatalf("no extension of QBox in the emitted interface:\n%s", text)
	}
	hasDouble := strings.Contains(ext, "GramProbe::QBox")
	hasDotted := strings.Contains(ext, "GramProbe.QBox")
	switch f.Grammar.Separator {
	case "::":
		if !hasDouble {
			t.Errorf("%s states %v but printed %q", iface, f.Grammar, ext)
		}
	case ".":
		if !hasDotted || hasDouble {
			t.Errorf("%s states %v but printed %q", iface, f.Grammar, ext)
		}
	}

	// Whichever printer ran, the parse is the same. A separator that
	// reached a declaration would show here as a scope name of "GramProbe".
	var found bool
	for _, d := range f.Decls {
		if d.Scope != swiftinterface.ScopeExtension {
			continue
		}
		found = true
		if d.ExtensionNominal != "QBox" || d.ExtensionModule != "GramProbe" {
			t.Errorf("extension provenance = %s / %s, want GramProbe / QBox (from %q)", d.ExtensionModule, d.ExtensionNominal, ext)
		}
	}
	for _, d := range f.Decls {
		if d.Name == "qq" {
			if len(d.Params) != 1 || d.Params[0].Type != "GramProbe.QBox" {
				t.Errorf("qq params = %+v, want one GramProbe.QBox", d.Params)
			}
			if strings.Join(d.Results, ",") != "Swift.Int" {
				t.Errorf("qq results = %q, want Swift.Int", d.Results)
			}
		}
	}
	if !found {
		t.Errorf("no extension declaration was parsed out of %s", iface)
	}

	req := swiftinterface.Requirements{Architecture: "arm64", Platform: "macosx", Module: "GramProbe"}
	if err := f.Header.Validate(req); err != nil {
		t.Errorf("Validate refused the interface this host's swiftc emitted: %v", err)
	}
}

// TestSDKInterfacesAllStateAVersion holds the claim the fallback rests on: it
// is not the normal path. If a shipped interface ever omits the line, this
// says so by name rather than letting accept-both cover for it.
func TestSDKInterfacesAllStateAVersion(t *testing.T) {
	sdk := os.Getenv("SDKROOT")
	if sdk == "" {
		out, err := exec.Command("xcrun", "--show-sdk-path").Output()
		if err != nil {
			t.Skip("no SDK: ", err)
		}
		sdk = strings.TrimSpace(string(out))
	}
	var paths []string
	for _, root := range []string{"System/Library/Frameworks", "System/Library/SubFrameworks"} {
		filepath.Walk(filepath.Join(sdk, root), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			if strings.HasSuffix(p, "arm64e-apple-macos.swiftinterface") {
				paths = append(paths, p)
			}
			return nil
		})
	}
	if len(paths) == 0 {
		t.Skip("no arm64e interfaces under ", sdk)
	}
	seen := map[string]int{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var h swiftinterface.Header
		f, err := swiftinterface.Parse(strings.NewReader(headerLines(string(b))), "")
		if err != nil {
			t.Fatal(err)
		}
		h = f.Header
		g := swiftinterface.SelectGrammar(h.CompilerVersion)
		if g.Fallback != "" {
			t.Errorf("%s: %s", p, g.Fallback)
			continue
		}
		seen[g.String()]++
	}
	if len(seen) != 1 {
		t.Errorf("the SDK's interfaces were printed by more than one grammar: %v", seen)
	}
	t.Logf("%d arm64e interfaces under %s: %v", len(paths), sdk, seen)
}

// headerLines is the comment block at the top of an interface, which is all
// this test reads. Parsing the declarations of 300 SDK interfaces would measure
// the parser, not the headers.
func headerLines(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "//") {
			break
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}
