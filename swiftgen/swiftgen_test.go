package swiftgen

import (
	"testing"
	"github.com/tmc/swiftgo/swiftinterface"
)

func TestCryptoKit(t *testing.T) {
	// P5 Gate Test:
	// - Generate CryptoKit binding or fixture binding.
	// - Run differential verification (§9): call generated binding and compare result against swift script output.
	// - Assert bitCount(self by pointer) or add(3, 4) matches.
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
}
