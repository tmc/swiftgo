//go:build darwin

package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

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
	// The async call sites are a second list, for the same reason and with
	// the same rule: an async binding has no synchronous plan, and a gate
	// that walked only Plans would leave its call surface unvalidated.
	if len(res.AsyncPlans) == 0 {
		t.Fatal("generated package has no async plans; A1's call surface is not covered here")
	}
	for _, p := range res.AsyncPlans {
		if err := p.Validate(); err != nil {
			t.Errorf("async plan %s is incomplete: %v", p.Symbol, err)
		}
	}
}

// TestB1PlanSerializationDeterministic is the serialization gate: two fresh
// generations from the recorded inputs must produce byte-identical plan
// serializations, so the generated package's ABI description is stable.
func TestB1PlanSerializationDeterministic(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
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
