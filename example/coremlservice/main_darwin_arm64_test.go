//go:build darwin && arm64 && coremlservice

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/example/coremlservice/generated/coremlservice"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	testLibraryPath = "build/libcoremlservice.dylib"
	testModelPath   = "build/f0-linear.mlmodelc"
	wantCleanup     = `{"adapter_closed":true,"handle_closed":true,"deinits_verified":true}`
)

func checkScalarTest(got, want, tol float64) error {
	if math.IsNaN(got) {
		return errors.New("got NaN, want finite scalar")
	}
	if math.IsInf(got, 0) {
		return errors.New("got Inf, want finite scalar")
	}
	if math.Abs(got-want) > tol {
		return fmt.Errorf("got %f, want %f", got, want)
	}
	return nil
}

func TestCoreMLLinearService_LifecycleAndInference(t *testing.T) {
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

	// 1. Noop API method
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

	// 5. Positive numerical checks on discriminating inputs (finite required)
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
			if err := checkScalarTest(got, tc.want, 1e-5); err != nil {
				t.Errorf("predict3(%v, %v, %v): %v", tc.x0, tc.x1, tc.x2, err)
			}
		})
	}

	// 6. Predict reuse on second cycle
	gotSecond, err := service.Predict3(1.5, -2.25, 4.0)
	if err != nil {
		t.Fatalf("predict reuse: %v", err)
	}
	if err := checkScalarTest(gotSecond, -2.75, 1e-5); err != nil {
		t.Errorf("predict reuse: %v", err)
	}

	// 7. Verify planted NaN fails positive comparison
	if err := checkScalarTest(math.NaN(), -2.75, 1e-5); err == nil {
		t.Fatal("checkScalarTest accepted NaN, want failure")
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

func TestCoreMLLinearService_OmittedCloseAndRepair(t *testing.T) {
	lib, err := coremlservice.Open(testLibraryPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer lib.Close()

	before, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("baseline deinits: %v", err)
	}

	service, err := lib.NewCoreMLLinearService()
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	// Pre-repair: service is NOT closed yet.
	// Verify adapter is still alive: deinit delta must be exactly 0.
	mid, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("mid deinits: %v", err)
	}
	if mid != before {
		t.Fatalf("pre-repair deinit count = %d, want %d (adapter destroyed prematurely)", mid, before)
	}

	// Now perform exact close repair:
	if err := service.Close(); err != nil {
		t.Fatalf("close service: %v", err)
	}

	// Verify adapter is destroyed: deinit delta must be exactly 1.
	after, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		t.Fatalf("post-close deinits: %v", err)
	}
	if after != before+1 {
		t.Fatalf("post-repair deinit count = %d, want %d", after, before+1)
	}

	// Explicitly check Handle.Close
	if err := lib.Close(); err != nil {
		t.Fatalf("close lib: %v", err)
	}
}

func classifyChildOutput(output string, exitCode int, expectedMismatch string) (bool, string) {
	if exitCode != 1 {
		return false, fmt.Sprintf("exit code = %d, want 1", exitCode)
	}

	// Exactly one cleanup receipt, exactly matching wantCleanup
	cleanupLines := 0
	var gotCleanup string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "CLEANUP_RECEIPT ") {
			cleanupLines++
			gotCleanup = strings.TrimPrefix(line, "CLEANUP_RECEIPT ")
		}
	}
	if cleanupLines != 1 {
		return false, fmt.Sprintf("CLEANUP_RECEIPT count = %d, want 1", cleanupLines)
	}
	if gotCleanup != wantCleanup {
		return false, fmt.Sprintf("CLEANUP_RECEIPT = %q, want %q", gotCleanup, wantCleanup)
	}

	// Exactly one semantic mismatch line
	mismatchLines := 0
	var gotMismatch string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "SEMANTIC_MISMATCH: ") {
			mismatchLines++
			gotMismatch = strings.TrimPrefix(line, "SEMANTIC_MISMATCH: ")
		}
	}
	if mismatchLines != 1 {
		return false, fmt.Sprintf("SEMANTIC_MISMATCH count = %d, want 1", mismatchLines)
	}
	if gotMismatch != expectedMismatch {
		return false, fmt.Sprintf("SEMANTIC_MISMATCH = %q, want %q", gotMismatch, expectedMismatch)
	}

	// Absence of COREML_RECEIPT
	if strings.Contains(output, "COREML_RECEIPT ") {
		return false, "unexpected COREML_RECEIPT present on mutant failure"
	}

	// Absence of uncontrolled crashes / panics
	for _, panicWord := range []string{"panic:", "fatal error:", "runtime error:", "SIGSEGV", "SIGABRT"} {
		if strings.Contains(output, panicWord) {
			return false, fmt.Sprintf("uncontrolled crash detected: %s", panicWord)
		}
	}

	return true, ""
}

func runChildConsumer(t *testing.T, arm string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("find repo root: %v", err)
	}

	cmd := exec.CommandContext(ctx, "go", "run", "-tags", "coremlservice", "./example/coremlservice/cmd/coremlservice", filepath.Join("example/coremlservice", testModelPath))
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "COREML_ARM="+arm)

	out, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("execute child: %v", err)
		}
	}
	return string(out), exitCode
}

func TestCoreMLLinearService_Children(t *testing.T) {
	t.Run("green_arm", func(t *testing.T) {
		out, code := runChildConsumer(t, "green")
		if code != 0 {
			t.Fatalf("green arm exited %d, want 0\n%s", code, out)
		}
		if !strings.Contains(out, "CLEANUP_RECEIPT "+wantCleanup) {
			t.Errorf("green arm missing expected CLEANUP_RECEIPT:\n%s", out)
		}
		if !strings.Contains(out, "COREML_RECEIPT ") {
			t.Errorf("green arm missing COREML_RECEIPT:\n%s", out)
		}
		if strings.Contains(out, "SEMANTIC_MISMATCH:") {
			t.Errorf("green arm contains unexpected mismatch:\n%s", out)
		}
	})

	t.Run("fullwork_noop_arm", func(t *testing.T) {
		out, code := runChildConsumer(t, "noop")
		if code != 0 {
			t.Fatalf("noop arm exited %d, want 0\n%s", code, out)
		}
		if !strings.Contains(out, "CLEANUP_RECEIPT "+wantCleanup) {
			t.Errorf("noop arm missing expected CLEANUP_RECEIPT:\n%s", out)
		}
		if !strings.Contains(out, "COREML_RECEIPT ") {
			t.Errorf("noop arm missing COREML_RECEIPT:\n%s", out)
		}
		if strings.Contains(out, "SEMANTIC_MISMATCH:") {
			t.Errorf("noop arm contains unexpected mismatch:\n%s", out)
		}
	})

	t.Run("mutant_swap_inputs", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_swap")
		wantMismatch := "predict3(1.5, -2.25, 4.0) = 1.000000, want -2.750000"
		ok, reason := classifyChildOutput(out, code, wantMismatch)
		if !ok {
			t.Fatalf("mutant_swap classification failed: %s\nOutput:\n%s", reason, out)
		}
	})

	t.Run("mutant_nan_return", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_nan")
		wantMismatch := "predict3 returned NaN, want finite value -2.750000"
		ok, reason := classifyChildOutput(out, code, wantMismatch)
		if !ok {
			t.Fatalf("mutant_nan classification failed: %s\nOutput:\n%s", reason, out)
		}
	})

	t.Run("mutant_omit_close", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_omit_close")
		if code != 1 {
			t.Fatalf("omit_close exited %d, want 1\n%s", code, out)
		}
		if strings.Contains(out, "CLEANUP_RECEIPT "+wantCleanup) {
			t.Fatalf("omit_close printed full valid CLEANUP_RECEIPT:\n%s", out)
		}
	})
}

func TestCoreMLLinearService_ManifestReplayAndExecution(t *testing.T) {
	manifestPath := filepath.Join("generated", "coremlservice", "swiftgen.json")
	origManifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read original manifest: %v", err)
	}

	var man struct {
		MinimumMacOS string `json:"minimum_macos"`
		Interface    string `json:"interface"`
		Library      string `json:"library"`
		Module       string `json:"module"`
		SwiftFlags   []string `json:"swiftflags"`
		Files        []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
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

	// 1. Verify byte-for-byte identity of all generated source files
	for _, f := range man.Files {
		origFileBytes, err := os.ReadFile(filepath.Join("generated", "coremlservice", f.Name))
		if err != nil {
			t.Fatalf("read original %s: %v", f.Name, err)
		}
		replayedFileBytes, err := os.ReadFile(filepath.Join(replayDir, f.Name))
		if err != nil {
			t.Fatalf("read replayed %s: %v", f.Name, err)
		}
		if !bytes.Equal(origFileBytes, replayedFileBytes) {
			t.Errorf("replayed file %s diverged from original", f.Name)
		}
	}

	// 2. Execute tests against the replayed generated package artifact
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("repoRoot: %v", err)
	}
	goModContent := fmt.Sprintf("module coremlservice\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", repoRoot)
	if err := os.WriteFile(filepath.Join(replayDir, "go.mod"), []byte(goModContent), 0o644); err != nil {
		t.Fatalf("write replay go.mod: %v", err)
	}
	repoSum, err := os.ReadFile(filepath.Join(repoRoot, "go.sum"))
	if err != nil {
		t.Fatalf("read repo go.sum: %v", err)
	}
	if err := os.WriteFile(filepath.Join(replayDir, "go.sum"), repoSum, 0o644); err != nil {
		t.Fatalf("write replay go.sum: %v", err)
	}

	testCmd := exec.Command("go", "test", "-v", ".")
	testCmd.Dir = replayDir
	testCmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("replayed package tests failed: %v\n%s", err, out)
	}
}

func TestCoreMLLinearService_SwiftOracleCrossCheck(t *testing.T) {
	absModel, err := filepath.Abs(testModelPath)
	if err != nil {
		t.Fatalf("abs model path: %v", err)
	}

	cmd := exec.Command("swift", "../../internal/fixture/f0_coremml_oracle.swift", absModel)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle run failed: %v\n%s", err, out)
	}

	outputStr := string(out)
	if !strings.Contains(outputStr, "output.scalar=-2.750000") {
		t.Errorf("oracle output missing expected scalar -2.750000:\n%s", outputStr)
	}
	if !strings.Contains(outputStr, "output.zero=5.000000") {
		t.Errorf("oracle output missing expected zero 5.000000:\n%s", outputStr)
	}
	if !strings.Contains(outputStr, "inputName=input") {
		t.Errorf("oracle output missing inputName=input:\n%s", outputStr)
	}
	if !strings.Contains(outputStr, "outputName=output") {
		t.Errorf("oracle output missing outputName=output:\n%s", outputStr)
	}
}
