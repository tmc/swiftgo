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
	testLibraryPath       = "build/libcoremlservice.dylib"
	testModelPath         = "build/f0-linear.mlmodelc"
	wantCleanupJSON       = `{"adapter_closed":true,"handle_closed":true,"deinits_verified":true,"checked_workload":3}`
	wantCoreMLReceiptJSON = `{"library_open":true,"unloaded_predict_nan":true,"invalid_model_error":true,"model_loaded":true,"discriminating_pass":true,"checked_workload":3,"predictions":[-2.75,5,10],"deinits_verified":true,"closed_checks_pass":true}`
	wantOwnershipJSON     = `{"pre_repair_delta":0,"repaired":true,"post_repair_delta":1,"handle_closed":true,"checked_workload":3}`
)

type consumerReceipt struct {
	LibraryOpen        bool      `json:"library_open"`
	UnloadedPredictNaN bool      `json:"unloaded_predict_nan"`
	InvalidModelError  bool      `json:"invalid_model_error"`
	ModelLoaded        bool      `json:"model_loaded"`
	DiscriminatingPass bool      `json:"discriminating_pass"`
	CheckedWorkload    int       `json:"checked_workload"`
	Predictions        []float64 `json:"predictions"`
	DeinitsVerified    bool      `json:"deinits_verified"`
	ClosedChecksPass   bool      `json:"closed_checks_pass"`
}

var builtConsumerBin string

func TestMain(m *testing.M) {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "user home dir: %v\n", err)
		os.Exit(1)
	}
	tmpBase := filepath.Join(home, "tmp")
	_ = os.MkdirAll(tmpBase, 0o755)

	binDir, err := os.MkdirTemp(tmpBase, "coremlservice-bin-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp bin dir in ~/tmp: %v\n", err)
		os.Exit(1)
	}

	binPath := filepath.Join(binDir, "coremlservice")
	cmd := exec.Command("go", "build", "-tags", "coremlservice", "-o", binPath, "./cmd/coremlservice")
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build coremlservice binary: %v\n%s", err, out)
		_ = os.RemoveAll(binDir)
		os.Exit(1)
	}
	builtConsumerBin = binPath

	code := m.Run()
	_ = os.RemoveAll(binDir)
	os.Exit(code)
}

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

func validatePositiveConsumerOutput(t *testing.T, armName, out string, code int) (bool, string) {
	if code != 0 {
		return false, fmt.Sprintf("%s: exited %d, want 0\n%s", armName, code, out)
	}

	// Reject timeouts, signals, panics, crashes, and failure markers
	for _, bad := range []string{
		"test timed out", "timed out", "timeout",
		"signal: killed", "SIGSEGV", "SIGABRT", "SIGBUS",
		"panic:", "fatal error:", "runtime error:",
		"SEMANTIC_MISMATCH:", "OWNERSHIP_FAILURE:", "CLEANUP_FAILURE:",
	} {
		if strings.Contains(out, bad) {
			return false, fmt.Sprintf("%s: unexpected failure or crash marker: %s", armName, bad)
		}
	}

	cleanupCount := 0
	coremlCount := 0
	var cleanupText, coremlText string
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(line, "CLEANUP_RECEIPT ") {
			cleanupCount++
			cleanupText = strings.TrimPrefix(line, "CLEANUP_RECEIPT ")
		} else if strings.HasPrefix(line, "COREML_RECEIPT ") {
			coremlCount++
			coremlText = strings.TrimPrefix(line, "COREML_RECEIPT ")
		} else {
			return false, fmt.Sprintf("%s: unexpected line in positive output: %q", armName, line)
		}
	}

	if cleanupCount != 1 {
		return false, fmt.Sprintf("%s: CLEANUP_RECEIPT count = %d, want 1", armName, cleanupCount)
	}
	if cleanupText != wantCleanupJSON {
		return false, fmt.Sprintf("%s: cleanup receipt = %q, want %q", armName, cleanupText, wantCleanupJSON)
	}

	if coremlCount != 1 {
		return false, fmt.Sprintf("%s: COREML_RECEIPT count = %d, want 1", armName, coremlCount)
	}

	var rec consumerReceipt
	if err := json.Unmarshal([]byte(coremlText), &rec); err != nil {
		return false, fmt.Sprintf("%s: unmarshal coreml receipt: %v\n%s", armName, err, coremlText)
	}
	if !rec.LibraryOpen || !rec.UnloadedPredictNaN || !rec.InvalidModelError || !rec.ModelLoaded || !rec.DiscriminatingPass || !rec.DeinitsVerified || !rec.ClosedChecksPass {
		return false, fmt.Sprintf("%s: incomplete coreml receipt booleans: %+v", armName, rec)
	}
	if rec.CheckedWorkload != 3 {
		return false, fmt.Sprintf("%s: checked workload = %d, want 3", armName, rec.CheckedWorkload)
	}
	if len(rec.Predictions) != 3 || math.Abs(rec.Predictions[0]-(-2.75)) > 1e-5 || math.Abs(rec.Predictions[1]-5.0) > 1e-5 || math.Abs(rec.Predictions[2]-10.0) > 1e-5 {
		return false, fmt.Sprintf("%s: predictions = %v, want [-2.75, 5, 10]", armName, rec.Predictions)
	}

	return true, ""
}

func classifyChildOutput(output string, exitCode int, expectedMismatch string) (bool, string) {
	if exitCode != 1 {
		return false, fmt.Sprintf("exit code = %d, want 1", exitCode)
	}

	// Reject timeouts, signals, panics, and uncontrolled crashes
	for _, bad := range []string{
		"test timed out", "timed out", "timeout",
		"signal: killed", "SIGSEGV", "SIGABRT", "SIGBUS",
		"panic:", "fatal error:", "runtime error:",
	} {
		if strings.Contains(output, bad) {
			return false, fmt.Sprintf("uncontrolled crash or timeout detected: %s", bad)
		}
	}

	// Reject conflicting markers
	for _, conflict := range []string{
		"COREML_RECEIPT ", "OWNERSHIP_FAILURE:", "OWNERSHIP_RECEIPT ", "CLEANUP_FAILURE:",
	} {
		if strings.Contains(output, conflict) {
			return false, fmt.Sprintf("conflicting marker detected: %s", conflict)
		}
	}

	cleanupLines := 0
	var gotCleanup string
	mismatchLines := 0
	var gotMismatch string
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(line, "CLEANUP_RECEIPT ") {
			cleanupLines++
			gotCleanup = strings.TrimPrefix(line, "CLEANUP_RECEIPT ")
		} else if strings.HasPrefix(line, "SEMANTIC_MISMATCH: ") {
			mismatchLines++
			gotMismatch = strings.TrimPrefix(line, "SEMANTIC_MISMATCH: ")
		} else {
			return false, fmt.Sprintf("unexpected line in child output: %q", line)
		}
	}

	if cleanupLines != 1 {
		return false, fmt.Sprintf("CLEANUP_RECEIPT count = %d, want 1", cleanupLines)
	}
	if gotCleanup != wantCleanupJSON {
		return false, fmt.Sprintf("CLEANUP_RECEIPT = %q, want %q", gotCleanup, wantCleanupJSON)
	}

	if mismatchLines != 1 {
		return false, fmt.Sprintf("SEMANTIC_MISMATCH count = %d, want 1", mismatchLines)
	}
	if gotMismatch != expectedMismatch {
		return false, fmt.Sprintf("SEMANTIC_MISMATCH = %q, want %q", gotMismatch, expectedMismatch)
	}

	return true, ""
}

func classifyOwnershipFailure(output string, exitCode int, expectedFailure string) (bool, string) {
	if exitCode != 1 {
		return false, fmt.Sprintf("exit code = %d, want 1", exitCode)
	}

	// Reject timeouts, signals, panics, and uncontrolled crashes
	for _, bad := range []string{
		"test timed out", "timed out", "timeout",
		"signal: killed", "SIGSEGV", "SIGABRT", "SIGBUS",
		"panic:", "fatal error:", "runtime error:",
	} {
		if strings.Contains(output, bad) {
			return false, fmt.Sprintf("uncontrolled crash or timeout detected: %s", bad)
		}
	}

	// Reject conflicting markers
	for _, conflict := range []string{
		"COREML_RECEIPT ", "CLEANUP_RECEIPT ", "SEMANTIC_MISMATCH:", "CLEANUP_FAILURE:",
	} {
		if strings.Contains(output, conflict) {
			return false, fmt.Sprintf("conflicting marker detected: %s", conflict)
		}
	}

	failureLines := 0
	var gotFailure string
	receiptLines := 0
	var gotReceiptText string
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(line, "OWNERSHIP_FAILURE: ") {
			failureLines++
			gotFailure = strings.TrimPrefix(line, "OWNERSHIP_FAILURE: ")
		} else if strings.HasPrefix(line, "OWNERSHIP_RECEIPT ") {
			receiptLines++
			gotReceiptText = strings.TrimPrefix(line, "OWNERSHIP_RECEIPT ")
		} else {
			return false, fmt.Sprintf("unexpected line in ownership output: %q", line)
		}
	}

	if failureLines != 1 {
		return false, fmt.Sprintf("OWNERSHIP_FAILURE count = %d, want 1", failureLines)
	}
	if gotFailure != expectedFailure {
		return false, fmt.Sprintf("OWNERSHIP_FAILURE = %q, want %q", gotFailure, expectedFailure)
	}

	if receiptLines != 1 {
		return false, fmt.Sprintf("OWNERSHIP_RECEIPT count = %d, want 1", receiptLines)
	}

	var rec struct {
		PreRepairDelta  *int  `json:"pre_repair_delta"`
		Repaired        *bool `json:"repaired"`
		PostRepairDelta *int  `json:"post_repair_delta"`
		HandleClosed    *bool `json:"handle_closed"`
		CheckedWorkload *int  `json:"checked_workload"`
	}
	if err := json.Unmarshal([]byte(gotReceiptText), &rec); err != nil {
		return false, fmt.Sprintf("unmarshal OWNERSHIP_RECEIPT: %v", err)
	}
	if rec.PreRepairDelta == nil || *rec.PreRepairDelta != 0 {
		return false, fmt.Sprintf("missing or invalid pre_repair_delta in OWNERSHIP_RECEIPT: %v", rec.PreRepairDelta)
	}
	if rec.Repaired == nil || !*rec.Repaired {
		return false, "missing or false repaired in OWNERSHIP_RECEIPT"
	}
	if rec.PostRepairDelta == nil || *rec.PostRepairDelta != 1 {
		return false, fmt.Sprintf("missing or invalid post_repair_delta in OWNERSHIP_RECEIPT: %v", rec.PostRepairDelta)
	}
	if rec.HandleClosed == nil || !*rec.HandleClosed {
		return false, "missing or false handle_closed in OWNERSHIP_RECEIPT"
	}
	if rec.CheckedWorkload == nil || *rec.CheckedWorkload != 3 {
		return false, fmt.Sprintf("missing or invalid checked_workload in OWNERSHIP_RECEIPT: %v", rec.CheckedWorkload)
	}

	return true, ""
}

func runChildConsumer(t *testing.T, arm string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, builtConsumerBin, testModelPath)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "COREML_ARM="+arm)

	out, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("execute child binary: %v", err)
		}
	}
	return string(out), exitCode
}

func TestCoreMLLinearService_Children(t *testing.T) {
	t.Run("green_arm", func(t *testing.T) {
		out, code := runChildConsumer(t, "green")
		t.Logf("green_arm raw output:\n%s", out)
		if ok, reason := validatePositiveConsumerOutput(t, "green", out, code); !ok {
			t.Fatalf("green arm validation failed: %s", reason)
		}
	})

	t.Run("fullwork_noop_arm", func(t *testing.T) {
		out, code := runChildConsumer(t, "noop")
		t.Logf("fullwork_noop_arm raw output:\n%s", out)
		if ok, reason := validatePositiveConsumerOutput(t, "noop", out, code); !ok {
			t.Fatalf("noop arm validation failed: %s", reason)
		}
	})

	t.Run("mutant_swap_inputs", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_swap")
		t.Logf("mutant_swap raw output:\n%s", out)
		wantMismatch := "predict3(1.5, -2.25, 4.0) = 1.000000, want -2.750000"
		ok, reason := classifyChildOutput(out, code, wantMismatch)
		if !ok {
			t.Fatalf("mutant_swap classification failed: %s\nOutput:\n%s", reason, out)
		}
	})

	t.Run("mutant_nan_return", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_nan")
		t.Logf("mutant_nan raw output:\n%s", out)
		wantMismatch := "predict3 returned NaN, want finite value -2.750000"
		ok, reason := classifyChildOutput(out, code, wantMismatch)
		if !ok {
			t.Fatalf("mutant_nan classification failed: %s\nOutput:\n%s", reason, out)
		}
	})

	t.Run("mutant_omit_close", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_omit_close")
		t.Logf("mutant_omit_close raw output:\n%s", out)
		wantFailure := "pre-repair deinit delta = 0, want 1 (omitted close detected)"
		ok, reason := classifyOwnershipFailure(out, code, wantFailure)
		if !ok {
			t.Fatalf("mutant_omit_close classification failed: %s\nOutput:\n%s", reason, out)
		}
	})

	t.Run("mutant_swap_and_b_fail_rejected", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_swap_and_b_fail")
		t.Logf("mutant_swap_and_b_fail raw output:\n%s", out)
		if code != 1 {
			t.Fatalf("composed swap+B exited %d, want 1\n%s", code, out)
		}
		// Verify exact failure scenario lines and clean cleanup evidence were emitted
		wantA := "SEMANTIC_MISMATCH: predict3(1.5, -2.25, 4.0) = 1.000000, want -2.750000"
		wantB := "SEMANTIC_MISMATCH: predict3(0.0, 0.0, 0.0) = 205.000000, want 5.000000"
		if !strings.Contains(out, wantA) {
			t.Errorf("missing expected prediction A mismatch in output:\n%s", out)
		}
		if !strings.Contains(out, wantB) {
			t.Errorf("missing expected prediction B mismatch in output:\n%s", out)
		}
		if !strings.Contains(out, "CLEANUP_RECEIPT "+wantCleanupJSON) {
			t.Errorf("missing expected cleanup receipt in output:\n%s", out)
		}
		for _, bad := range []string{"panic:", "fatal error:", "runtime error:", "SIGSEGV", "SIGABRT", "test timed out"} {
			if strings.Contains(out, bad) {
				t.Fatalf("unexpected crash marker in output: %s", bad)
			}
		}
		// Ordinary qualification classifier must reject multi-failure scenario
		wantMismatch := "predict3(1.5, -2.25, 4.0) = 1.000000, want -2.750000"
		ok, reason := classifyChildOutput(out, code, wantMismatch)
		if ok {
			t.Fatalf("classifier accepted composed swap+B failure output:\n%s", out)
		}
		t.Logf("composed swap+B correctly rejected by classifier: %s", reason)
	})

	t.Run("mutant_omit_close_with_pred_fail_rejected", func(t *testing.T) {
		out, code := runChildConsumer(t, "mutant_omit_close_with_pred_fail")
		t.Logf("mutant_omit_close_with_pred_fail raw output:\n%s", out)
		if code != 1 {
			t.Fatalf("composed omit_close+pred fail exited %d, want 1\n%s", code, out)
		}
		// Verify prediction failure and withheld ownership lines were emitted without crash
		wantPred := "SEMANTIC_MISMATCH: predict3(0.0, 0.0, 0.0) = 205.000000, want 5.000000"
		wantWithheld := "OWNERSHIP_FAILURE: prediction/setup assertions failed before ownership verification"
		if !strings.Contains(out, wantPred) {
			t.Errorf("missing expected prediction failure in output:\n%s", out)
		}
		if !strings.Contains(out, wantWithheld) {
			t.Errorf("missing expected withheld-ownership failure line in output:\n%s", out)
		}
		if strings.Contains(out, "OWNERSHIP_RECEIPT ") {
			t.Errorf("unexpected OWNERSHIP_RECEIPT present when prediction assertions failed:\n%s", out)
		}
		for _, bad := range []string{"panic:", "fatal error:", "runtime error:", "SIGSEGV", "SIGABRT", "test timed out"} {
			if strings.Contains(out, bad) {
				t.Fatalf("unexpected crash marker in output: %s", bad)
			}
		}
		// Ordinary ownership classifier must reject run with withheld receipt
		wantFailure := "pre-repair deinit delta = 0, want 1 (omitted close detected)"
		ok, reason := classifyOwnershipFailure(out, code, wantFailure)
		if ok {
			t.Fatalf("ownership classifier accepted failure with broken prediction:\n%s", out)
		}
		t.Logf("composed omit_close+pred fail correctly rejected by classifier: %s", reason)
	})
}

func TestClassifier_Controls(t *testing.T) {
	wantMismatch := "predict3(1.5, -2.25, 4.0) = 1.000000, want -2.750000"
	validOutput := fmt.Sprintf("SEMANTIC_MISMATCH: %s\nCLEANUP_RECEIPT %s\n", wantMismatch, wantCleanupJSON)

	t.Run("valid_passes", func(t *testing.T) {
		ok, reason := classifyChildOutput(validOutput, 1, wantMismatch)
		if !ok {
			t.Fatalf("validOutput rejected: %s", reason)
		}
	})

	t.Run("marker_then_crash", func(t *testing.T) {
		crashed := validOutput + "fatal error: runtime error: invalid memory address or nil pointer dereference\nSIGSEGV\n"
		ok, _ := classifyChildOutput(crashed, 1, wantMismatch)
		if ok {
			t.Fatal("classifier accepted crashed child output")
		}
	})

	t.Run("marker_then_timeout", func(t *testing.T) {
		timedOut := validOutput + "test timed out\n"
		ok, _ := classifyChildOutput(timedOut, 1, wantMismatch)
		if ok {
			t.Fatal("classifier accepted timeout marker in child output")
		}
	})

	t.Run("wrong_exit_code", func(t *testing.T) {
		for _, code := range []int{0, 2, 3, 137, 139} {
			ok, _ := classifyChildOutput(validOutput, code, wantMismatch)
			if ok {
				t.Fatalf("classifier accepted exit code %d", code)
			}
		}
	})

	t.Run("duplicate_cleanup_receipt", func(t *testing.T) {
		dup := validOutput + fmt.Sprintf("CLEANUP_RECEIPT %s\n", wantCleanupJSON)
		ok, _ := classifyChildOutput(dup, 1, wantMismatch)
		if ok {
			t.Fatal("classifier accepted duplicate cleanup receipt")
		}
	})

	t.Run("partial_cleanup_receipt", func(t *testing.T) {
		partial := fmt.Sprintf("SEMANTIC_MISMATCH: %s\nCLEANUP_RECEIPT %s\n", wantMismatch, `{"adapter_closed":true,"handle_closed":false,"deinits_verified":true,"checked_workload":3}`)
		ok, _ := classifyChildOutput(partial, 1, wantMismatch)
		if ok {
			t.Fatal("classifier accepted partial cleanup receipt")
		}
	})

	t.Run("missing_workload", func(t *testing.T) {
		incomplete := fmt.Sprintf("SEMANTIC_MISMATCH: %s\nCLEANUP_RECEIPT %s\n", wantMismatch, `{"adapter_closed":true,"handle_closed":true,"deinits_verified":true,"checked_workload":2}`)
		ok, _ := classifyChildOutput(incomplete, 1, wantMismatch)
		if ok {
			t.Fatal("classifier accepted incomplete workload")
		}
	})

	t.Run("ownership_valid_passes", func(t *testing.T) {
		failure := "pre-repair deinit delta = 0, want 1 (omitted close detected)"
		own := fmt.Sprintf("OWNERSHIP_FAILURE: %s\nOWNERSHIP_RECEIPT %s\n", failure, wantOwnershipJSON)
		ok, reason := classifyOwnershipFailure(own, 1, failure)
		if !ok {
			t.Fatalf("valid ownership rejected: %s", reason)
		}
	})

	t.Run("ownership_missing_pre_repair_observation", func(t *testing.T) {
		failure := "pre-repair deinit delta = 0, want 1 (omitted close detected)"
		own := fmt.Sprintf("OWNERSHIP_FAILURE: %s\nOWNERSHIP_RECEIPT %s\n", failure, `{"repaired":true,"post_repair_delta":1,"handle_closed":true,"checked_workload":3}`)
		ok, _ := classifyOwnershipFailure(own, 1, failure)
		if ok {
			t.Fatal("ownership classifier accepted missing pre_repair_delta")
		}
	})

	t.Run("ownership_unrelated_error", func(t *testing.T) {
		unrelated := "coremlservice error: open library: dlopen no such file\nexit status 1\n"
		ok, _ := classifyOwnershipFailure(unrelated, 1, "pre-repair deinit delta = 0, want 1 (omitted close detected)")
		if ok {
			t.Fatal("ownership classifier accepted unrelated dlopen error")
		}
	})

	t.Run("duplicate_positive_receipt", func(t *testing.T) {
		validPositive := fmt.Sprintf("CLEANUP_RECEIPT %s\nCOREML_RECEIPT %s\n", wantCleanupJSON, wantCoreMLReceiptJSON)
		dup := validPositive + fmt.Sprintf("CLEANUP_RECEIPT %s\n", wantCleanupJSON)
		ok, _ := validatePositiveConsumerOutput(t, "test", dup, 0)
		if ok {
			t.Fatal("positive validator accepted duplicate cleanup receipt")
		}
	})

	t.Run("partial_noop_receipt", func(t *testing.T) {
		partial := fmt.Sprintf("CLEANUP_RECEIPT %s\nCOREML_RECEIPT %s\n", wantCleanupJSON, `{"library_open":true,"checked_workload":3,"discriminating_pass":true}`)
		ok, _ := validatePositiveConsumerOutput(t, "test", partial, 0)
		if ok {
			t.Fatal("positive validator accepted partial coreml receipt")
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
		MinimumMacOS string   `json:"minimum_macos"`
		Interface    string   `json:"interface"`
		Library      string   `json:"library"`
		Module       string   `json:"module"`
		SwiftFlags   []string `json:"swiftflags"`
		Files        []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(origManifestBytes, &man); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}

	// Live manifest must list exactly 3 unique emitted files
	if len(man.Files) != 3 {
		t.Fatalf("manifest files count = %d, want 3 (empty or incomplete file list)", len(man.Files))
	}
	remaining := map[string]bool{
		"conformance.json":          true,
		"coremlservice.gen.go":      true,
		"coremlservice.gen_test.go": true,
	}
	for _, f := range man.Files {
		if !remaining[f.Name] {
			t.Fatalf("unexpected or duplicate manifest file: %q", f.Name)
		}
		delete(remaining, f.Name)
	}
	if len(remaining) != 0 {
		t.Fatalf("unexhausted expected manifest files: %v", remaining)
	}

	// Duplicate-name control: verify three copies of a valid name are rejected
	testSeen := func(files []string) error {
		rem := map[string]bool{
			"conformance.json":          true,
			"coremlservice.gen.go":      true,
			"coremlservice.gen_test.go": true,
		}
		if len(files) != 3 {
			return fmt.Errorf("count = %d, want 3", len(files))
		}
		for _, name := range files {
			if !rem[name] {
				return fmt.Errorf("unexpected or duplicate file: %q", name)
			}
			delete(rem, name)
		}
		if len(rem) != 0 {
			return fmt.Errorf("unexhausted: %v", rem)
		}
		return nil
	}
	if err := testSeen([]string{"coremlservice.gen.go", "coremlservice.gen.go", "coremlservice.gen.go"}); err == nil {
		t.Fatal("manifest check accepted duplicate file entries")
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

	// 2. Execute tests against the replayed generated package artifact using Go dependency workflow
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("repoRoot: %v", err)
	}
	goModContent := fmt.Sprintf("module coremlservice\n\ngo 1.25.0\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => %s\n", repoRoot)
	if err := os.WriteFile(filepath.Join(replayDir, "go.mod"), []byte(goModContent), 0o644); err != nil {
		t.Fatalf("write replay go.mod: %v", err)
	}

	tidyCmd := exec.Command("go", "mod", "tidy")
	tidyCmd.Dir = replayDir
	tidyCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := tidyCmd.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy failed in replayDir: %v\n%s", err, out)
	}

	testCmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-run", "^TestDifferential$", "-v", ".")
	testCmd.Dir = replayDir
	testCmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	testOut, err := testCmd.CombinedOutput()
	t.Logf("replayed TestDifferential output:\n%s", testOut)
	if err != nil {
		t.Fatalf("replayed package tests failed: %v\n%s", err, testOut)
	}
	if !strings.Contains(string(testOut), "--- PASS: TestDifferential") {
		t.Fatalf("replayed TestDifferential was not executed or did not pass:\n%s", testOut)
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

	// Cross-check the two shared expected outputs against the live oracle
	outputStr := string(out)
	if !strings.Contains(outputStr, "output.scalar=-2.750000") {
		t.Errorf("oracle output missing expected shared output -2.750000:\n%s", outputStr)
	}
	if !strings.Contains(outputStr, "output.zero=5.000000") {
		t.Errorf("oracle output missing expected shared zero output 5.000000:\n%s", outputStr)
	}
	if !strings.Contains(outputStr, "inputName=input") {
		t.Errorf("oracle output missing inputName=input:\n%s", outputStr)
	}
	if !strings.Contains(outputStr, "outputName=output") {
		t.Errorf("oracle output missing outputName=output:\n%s", outputStr)
	}
}
