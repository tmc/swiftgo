//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestB1PlanMutationTeeth is the roadmap B1 tooth. The plan is the
// framework-neutral description of one call; each mutation alters one ABI
// fact in the generated plan or the call it drives, and the differential
// must fail. The four teeth are the four things the plan pins down that can
// go wrong without faulting: the self register (x20), the indirect result
// register (x8), the result register (F[0][0] vs R1), and a stack slot.
//
// Every tooth follows the established shape: it operates on a scratch copy
// of the generated package, fails if its old string is absent ("this
// mutation never applied and proves nothing"), reads the file back from disk
// before believing the mutation, and requires the differential to go RED.
func TestB1PlanMutationTeeth(t *testing.T) {
	mutations := []struct {
		name, old, new string
	}{
		{
			// drop x20: a receiver method reads its receiver from x20.
			// Removing the self assignment makes the callee read a null
			// or stale receiver, so the method returns a wrong value or
			// faults. The plan's Self field is what assigns x20.
			name: "drop x20",
			old:  "planAccS1Weighted = swiftcall.Plan{\n\tSymbol: \"$s12swiftfixture5AccS1V8weightedyS2iF\",\n\tSelf:   swiftcall.SelfPointer,",
			new:  "planAccS1Weighted = swiftcall.Plan{\n\tSymbol: \"$s12swiftfixture5AccS1V8weightedyS2iF\",\n\tSelf:   swiftcall.SelfNone,",
		},
		{
			// change x8: a struct initializer writes its result through
			// the address in x8. Dropping the indirect-result flag makes
			// the executor leave x8 unset, so the initializer writes to a
			// null or stale buffer and the value is lost or faults.
			name: "change x8",
			old:  "planAccS1Init = swiftcall.Plan{\n\tSymbol:         \"$s12swiftfixture5AccS1V1aACSi_tcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: true,",
			new:  "planAccS1Init = swiftcall.Plan{\n\tSymbol:         \"$s12swiftfixture5AccS1V1aACSi_tcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: false,",
		},
		{
			// swap F[0][0] with R1: a Double result comes back in v0,
			// which the generated read takes from F[0][0]. Reading R1
			// instead takes the integer register, which the callee did
			// not write for a Double return.
			name: "swap F[0][0] with R1",
			old:  "return math.Float64frombits(uint64(result.F[0][0]))",
			new:  "return math.Float64frombits(uint64(result.R1))",
		},
		{
			// shift one stack slot: abiSumTenDoubles puts its ninth and
			// tenth doubles on the stack at slots 0 and 1. Moving the
			// ninth to slot 1 collides with the tenth, so one weighted
			// term reads the wrong value.
			name: "shift one stack slot",
			old:  "{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 0},",
			new:  "{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 1},",
		},
	}

	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(src), m.old) {
				t.Fatalf("the generated package does not contain %q, so this "+
					"mutation never applied and proves nothing", m.old)
			}
			mutated := strings.Replace(string(src), m.old, m.new, 1)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the file back before believing a survivor: a rewrite
			// that never landed makes an untested binding look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), m.new) {
				t.Fatalf("mutation %q is not in the file on disk", m.new)
			}
			if ok, out := runDifferential(t, outDir); ok {
				t.Fatalf("the differential test passed against a mutated plan, "+
					"so it has no teeth:\n%s", out)
			}
		})
	}
}

// TestB1PlansValidate is the executor gate: every plan the generator emits
// for the accepted fixtures must be complete. A plan that fails its own
// Validate would be rejected by the executor at every call, so an invalid
// plan here would make the whole generated package fail its differential.
func TestB1PlansValidate(t *testing.T) {
	res, _ := generate(t)
	if len(res.Plans) == 0 {
		t.Fatal("generated package has no plans")
	}
	for _, p := range res.Plans {
		if err := p.Validate(); err != nil {
			t.Errorf("plan %s is incomplete: %v", p.Symbol, err)
		}
	}
}

// TestB1PlanSerializationDeterministic is the serialization gate: two fresh
// generations from the recorded inputs must produce byte-identical plan
// serializations, so the generated package's ABI description is stable.
func TestB1PlanSerializationDeterministic(t *testing.T) {
	if fixtureLib == "" {
		t.Skip("swiftc not installed")
	}
	first, _ := generate(t)
	second, _ := generate(t)
	a, err := serializePlans(first.Plans)
	if err != nil {
		t.Fatal(err)
	}
	b, err := serializePlans(second.Plans)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("two fresh generations serialized different plans")
	}
}

func serializePlans(plans []swiftcall.Plan) (string, error) {
	var sb strings.Builder
	for _, p := range plans {
		data, err := p.MarshalJSON()
		if err != nil {
			return "", err
		}
		sb.Write(data)
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}
