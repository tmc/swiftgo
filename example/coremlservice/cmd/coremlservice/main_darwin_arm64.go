//go:build darwin && arm64 && coremlservice

// Command coremlservice exercises the SwiftGo CoreML linear prediction consumer.
//
// Build the helper library and generated bindings with ./build.sh before running this command.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/tmc/swiftgo/example/coremlservice/generated/coremlservice"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	defaultLibraryPath = "example/coremlservice/build/libcoremlservice.dylib"
	defaultModelPath   = "example/coremlservice/build/f0-linear.mlmodelc"
	expectedWorkload   = 3
)

// CleanupReceipt records deterministic resource reclamation and workload execution facts.
type CleanupReceipt struct {
	AdapterClosed   bool `json:"adapter_closed"`
	HandleClosed    bool `json:"handle_closed"`
	DeinitsVerified bool `json:"deinits_verified"`
	CheckedWorkload int  `json:"checked_workload"`
}

// OwnershipReceipt records pre-repair failure observation and post-repair verified reclamation.
type OwnershipReceipt struct {
	PreRepairDelta  int  `json:"pre_repair_delta"`
	Repaired        bool `json:"repaired"`
	PostRepairDelta int  `json:"post_repair_delta"`
	HandleClosed    bool `json:"handle_closed"`
	CheckedWorkload int  `json:"checked_workload"`
}

// ConsumerReceipt records machine-verifiable facts about the CoreML prediction run.
type ConsumerReceipt struct {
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

func checkScalar(got, want, tol float64) error {
	if math.IsNaN(got) {
		return errors.New("value is NaN, want finite scalar")
	}
	if math.IsInf(got, 0) {
		return errors.New("value is Inf, want finite scalar")
	}
	if math.Abs(got-want) > tol {
		return fmt.Errorf("got %f, want %f", got, want)
	}
	return nil
}

func resolvePath(p string, candidates ...string) string {
	for _, cand := range candidates {
		if _, err := os.Stat(cand); err == nil {
			if abs, err := filepath.Abs(cand); err == nil {
				return abs
			}
			return cand
		}
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func main() {
	rawModel := defaultModelPath
	if len(os.Args) > 1 {
		rawModel = os.Args[1]
	}
	modelPath := resolvePath(rawModel,
		rawModel,
		filepath.Join("build", "f0-linear.mlmodelc"),
		filepath.Join("example", "coremlservice", "build", "f0-linear.mlmodelc"),
	)
	libPath := resolvePath(defaultLibraryPath,
		defaultLibraryPath,
		filepath.Join("build", "libcoremlservice.dylib"),
		filepath.Join("example", "coremlservice", "build", "libcoremlservice.dylib"),
	)
	arm := os.Getenv("COREML_ARM")
	if arm == "" {
		arm = "green"
	}
	if err := execute(libPath, modelPath, arm); err != nil {
		fmt.Fprintf(os.Stderr, "coremlservice error: %v\n", err)
		os.Exit(1)
	}
}

func execute(libPath, modelPath, arm string) error {
	absLib, err := filepath.Abs(libPath)
	if err != nil {
		return fmt.Errorf("resolve library path: %w", err)
	}
	absModel, err := filepath.Abs(modelPath)
	if err != nil {
		return fmt.Errorf("resolve model path: %w", err)
	}

	lib, err := coremlservice.Open(absLib)
	if err != nil {
		return fmt.Errorf("open library: %w", err)
	}

	beforeDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		_ = lib.Close()
		return fmt.Errorf("baseline deinits: %w", err)
	}

	service, err := lib.NewCoreMLLinearService()
	if err != nil {
		_ = lib.Close()
		return fmt.Errorf("new service: %w", err)
	}

	receipt := ConsumerReceipt{LibraryOpen: true}
	var semanticErrors []string

	// 1. Initial unloaded checks
	loaded, err := service.IsLoaded()
	if err != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("initial is_loaded check: %v", err))
	} else if loaded {
		semanticErrors = append(semanticErrors, "service initially reported loaded before model load")
	}

	unloadedPred, err := service.Predict3(1.0, 2.0, 3.0)
	if err != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict before load: %v", err))
	} else if !math.IsNaN(unloadedPred) {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict before load = %f, want NaN", unloadedPred))
	} else {
		receipt.UnloadedPredictNaN = true
	}

	// 2. Invalid model load
	invRes, err := service.LoadModel("/nonexistent/file/path/model.mlmodelc")
	if err != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("invalid load model call: %v", err))
	} else if invRes != -1 {
		semanticErrors = append(semanticErrors, fmt.Sprintf("invalid load result = %d, want -1", invRes))
	} else {
		loadedAfterInv, err := service.IsLoaded()
		if err != nil {
			semanticErrors = append(semanticErrors, fmt.Sprintf("check is_loaded after invalid load: %v", err))
		} else if loadedAfterInv {
			semanticErrors = append(semanticErrors, "service reported loaded after invalid load")
		} else {
			receipt.InvalidModelError = true
		}
	}

	// 3. Valid model load
	loadRes, err := service.LoadModel(absModel)
	if err != nil {
		_ = service.Close()
		_ = lib.Close()
		return fmt.Errorf("valid load model operational failure: %w", err)
	}
	if loadRes != 0 {
		_ = service.Close()
		_ = lib.Close()
		return fmt.Errorf("valid load model result = %d, want 0", loadRes)
	}
	loadedValid, err := service.IsLoaded()
	if err != nil {
		_ = service.Close()
		_ = lib.Close()
		return fmt.Errorf("check is_loaded operational failure: %w", err)
	}
	if !loadedValid {
		_ = service.Close()
		_ = lib.Close()
		return errors.New("service reported not loaded after valid model load")
	}
	receipt.ModelLoaded = true

	// 4. Numerical Workload Execution
	// Model formula: y = 2*x0 + 3*x1 - x2 + 5
	// Always execute all three predictions A, B, C regardless of earlier mismatches.
	checkedWorkload := 0

	// Prediction A: [1.5, -2.25, 4.0] -> expected -2.75
	x0A, x1A, x2A := 1.5, -2.25, 4.0
	if arm == "noop" {
		// Full-work no-op arm: identity transform (+0.0)
		x0A += 0.0
		x1A += 0.0
		x2A += 0.0
	} else if arm == "mutant_swap" || arm == "mutant_swap_and_b_fail" {
		// Planted mutation: swap x0 and x1
		// Model evaluates: 2(-2.25) + 3(1.5) - 4.0 + 5.0 = 1.000000 != -2.750000
		x0A, x1A = x1A, x0A
	}

	predA, err := service.Predict3(x0A, x1A, x2A)
	if err != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict A call: %v", err))
	} else if arm == "mutant_nan" {
		// Planted mutation: simulate NaN return on inference
		predA = math.NaN()
	}
	checkedWorkload++
	if err == nil {
		if checkErr := checkScalar(predA, -2.75, 1e-5); checkErr != nil {
			if math.IsNaN(predA) {
				semanticErrors = append(semanticErrors, "predict3 returned NaN, want finite value -2.750000")
			} else {
				semanticErrors = append(semanticErrors, fmt.Sprintf("predict3(1.5, -2.25, 4.0) = %f, want -2.750000", predA))
			}
		}
	}

	// Prediction B: [0.0, 0.0, 0.0] -> expected 5.0
	xB0, xB1, xB2 := 0.0, 0.0, 0.0
	if arm == "mutant_swap_and_b_fail" || arm == "mutant_omit_close_with_pred_fail" {
		xB0 = 100.0 // Planted failure in prediction B: 2(100) + 5 = 205 != 5
	}
	predB, err := service.Predict3(xB0, xB1, xB2)
	checkedWorkload++
	if err != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict B call: %v", err))
	} else if checkErr := checkScalar(predB, 5.0, 1e-5); checkErr != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict3(0.0, 0.0, 0.0) = %f, want 5.000000", predB))
	}

	// Prediction C: [1.0, 2.0, 3.0] -> expected 10.0
	predC, err := service.Predict3(1.0, 2.0, 3.0)
	checkedWorkload++
	if err != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict C call: %v", err))
	} else if checkErr := checkScalar(predC, 10.0, 1e-5); checkErr != nil {
		semanticErrors = append(semanticErrors, fmt.Sprintf("predict3(1.0, 2.0, 3.0) = %f, want 10.000000", predC))
	}

	receipt.CheckedWorkload = checkedWorkload
	if len(semanticErrors) == 0 {
		receipt.DiscriminatingPass = true
		receipt.Predictions = []float64{predA, predB, predC}
	}

	// 5. Teardown and Ownership Verification
	if arm == "mutant_omit_close" || arm == "mutant_omit_close_with_pred_fail" {
		if len(semanticErrors) > 0 {
			// Fail ownership credit if any prediction or setup errors occurred
			for _, semErr := range semanticErrors {
				fmt.Printf("SEMANTIC_MISMATCH: %s\n", semErr)
			}
			fmt.Printf("OWNERSHIP_FAILURE: prediction/setup assertions failed before ownership verification\n")
			// Still repair resources so they are not leaked
			_ = service.Close()
			_ = lib.Close()
			os.Exit(1)
		}
		// Omitted-close control:
		// Step A: Observe adapter still live (pre-repair delta must be 0)
		midDeinits, midErr := lib.CoremlServiceDeinitCount()
		if midErr != nil {
			_ = service.Close()
			_ = lib.Close()
			return fmt.Errorf("observe pre-repair deinits: %w", midErr)
		}
		preRepairDelta := midDeinits - beforeDeinits
		if preRepairDelta != 0 {
			_ = service.Close()
			_ = lib.Close()
			return fmt.Errorf("pre-repair deinit delta = %d, want 0", preRepairDelta)
		}

		// Step B: Record ownership failure
		fmt.Printf("OWNERSHIP_FAILURE: pre-repair deinit delta = 0, want 1 (omitted close detected)\n")

		// Step C: Perform exact service.Close repair
		if err := service.Close(); err != nil {
			_ = lib.Close()
			return fmt.Errorf("exact service close repair: %w", err)
		}

		// Step D: Observe post-repair deinit delta is now 1
		postDeinits, postErr := lib.CoremlServiceDeinitCount()
		if postErr != nil {
			_ = lib.Close()
			return fmt.Errorf("observe post-repair deinits: %w", postErr)
		}
		postRepairDelta := postDeinits - beforeDeinits
		if postRepairDelta != 1 {
			_ = lib.Close()
			return fmt.Errorf("post-repair deinit delta = %d, want 1", postRepairDelta)
		}

		// Step E: Close library handle explicitly
		if err := lib.Close(); err != nil {
			return fmt.Errorf("close handle after repair: %w", err)
		}

		// Step F: Emit OWNERSHIP_RECEIPT and exit 1
		ownReceipt := OwnershipReceipt{
			PreRepairDelta:  preRepairDelta,
			Repaired:        true,
			PostRepairDelta: postRepairDelta,
			HandleClosed:    true,
			CheckedWorkload: checkedWorkload,
		}
		ob, _ := json.Marshal(ownReceipt)
		fmt.Printf("OWNERSHIP_RECEIPT %s\n", ob)
		os.Exit(1)
	}

	// Standard teardown path (green, noop, mutant_swap, mutant_nan)
	cleanup := CleanupReceipt{CheckedWorkload: checkedWorkload}
	var cleanupFailures []string

	if err := service.Close(); err != nil {
		cleanupFailures = append(cleanupFailures, fmt.Sprintf("service.Close(): %v", err))
	} else {
		cleanup.AdapterClosed = true
	}

	afterDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		cleanupFailures = append(cleanupFailures, fmt.Sprintf("CoremlServiceDeinitCount(): %v", err))
	} else if afterDeinits != beforeDeinits+1 {
		cleanupFailures = append(cleanupFailures, fmt.Sprintf("deinit delta = %d, want 1", afterDeinits-beforeDeinits))
	} else {
		cleanup.DeinitsVerified = true
		receipt.DeinitsVerified = true
	}

	// Verify post-close rejected if adapter closed
	if cleanup.AdapterClosed {
		if _, err := service.Predict3(0, 0, 0); errors.Is(err, swiftcall.ErrClosed) {
			receipt.ClosedChecksPass = true
		} else {
			cleanupFailures = append(cleanupFailures, fmt.Sprintf("call on closed service = %v, want ErrClosed", err))
		}
	}

	// Explicit handle close
	if err := lib.Close(); err != nil {
		cleanupFailures = append(cleanupFailures, fmt.Sprintf("lib.Close(): %v", err))
	} else {
		cleanup.HandleClosed = true
	}

	fullCleanupValid := cleanup.AdapterClosed && cleanup.HandleClosed && cleanup.DeinitsVerified && receipt.ClosedChecksPass && len(cleanupFailures) == 0

	// Report outcomes
	if len(semanticErrors) > 0 {
		// Output every semantic mismatch line
		for _, semErr := range semanticErrors {
			fmt.Printf("SEMANTIC_MISMATCH: %s\n", semErr)
		}
		if fullCleanupValid {
			cb, _ := json.Marshal(cleanup)
			fmt.Printf("CLEANUP_RECEIPT %s\n", cb)
		} else {
			fmt.Printf("CLEANUP_FAILURE: %v\n", cleanupFailures)
		}
		os.Exit(1)
	}

	if !fullCleanupValid {
		fmt.Printf("CLEANUP_FAILURE: %v\n", cleanupFailures)
		os.Exit(1)
	}

	cb, _ := json.Marshal(cleanup)
	fmt.Printf("CLEANUP_RECEIPT %s\n", cb)

	rb, _ := json.Marshal(receipt)
	fmt.Printf("COREML_RECEIPT %s\n", rb)

	return nil
}
