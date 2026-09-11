//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// defaultArgSource is a resilient module carrying one defaulted parameter of every
// expression kind, plus the three positional cases that decide how the
// generator symbol is numbered.
const defaultArgSource = `
public struct D2Opts {
    public var level: Swift.Int
    public init(level: Swift.Int) { self.level = level }
    public static var ` + "`default`" + `: D2Opts { return D2Opts(level: 77) }
    public static var computed: D2Opts { return D2Opts(level: 88) }
}
public enum D2Mode { case fast, slow }
public struct D2Widget { public var w: Swift.Int; public init() { self.w = 5 } }
public func d2Global() -> Swift.Int { return 909 }

public func d2Mid(_ a: Swift.Int, b: Swift.Int = 5, _ c: Swift.Int) -> Swift.Int { return a &+ b &+ c }
public func d2Last(_ a: Swift.Int, _ b: Swift.Int, c: Swift.Int = 9) -> Swift.Int { return a &+ b &+ c }
public func d2Two(a: Swift.Int = 1, b: Swift.Int, c: Swift.Int = 3, d: Swift.Int) -> Swift.Int { return a &+ b &+ c &+ d }

public func d2Kinds(lit: Swift.Int = 42,
                    opts: D2Opts = .default,
                    mode: D2Mode = .fast,
                    made: D2Widget = D2Widget(),
                    call: Swift.Int = d2Global(),
                    comp: D2Opts = .computed) -> Swift.Int {
    return lit &+ opts.level &+ (mode == .fast ? 1 : 2) &+ made.w &+ call &+ comp.level
}
`

// buildDefaultArgModule compiles defaultArgSource as a resilient module and returns the
// library path, the set of exported symbols and the set of local ones.
func buildDefaultArgModule(t *testing.T) (lib string, exported, local map[string]bool) {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "defaultargs.swift")
	if err := os.WriteFile(src, []byte(defaultArgSource), 0o644); err != nil {
		t.Fatal(err)
	}
	lib = filepath.Join(dir, "libdefaultargs.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "D2", "-swift-version", "5", "-O",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "D2.swiftmodule"),
		"-o", lib, src,
		"-Xlinker", "-install_name", "-Xlinker", lib)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	exported, local = map[string]bool{}, map[string]bool{}
	out, err := exec.Command("nm", "-a", lib).Output()
	if err != nil {
		t.Fatalf("nm -a: %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		name := strings.TrimPrefix(f[2], "_")
		switch f[1] {
		case "T":
			exported[name] = true
		case "t":
			local[name] = true
		}
	}
	return lib, exported, local
}

// TestV1DefaultGeneratorIsLocal gates the two facts the default-argument
// refusal rests on, against the compiler rather than against a table.
//
// One: the generator symbol swiftgen names is the symbol swiftc emitted,
// including the numbering, which is by the parameter's position in the WHOLE
// list and spells position zero fA_ rather than fA0_. A reader who numbered by
// position among the defaulted parameters would name d2Last's generator fA_
// where the compiler emitted fA1_.
//
// Two: it is LOCAL, for every expression kind, so there is nothing in a
// shipped library for a caller to call. That is the fact the refusal states,
// and it is checked twice — once against nm, and once by resolving against the
// real image.
func TestV1DefaultGeneratorIsLocal(t *testing.T) {
	lib, exported, local := buildDefaultArgModule(t)

	// Each row is the declaration's own symbol, the defaulted parameter's
	// position, and the generator symbol swiftc emitted for it.
	for _, tc := range []struct {
		name string
		sym  string
		pos  int
		want string
	}{
		{"middle parameter", "$s2D25d2Mid_1b_S2i_S2itF", 1, "$s2D25d2Mid_1b_S2i_S2itFfA0_"},
		{"last parameter", "$s2D26d2Last__1cS2i_S2itF", 2, "$s2D26d2Last__1cS2i_S2itFfA1_"},
		{"first of two", "$s2D25d2Two1a1b1c1dS2i_S3itF", 0, "$s2D25d2Two1a1b1c1dS2i_S3itFfA_"},
		{"third of two", "$s2D25d2Two1a1b1c1dS2i_S3itF", 2, "$s2D25d2Two1a1b1c1dS2i_S3itFfA1_"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := defaultArgumentGenerator(tc.sym, tc.pos)
			if got != tc.want {
				t.Fatalf("defaultArgumentGenerator = %s, want %s", got, tc.want)
			}
			if !local[got] {
				t.Fatalf("%s is not a local symbol of the library; the whole refusal rests on it being one", got)
			}
			if exported[got] {
				t.Fatalf("%s is exported; then it could be called and the refusal is wrong", got)
			}
		})
	}

	// The six kinds, on one declaration, so the claim covers every
	// expression form and not just the one CoreAI happens to use.
	// The declaration's own symbol is MANGLED here rather than written out,
	// and then gated against nm: a hand-written symbol that happened to be
	// wrong would make every generator below "not local" for a reason that
	// has nothing to do with generators.
	kinds, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module: "D2", Name: "d2Kinds",
		Params: []string{"Swift.Int", "D2.D2Opts", "D2.D2Mode", "D2.D2Widget", "Swift.Int", "D2.D2Opts"},
		Labels: []string{"lit", "opts", "mode", "made", "call", "comp"},
		Result: "Swift.Int",
		TypeKinds: map[string]swiftmangle.Nominal{
			"D2.D2Opts": swiftmangle.Struct, "D2.D2Mode": swiftmangle.Enum, "D2.D2Widget": swiftmangle.Struct,
		},
	})
	if err != nil {
		t.Fatalf("MangleFunc(d2Kinds): %v", err)
	}
	if !exported[kinds] {
		t.Fatalf("%s is not exported by the compiler; the generators below would be named off a symbol that does not exist", kinds)
	}
	found := 0
	for i := 0; i < 6; i++ {
		gen := defaultArgumentGenerator(kinds, i)
		if !local[gen] {
			t.Errorf("generator %d (%s) is not among the library's local symbols", i, gen)
			continue
		}
		if exported[gen] {
			t.Errorf("generator %d (%s) is exported", i, gen)
		}
		found++
	}
	if found != 6 {
		t.Fatalf("named %d of the six generators; if the declaration's own symbol is wrong this test is asserting nothing about generators", found)
	}

	// The second check, on the real image: none of them resolves. nm says
	// what the table of contents holds; dlsym says what a caller can reach,
	// and they are not the same question.
	h, err := dl.Dlopen(lib, dl.RTLD_LAZY)
	if err != nil {
		t.Fatalf("dlopen %s: %v", lib, err)
	}
	defer dl.Dlclose(h)
	// The control, first: a symbol this library really does export
	// resolves, so "nothing resolved" below is a fact about the generators
	// and not about the handle.
	control, err := swiftmangle.MangleAccessor(swiftmangle.Property{
		Module: "D2", Nominal: "D2Opts", NominalKind: swiftmangle.Struct,
		Name: "default", Type: "D2.D2Opts", Static: true,
	}, swiftmangle.Get)
	if err != nil {
		t.Fatal(err)
	}
	if !exported[control] {
		t.Fatalf("%s is not exported; the control for this check is invalid", control)
	}
	if _, err := dl.Dlsym(h, control); err != nil {
		t.Fatalf("the control symbol %s does not resolve: %v", control, err)
	}
	resolved := 0
	for i := 0; i < 6; i++ {
		if _, err := dl.Dlsym(h, defaultArgumentGenerator(kinds, i)); err == nil {
			resolved++
		}
	}
	if resolved != 0 {
		t.Fatalf("%d of the six default-argument generators resolved; the refusal says none does", resolved)
	}
}

// TestV1DefaultRefusalNamesTheSymbol is the deliverable for the kinds that are
// not reachable: a refusal that names, per parameter, the expression, its
// kind, and the exact generator symbol that could not be resolved.
func TestV1DefaultRefusalNamesTheSymbol(t *testing.T) {
	const src = `
public struct D2Opts { public var level: Swift.Int }
public enum D2Mode { case fast, slow }
public struct D2Widget { public var w: Swift.Int }
public func d2Kinds(lit: Swift.Int = 42, opts: D2Opts = .default, mode: D2Mode = .fast, made: D2Widget = D2Widget(), call: Swift.Int = d2Global(), comp: D2Opts = .computed, shut: () -> Swift.Int = { 1 }) -> Swift.Int
`
	parsed, err := swiftinterface.Parse(strings.NewReader(src), "D2")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var d *swiftinterface.Decl
	for i := range parsed.Decls {
		if parsed.Decls[i].Name == "d2Kinds" {
			d = &parsed.Decls[i]
		}
	}
	if d == nil {
		t.Fatal("the parser did not read d2Kinds")
	}
	if len(d.Params) != 7 {
		t.Fatalf("read %d parameters, want 7", len(d.Params))
	}
	// The expressions survive parsing, which is what V1 added: before it
	// the parser cut the field at the "=" and threw the right-hand side
	// away, so nothing downstream could say what a default was.
	wantExpr := []string{"42", ".default", ".fast", "D2Widget()", "d2Global()", ".computed", "{ 1 }"}
	wantKind := []defaultKind{defaultLiteral, defaultStaticMember, defaultStaticMember, defaultCall, defaultCall, defaultStaticMember, defaultUnknown}
	for i, p := range d.Params {
		if p.Default != wantExpr[i] {
			t.Errorf("parameter %d default = %q, want %q", i, p.Default, wantExpr[i])
		}
		if got := classifyDefault(p.Default); got != wantKind[i] {
			t.Errorf("parameter %d (%s) classified %q, want %q", i, p.Default, got, wantKind[i])
		}
	}

	const sym = "$s2D27d2KindsXXX"
	why := defaultArgumentRefusal(sym, d.Params)
	t.Logf("refusal: %s", why)
	if why == "" {
		t.Fatal("no refusal for a declaration with seven defaulted parameters")
	}
	// Every parameter is named, with its own generator symbol. A refusal
	// that named only the first would be the shape of refusal this project
	// spent F2 walking around by hand.
	for i := range d.Params {
		gen := defaultArgumentGenerator(sym, i)
		if !strings.Contains(why, gen) {
			t.Errorf("the refusal does not name parameter %d's generator %s", i, gen)
		}
		if !strings.Contains(why, wantExpr[i]) {
			t.Errorf("the refusal does not name parameter %d's expression %q", i, wantExpr[i])
		}
	}
	if !strings.Contains(why, "LOCAL symbol") || !strings.Contains(why, "dlsym does not resolve") {
		t.Errorf("the refusal does not say why the symbol is unreachable: %q", why)
	}
	// The closure default is the one kind measured to be reachable by no
	// route at all, and the refusal must say so rather than promising a
	// symbol that does not exist.
	if !strings.Contains(why, "NOT reachable by any measured route") {
		t.Errorf("the refusal does not distinguish the unreachable kind from the reachable ones: %q", why)
	}

	// A declaration with no default gets no refusal: this text must not
	// appear on a binding it has nothing to say about.
	if got := defaultArgumentRefusal(sym, []swiftinterface.Param{{Label: "a", Type: "Swift.Int"}}); got != "" {
		t.Errorf("a declaration with no default produced %q", got)
	}
}
