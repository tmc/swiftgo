//go:build !(darwin && (arm64 || amd64))

package swiftcall

import (
	"errors"
	"testing"
)

func TestUnsupportedPlatformFailClosed(t *testing.T) {
	if _, _, _, _, err := Call(1, 0, nil, 0); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Call() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if _, _, _, _, err := CallIndirect(1, 0, 0, nil, 0); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("CallIndirect() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if _, err := Invoke(1, 0, 0, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Invoke() err = %v, want %v", err, ErrUnsupportedPlatform)
	}

	p := Plan{
		Symbol: "$s4Test3addyS2i_SitF",
		Args: []ArgSpec{
			{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("Plan.Validate() on unsupported platform: %v", err)
	}
	if _, err := p.Execute(1, 0, 0, []Arg{Int(1), Int(2)}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Plan.Execute() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if _, err := InvokeTypedError(1, 0, 0, 0, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("InvokeTypedError() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if _, err := p.ExecuteTypedError(1, 0, 0, 0, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Plan.ExecuteTypedError() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if (Result{}).Threw() {
		t.Fatal("zero Result.Threw() = true, want false")
	}
	if !(Result{Err: 1}).Threw() {
		t.Fatal("Result{Err: 1}.Threw() = false, want true")
	}

	if _, err := HostMacOS(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("HostMacOS() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if MacOSAtLeast(14, 0) {
		t.Fatal("MacOSAtLeast(14, 0) = true on unsupported platform, want false")
	}
	if err := RequireMacOS("14.0"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("RequireMacOS() err = %v, want %v", err, ErrUnsupportedPlatform)
	}

	if _, err := BeginCoroutine(1, 0, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("BeginCoroutine() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if _, err := p.BeginCoroutine(1, 0, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Plan.BeginCoroutine() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	var co Coroutine
	if err := co.Resume(); !errors.Is(err, ErrCoroutineFinished) {
		t.Fatalf("Coroutine.Resume() err = %v, want %v", err, ErrCoroutineFinished)
	}
	if err := co.Abort(); !errors.Is(err, ErrCoroutineFinished) {
		t.Fatalf("Coroutine.Abort() err = %v, want %v", err, ErrCoroutineFinished)
	}
	if CoroutinesLive() != 0 {
		t.Fatalf("CoroutinesLive() = %d, want 0", CoroutinesLive())
	}

	if _, err := ReadAsyncFunction(1); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("ReadAsyncFunction() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	ap := AsyncPlan{Symbol: "$s4Test1fSiyYaFTu", Result: AsyncResultInt}
	if err := ap.Validate(); err != nil {
		t.Fatalf("AsyncPlan.Validate() on unsupported platform: %v", err)
	}
	if _, err := ap.Start(&AsyncRuntime{}, AsyncFunction{}, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("AsyncPlan.Start() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if _, err := ap.StartWith(&AsyncRuntime{}, AsyncFunction{}, 0, 0, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("AsyncPlan.StartWith() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	var ac AsyncCall
	if err := ac.Enqueue(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("AsyncCall.Enqueue() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if err := ac.Cancel(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("AsyncCall.Cancel() err = %v, want %v", err, ErrUnsupportedPlatform)
	}
	if AsyncCallsLive() != 0 || AsyncDoubleCompletions() != 0 || AsyncOrphanCompletions() != 0 {
		t.Fatal("expected zero async counters on unsupported platform")
	}
}
