//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestRmwReceiverWidenBinding pins what the generator makes of the rmw
// fixture (internal/fixture/fixture.swift, "receiver-member-widen"): the
// plans record the placements the compiler's own initializer reads —
// scale in s0 (mov.16b v8, v0) and bias in x0 for RmwFloatInit, limit's
// payload in x0 and tag in x1 (strb w1, [x8, #8]) and bias in x2 for
// RmwOptionalInit — and bump is bound as a Void method whose plan reads no
// result. The differential over these bindings runs in TestGenerateFixture;
// the RED arms are TestRmwReceiverWidenTeeth under the swiftgenmutation tag.
func TestRmwReceiverWidenBinding(t *testing.T) {
	res, _ := generate(t)
	find := func(typeName string) ReceiverBinding {
		for _, r := range res.Receivers {
			if r.TypeName == typeName {
				return r
			}
		}
		t.Fatalf("no receiver wrapper for %s; the admission this test pins is not in force", typeName)
		return ReceiverBinding{}
	}
	floatInit := find("RmwFloatInit")
	if got, want := floatInit.InitParams, []string{"float32", "int"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("RmwFloatInit init params = %v, want %v", got, want)
	}
	args := floatInit.InitPlan.Args
	if want := (swiftcall.ArgSpec{Kind: swiftcall.KindFloat, Width: 4, Align: 4, Reg: 0, Stack: -1}); args[0] != want {
		t.Errorf("RmwFloatInit scale placement = %+v, want %+v (s0)", args[0], want)
	}
	if want := (swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}); args[1] != want {
		t.Errorf("RmwFloatInit bias placement = %+v, want %+v (x0)", args[1], want)
	}
	var bump *MethodBinding
	for i := range floatInit.Methods {
		if floatInit.Methods[i].SwiftName == "bump" {
			bump = &floatInit.Methods[i]
		}
	}
	if bump == nil {
		t.Fatal("RmwFloatInit.bump is not bound")
	}
	if bump.Result != "" || bump.Mutating || bump.Plan.Result.Kind != swiftcall.ResultNone {
		t.Errorf("bump = result %q mutating %t plan result %+v; want a Void, non-mutating method whose plan reads nothing", bump.Result, bump.Mutating, bump.Plan.Result)
	}
	if got := len(bump.Plan.Args); got != 1 || bump.Plan.Args[0].Reg != 0 || bump.Plan.Args[0].Kind != swiftcall.KindInt {
		t.Errorf("bump args = %+v, want one Int in x0", bump.Plan.Args)
	}
	if got := len(floatInit.Properties); got < 2 {
		t.Errorf("RmwFloatInit exposes %d properties, want at least scaled and count as witnesses", got)
	}

	optInit := find("RmwOptionalInit")
	if got, want := optInit.InitParams, []string{"OptionalInt", "int"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("RmwOptionalInit init params = %v, want %v", got, want)
	}
	args = optInit.InitPlan.Args
	if want := (swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2}); args[0] != want {
		t.Errorf("RmwOptionalInit limit placement = %+v, want %+v (x0 payload, x1 tag)", args[0], want)
	}
	if want := (swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}); args[1] != want {
		t.Errorf("RmwOptionalInit bias placement = %+v, want %+v (x2)", args[1], want)
	}

	// The accounting: each widened declaration is credited to the
	// wrapper that binds it. While this slice was written the Int?
	// initializer was emitted and reported refused at once, because
	// receiverParamsMatch asked a narrower type map than receiverParams.
	var conf struct {
		Accepted []struct {
			Identity string `json:"identity"`
		} `json:"accepted"`
	}
	if err := json.Unmarshal(res.Files["conformance.json"], &conf); err != nil {
		t.Fatal(err)
	}
	accepted := map[string]bool{}
	for _, a := range conf.Accepted {
		accepted[a.Identity] = true
	}
	for _, id := range []string{
		"swiftfixture.RmwFloatInit.init(scale: Swift.Float, bias: Swift.Int)",
		"swiftfixture.RmwOptionalInit.init(limit: Swift.Int?, bias: Swift.Int)",
		"swiftfixture.RmwFloatInit.bump:=Swift.Int#false",
	} {
		if !accepted[id] {
			t.Errorf("%s is not in the accepted set, although its wrapper binds it", id)
		}
	}
}
