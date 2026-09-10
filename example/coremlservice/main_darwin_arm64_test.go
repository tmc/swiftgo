//go:build darwin && arm64 && coremlservice

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/example/coremlservice/generated/coremlservice"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	testLibraryPath = "build/libcoremlservice.dylib"
	testModelPath   = "build/f0-linear.mlmodelc"
)

func TestCoreMLLinearService(t *testing.T) {
	lib, err := coremlservice.Open(testLibraryPath)
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	defer lib.Close()

	beforeDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("get baseline deinit count: %v", err)
	}

	service, err := lib.NewCoreMLLinearService()
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	// 1. Noop
	if got, err := service.Noop(); err != nil || got != 0 {
		t.Fatalf("noop = %d, %v, want 0, nil", got, err)
	}

	// 2. Unloaded state
	loaded, err := service.IsLoaded()
	if err != nil {
		t.Fatalf("initial is_loaded: %v", err)
	}
	if loaded {
		t.Fatal("initial is_loaded = true, want false")
	}

	unloadedVal, err := service.Predict3(1.0, 2.0, 3.0)
	if err != nil {
		t.Fatalf("unloaded predict: %v", err)
	}
	if !math.IsNaN(unloadedVal) {
		t.Fatalf("unloaded predict = %f, want NaN", unloadedVal)
	}

	// 3. Error behavior on invalid model path
	if got, err := service.LoadModel("/nonexistent/path/f0.mlmodelc"); err != nil || got != -1 {
		t.Fatalf("invalid load = %d, %v, want -1, nil", got, err)
	}
	if loaded, err := service.IsLoaded(); err != nil || loaded {
		t.Fatalf("is_loaded after invalid load = %v, %v, want false, nil", loaded, err)
	}

	// 4. Valid model load
	absModel, err := filepath.Abs(testModelPath)
	if err != nil {
		t.Fatalf("abs model path: %v", err)
	}
	if got, err := service.LoadModel(absModel); err != nil || got != 0 {
		t.Fatalf("valid load = %d, %v, want 0, nil", got, err)
	}
	if loaded, err := service.IsLoaded(); err != nil || !loaded {
		t.Fatalf("is_loaded after valid load = %v, %v, want true, nil", loaded, err)
	}

	// 5. Discriminating inputs
	tests := []struct {
		name string
		x0   float64
		x1   float64
		x2   float64
		want float64
	}{
		{
			name: "discriminating_oracle_case",
			x0:   1.5,
			x1:   -2.25,
			x2:   4.0,
			want: -2.75, // 2(1.5) + 3(-2.25) - 4 + 5 = 3 - 6.75 - 4 + 5 = -2.75
		},
		{
			name: "zeros",
			x0:   0.0,
			x1:   0.0,
			x2:   0.0,
			want: 5.0, // bias = 5.0
		},
		{
			name: "unit_positive",
			x0:   1.0,
			x1:   2.0,
			x2:   3.0,
			want: 10.0, // 2(1) + 3(2) - 3 + 5 = 2 + 6 - 3 + 5 = 10.0
		},
		{
			name: "negative_inputs",
			x0:   -1.0,
			x1:   -1.0,
			x2:   -1.0,
			want: 1.0, // 2(-1) + 3(-1) - (-1) + 5 = -2 - 3 + 1 + 5 = 1.0
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := service.Predict3(tc.x0, tc.x1, tc.x2)
			if err != nil {
				t.Fatalf("predict3(%v, %v, %v): %v", tc.x0, tc.x1, tc.x2, err)
			}
			if math.Abs(got-tc.want) > 1e-5 {
				t.Errorf("predict3(%v, %v, %v) = %f, want %f", tc.x0, tc.x1, tc.x2, got, tc.want)
			}
		})
	}

	// 6. Predict reuse on second cycle
	gotSecond, err := service.Predict3(1.5, -2.25, 4.0)
	if err != nil {
		t.Fatalf("predict reuse: %v", err)
	}
	if math.Abs(gotSecond-(-2.75)) > 1e-5 {
		t.Errorf("predict reuse = %f, want -2.75", gotSecond)
	}

	// 7. ABI-valid wrong expectation negative test
	const intentionalMismatch = -999.0
	if math.Abs(gotSecond-intentionalMismatch) < 1e-5 {
		t.Error("semantic negative failed: prediction matched wrong expectation")
	}

	// 8. Lifecycle teardown and ARC deinit count verification
	if err := service.Close(); err != nil {
		t.Fatalf("service.Close(): %v", err)
	}
	afterDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("get post-close deinit count: %v", err)
	}
	if afterDeinits != beforeDeinits+1 {
		t.Errorf("deinits = %d, want %d", afterDeinits, beforeDeinits+1)
	}

	// 9. Post-close calls fail with ErrClosed
	if _, err := service.Predict3(0, 0, 0); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("call on closed service = %v, want ErrClosed", err)
	}
	if _, err := service.Noop(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("noop on closed service = %v, want ErrClosed", err)
	}
}

func TestCoreMLLinearService_SemanticNegative(t *testing.T) {
	// Proves that an intentional prediction error is detected, and when it is detected,
	// complete cleanup occurs without leaking resources.
	lib, err := coremlservice.Open(testLibraryPath)
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	defer lib.Close()

	beforeDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("baseline deinits: %v", err)
	}

	service, err := lib.NewCoreMLLinearService()
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	absModel, err := filepath.Abs(testModelPath)
	if err != nil {
		t.Fatalf("abs model path: %v", err)
	}
	if got, err := service.LoadModel(absModel); err != nil || got != 0 {
		t.Fatalf("load model: %v", err)
	}

	got, err := service.Predict3(1.5, -2.25, 4.0)
	if err != nil {
		t.Fatalf("predict: %v", err)
	}

	// Intentionally incorrect expectation
	const falseExpectation = 100.0
	detectedMismatch := math.Abs(got-falseExpectation) > 1e-5

	// Full teardown is performed regardless of mismatch detection
	if err := service.Close(); err != nil {
		t.Fatalf("close service: %v", err)
	}

	afterDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("post-close deinits: %v", err)
	}

	if !detectedMismatch {
		t.Fatal("failed to detect intentional prediction mismatch")
	}
	if afterDeinits != beforeDeinits+1 {
		t.Fatalf("deinit delta = %d, want 1", afterDeinits-beforeDeinits)
	}
}

func TestCoreMLLinearService_ManifestReplay(t *testing.T) {
	manifestPath := filepath.Join("generated", "coremlservice", "swiftgen.json")
	origManifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read original manifest: %v", err)
	}

	var man struct {
		MinimumMacOS string   `json:"minimum_macos"`
		Interface    string   `json:"interface"`
		Library      string   `json:"library"`
		Module       string   `json:"module"`
		SwiftFlags   []string `json:"swiftflags"`
	}
	if err := json.Unmarshal(origManifestBytes, &man); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}

	replayDir := t.TempDir()
	args := []string{"run", "../../cmd/swiftgo", "gen", "-macos", man.MinimumMacOS}
	if len(man.SwiftFlags) > 0 {
		args = append(args, "-swiftflags", strings.Join(man.SwiftFlags, ","))
	}
	args = append(args, man.Interface, man.Module, man.Library, "-o", replayDir)

	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("replay swiftgo gen failed: %v\n%s", err, out)
	}

	replayedManifestBytes, err := os.ReadFile(filepath.Join(replayDir, "swiftgen.json"))
	if err != nil {
		t.Fatalf("read replayed manifest: %v", err)
	}

	if !bytes.Equal(origManifestBytes, replayedManifestBytes) {
		t.Errorf("replayed manifest diverged from generated manifest:\nreplayed:\n%s\noriginal:\n%s", replayedManifestBytes, origManifestBytes)
	}
}
