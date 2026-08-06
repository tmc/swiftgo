package swiftgen

import (
	"go/parser"
	"go/token"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestCryptoKit(t *testing.T) {
	gen := Generator{
		Module: "CryptoKit",
		Decls: []swiftinterface.Decl{
			{Name: "add", Verdict: swiftinterface.VerdictDirect, Kind: swiftinterface.KindFunc},
		},
	}
	out, err := gen.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("expected generated files")
	}

	// Parse generated files to ensure syntactically valid Go code
	fset := token.NewFileSet()
	for name, content := range out {
		_, err := parser.ParseFile(fset, name, content, parser.AllErrors)
		if err != nil {
			t.Fatalf("failed to parse generated file %s: %v\nContent:\n%s", name, err, string(content))
		}
	}
}
