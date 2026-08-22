//go:build darwin

package swiftgen

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

// D2b-2's gates over the block route.
//
// The generated package's own gate -- testdata/d2b2block -- measures what the
// Objective-C runtime does to the block at run time. These three measure the
// two things that are decided before the call: how wide the parameter is, and
// which symbol the plan names. Both are invisible to a returned value.

// bindingByGoName returns the generated binding, or fails.
func bindingByGoName(t *testing.T, res *Result, name string) Binding {
	t.Helper()
	for _, b := range res.Bound {
		if b.GoName == name {
			return b
		}
	}
	t.Fatalf("no generated binding %s; got %d bindings", name, len(res.Bound))
	return Binding{}
}

// TestD2b2BlockLowersToOneWord is the placement half of the route.
//
// A block is one pointer. A thick Swift closure of the same Swift shape is
// two, a function pointer and a context, and the two spellings differ by one
// attribute the parser keeps on the type. A generator that reached the
// escaping-closure shape for this parameter would place the block in x0, a
// context word in x1, and the Int argument in x2 -- and Swift reads the Int
// from x1. The call would then compute with whatever the context word held.
//
// The Int's register is therefore the assertion, not the block's: the block
// lands in x0 either way.
func TestD2b2BlockLowersToOneWord(t *testing.T) {
	res, _ := generate(t)
	bind := bindingByGoName(t, res, "CallObjCBlock")

	if len(bind.ParamShapes) != 2 {
		t.Fatalf("CallObjCBlock has %d parameters, want 2", len(bind.ParamShapes))
	}
	if got := bind.ParamShapes[0].kind; got != shapeBlock {
		t.Fatalf("parameter 0 has shape kind %d, want shapeBlock (%d)", got, shapeBlock)
	}
	if got := bind.ParamShapes[0].words; got != 1 {
		t.Errorf("the block occupies %d register words, want 1", got)
	}
	if got := bind.ParamShapes[0].goType; got != "*BlockIntInt" {
		t.Errorf("the block's Go type is %q, want *BlockIntInt: a block is a value with a lifetime, not a func argument", got)
	}
	if len(bind.Plan.Args) != 2 {
		t.Fatalf("the plan carries %d arguments, want 2", len(bind.Plan.Args))
	}
	block, value := bind.Plan.Args[0], bind.Plan.Args[1]
	if block.Kind != swiftcall.KindInt || block.Reg != 0 || block.Count != 1 {
		t.Errorf("the block is placed at kind %v reg %d count %d, want the first integer register and one word",
			block.Kind, block.Reg, block.Count)
	}
	if value.Kind != swiftcall.KindInt || value.Reg != 1 || value.Count != 1 {
		t.Errorf("the Int argument is placed at reg %d count %d, want reg 1: a two-word block would push it to reg 2 and Swift reads it from reg 1",
			value.Reg, value.Count)
	}
}

// TestD2b2BlockSymbolCarriesTheBlockForm is the naming half.
//
// The convention is in the mangled type. A block parameter writes XB where a
// thick escaping closure writes c, and a symbol assembled with the wrong one
// names a declaration that does not exist -- so the failure mode is not a
// wrong answer but no symbol at all, which is why generation would refuse and
// why this must be checked on the symbol rather than on a result.
//
// The escaping-closure spelling is resolved as a control: if the linker
// happened to export both, this gate would prove nothing about which one the
// generator picked.
func TestD2b2BlockSymbolCarriesTheBlockForm(t *testing.T) {
	res, _ := generate(t)
	bind := bindingByGoName(t, res, "CallObjCBlock")

	const want = "$s12swiftfixture13callObjCBlockyS3iXB_SitF"
	if bind.Symbol != want {
		t.Errorf("symbol = %q, want %q", bind.Symbol, want)
	}
	if !strings.Contains(bind.Symbol, "XB") {
		t.Errorf("symbol %q does not carry the XB block form", bind.Symbol)
	}

	handle, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen fixture: %v", err)
	}
	if _, err := dl.Dlsym(handle, bind.Symbol); err != nil {
		t.Fatalf("dlsym %s: %v", bind.Symbol, err)
	}
	// What a generator that lowered the parameter as a thick escaping
	// closure would have written. sel_registerName interns any string and a
	// wrong selector still dispatches somewhere; a wrong mangled symbol does
	// not, and this is the assertion that says so.
	thick := strings.Replace(want, "XB", "c", 1)
	if thick == want {
		t.Fatal("the thick-closure spelling equals the block one, so this control proves nothing")
	}
	if _, err := dl.Dlsym(handle, thick); err == nil {
		t.Errorf("dlsym found %s, the escaping-thick-closure spelling; the two forms are not distinguishable here", thick)
	}
}

// TestD2b2SwiftRetainsTheBlockTwice is where the number 6 in the generated
// package's gate comes from.
//
// That gate asserts the Objective-C runtime's reference count reads 6 inside
// the block -- three live references. Two of them are Swift's, and this is the
// independent record of that: the compiled body of callObjCBlock is
// disassembled and its calls into the block runtime are counted by the symbol
// the stub is bound to. Without this the constant would be a number fitted to
// an observation.
//
// It also states the fact that makes the whole measurement possible. Swift
// does not merely forward the block pointer: it retains it around the call, so
// there is something for the count to say.
func TestD2b2SwiftRetainsTheBlockTwice(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	const symbol = "$s12swiftfixture13callObjCBlockyS3iXB_SitF"
	stubs := machOStubSymbols(t, fixtureLib)
	if len(stubs) == 0 {
		t.Fatal("no __TEXT,__stubs entries; the disassembly cannot be attributed to symbols")
	}

	out, err := exec.Command("objdump", "-d", "--disassemble-symbols=_"+symbol, fixtureLib).Output()
	if err != nil {
		t.Fatalf("objdump: %v", err)
	}
	body := string(out)
	if !strings.Contains(body, "<_"+symbol+">") {
		t.Fatalf("objdump printed no body for _%s, so nothing below was counted:\n%s", symbol, body)
	}

	calls := map[string]int{}
	for _, line := range strings.Split(body, "\n") {
		i := strings.Index(line, "\tbl\t")
		if i < 0 {
			continue
		}
		target := strings.Fields(line[i+4:])
		if len(target) == 0 {
			continue
		}
		addr, err := strconv.ParseUint(strings.TrimPrefix(target[0], "0x"), 16, 64)
		if err != nil {
			continue
		}
		if name, ok := stubs[uintptr(addr)]; ok {
			calls[name]++
		}
	}

	if got := calls["__Block_copy"]; got != 2 {
		t.Errorf("callObjCBlock calls _Block_copy %d times, want 2; the generated package's gate expects three live references inside the block", got)
	}
	if got := calls["__Block_release"]; got != 2 {
		t.Errorf("callObjCBlock calls _Block_release %d times, want 2; an unbalanced pair would leave the count raised after the call", got)
	}
}

// machOStubSymbols maps each __TEXT,__stubs entry address to the symbol it is
// bound to, so a bl into the stub table can be attributed to a name.
func machOStubSymbols(t *testing.T, lib string) map[uintptr]string {
	t.Helper()
	out, err := exec.Command("objdump", "--macho", "--indirect-symbols", lib).Output()
	if err != nil {
		t.Fatalf("objdump --indirect-symbols: %v", err)
	}
	stubs := map[uintptr]string{}
	inStubs := false
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "Indirect symbols for") {
			inStubs = strings.Contains(line, "(__TEXT,__stubs)")
			continue
		}
		if !inStubs {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 3 || !strings.HasPrefix(f[0], "0x") {
			continue
		}
		addr, err := strconv.ParseUint(strings.TrimPrefix(f[0], "0x"), 16, 64)
		if err != nil {
			continue
		}
		stubs[uintptr(addr)] = f[2]
	}
	return stubs
}
