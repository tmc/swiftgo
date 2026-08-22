//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// k1EnumStaticSource is a reproduction of the CryptoKit declaration K1 binds:
// a static computed property of an ENUM, declared in a same-module extension
// of that enum rather than in its body.
//
// The module and the types are named as the shipped ones are, because the
// symbol is built from those names and the whole point of the reproduction is
// that the string it produces is the shipped string.
//
// The neighbours are the controls that keep the assertion from being about one
// lucky spelling. SHA256Digest is the STRUCT of the same shape, so the two
// wants below differ in exactly the two letters the question is about -- the
// nominal letter and the result-type letter -- and in nothing else. The enum's
// own body carries the same declaration under a second name, so the claim that
// a same-module extension writes no extension-context component is a
// comparison rather than an assertion.
const k1EnumStaticSource = `
public enum SecureEnclave {
	public static var inBody: Swift.Bool { true }
}
extension SecureEnclave {
	public static var isAvailable: Swift.Bool { true }
}
public struct SHA256Digest {
	public static var byteCount: Swift.Int { 32 }
}
`

// TestK1EnumStaticAgainstCompiler holds the enum-static mangling to the
// compiler's own answer, and holds the enum case against the struct case in
// one binary so the difference between them is read rather than inferred.
//
// The first want below is, byte for byte, the symbol that resolves in the
// shipped CryptoKit on this host and that internal/cryptokit calls. The second
// is the same declaration written in the enum's body: a same-module extension
// carries no extension-context component, so the two forms differ only in the
// property's own name, and that is what admits the extension form on the same
// evidence as the body form. The third is the struct control.
func TestK1EnumStaticAgainstCompiler(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "enclave.swift")
	if err := os.WriteFile(src, []byte(k1EnumStaticSource), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(swiftc, "-language-mode", "5", "-emit-library", "-enable-library-evolution",
		"-module-name", "CryptoKit", "-o", "libCryptoKitRepro.dylib", "enclave.swift")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	byDecl := exportedByDecl(t, filepath.Join(dir, "libCryptoKitRepro.dylib"))

	for _, tt := range []struct {
		decl string
		p    Property
		want string
	}{
		{
			decl: "static CryptoKit.SecureEnclave.isAvailable.getter : Swift.Bool",
			p: Property{Module: "CryptoKit", Nominal: "SecureEnclave", NominalKind: Enum,
				NominalModule: "CryptoKit", Name: "isAvailable", Type: "Swift.Bool", Static: true},
			want: "$s9CryptoKit13SecureEnclaveO11isAvailableSbvgZ",
		},
		{
			decl: "static CryptoKit.SecureEnclave.inBody.getter : Swift.Bool",
			p: Property{Module: "CryptoKit", Nominal: "SecureEnclave", NominalKind: Enum,
				NominalModule: "CryptoKit", Name: "inBody", Type: "Swift.Bool", Static: true},
			want: "$s9CryptoKit13SecureEnclaveO6inBodySbvgZ",
		},
		{
			decl: "static CryptoKit.SHA256Digest.byteCount.getter : Swift.Int",
			p: Property{Module: "CryptoKit", Nominal: "SHA256Digest", NominalKind: Struct,
				NominalModule: "CryptoKit", Name: "byteCount", Type: "Swift.Int", Static: true},
			want: "$s9CryptoKit12SHA256DigestV9byteCountSivgZ",
		},
	} {
		t.Run(tt.decl, func(t *testing.T) {
			want, ok := byDecl[tt.decl]
			if !ok {
				t.Fatalf("the reproduction exported no symbol for %s", tt.decl)
			}
			if want != tt.want {
				t.Errorf("the compiler writes %q where the constant says %q", want, tt.want)
			}
			got, err := MangleAccessor(tt.p, Get)
			if err != nil {
				t.Fatalf("MangleAccessor: %v", err)
			}
			if got != want {
				t.Errorf("MangleAccessor = %q\n              want %q (from the export table)", got, want)
			}
		})
	}

	// The mechanism, not the spelling: an enum cannot be subclassed, so its
	// static member exports a concrete getter and NO dispatch thunk, which
	// is the whole of the reason K1 admits the shape. A thunk here would
	// mean a caller holding the concrete getter was reaching the wrong
	// entry point, exactly as it does for a class var of a non-final class.
	for _, decl := range []string{
		"static CryptoKit.SecureEnclave.isAvailable.getter : Swift.Bool",
		"static CryptoKit.SecureEnclave.inBody.getter : Swift.Bool",
	} {
		if _, thunk := byDecl["dispatch thunk of "+decl]; thunk {
			t.Errorf("%s exports a dispatch thunk, so the concrete getter is not the entry point", decl)
		}
	}

	// The two forms of the same enum static differ in the property's own
	// name and in nothing else. Read off the export table rather than
	// asserted from the constants above, so the claim is the compiler's.
	body, ext := byDecl["static CryptoKit.SecureEnclave.inBody.getter : Swift.Bool"],
		byDecl["static CryptoKit.SecureEnclave.isAvailable.getter : Swift.Bool"]
	const prefix = "$s9CryptoKit13SecureEnclaveO"
	for _, s := range []string{body, ext} {
		if len(s) < len(prefix) || s[:len(prefix)] != prefix {
			t.Fatalf("%q does not begin with the bare nominal context %q, so the extension form "+
				"carries an extension-context component after all", s, prefix)
		}
	}
}
