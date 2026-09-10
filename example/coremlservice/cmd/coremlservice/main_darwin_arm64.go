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
)

// CleanupReceipt records deterministic resource reclamation status.
type CleanupReceipt struct {
	AdapterClosed   bool `json:"adapter_closed"`
	HandleClosed    bool `json:"handle_closed"`
	DeinitsVerified bool `json:"deinits_verified"`
}

// ConsumerReceipt records machine-verifiable facts about the CoreML prediction run.
type ConsumerReceipt struct {
	LibraryOpen        bool      `json:"library_open"`
	UnloadedPredictNaN bool      `json:"unloaded_predict_nan"`
	InvalidModelError  bool      `json:"invalid_model_error"`
	ModelLoaded        bool      `json:"model_loaded"`
	DiscriminatingPass bool      `json:"discriminating_pass"`
	Predictions        []float64 `json:"predictions"`
	DeinitsVerified    bool      `json:"deinits_verified"`
	ClosedChecksPass   bool      `json:"closed_checks_pass"`
}

func checkScalar(got, want, tol float64) error {
	if math.IsNaN(got) {
		return errors.New("value is NaN, want finite value")
	}
	if math.IsInf(got, 0) {
		return errors.New("value is Inf, want finite value")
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
	var semanticErr error

	// 1. Initial unloaded checks: IsLoaded should be false, Predict3 should return NaN
	loaded, err := service.IsLoaded()
	if err != nil {
		semanticErr = fmt.Errorf("initial is_loaded check: %w", err)
	} else if loaded {
		semanticErr = errors.New("service initially reported loaded before model load")
	}

	if semanticErr == nil {
		unloadedPred, err := service.Predict3(1.0, 2.0, 3.0)
		if err != nil {
			semanticErr = fmt.Errorf("predict before load: %w", err)
		} else if !math.IsNaN(unloadedPred) {
			semanticErr = fmt.Errorf("predict before load = %f, want NaN", unloadedPred)
		} else {
			receipt.UnloadedPredictNaN = true
		}
	}

	// 2. Invalid model load: should return -1 and remain unloaded
	if semanticErr == nil {
		invRes, err := service.LoadModel("/nonexistent/file/path/model.mlmodelc")
		if err != nil {
			semanticErr = fmt.Errorf("invalid load model: %w", err)
		} else if invRes != -1 {
			semanticErr = fmt.Errorf("invalid load result = %d, want -1", invRes)
		} else {
			loadedAfterInv, err := service.IsLoaded()
			if err != nil {
				semanticErr = fmt.Errorf("check is_loaded after invalid load: %w", err)
			} else if loadedAfterInv {
				semanticErr = errors.New("service reported loaded after invalid load")
			} else {
				receipt.InvalidModelError = true
			}
		}
	}

	// 3. Valid model load: should return 0 and set IsLoaded to true
	if semanticErr == nil {
		loadRes, err := service.LoadModel(absModel)
		if err != nil {
			semanticErr = fmt.Errorf("valid load model: %w", err)
		} else if loadRes != 0 {
			semanticErr = fmt.Errorf("valid load result = %d, want 0", loadRes)
		} else {
			loadedValid, err := service.IsLoaded()
			if err != nil {
				semanticErr = fmt.Errorf("check is_loaded after valid load: %w", err)
			} else if !loadedValid {
				semanticErr = errors.New("service reported not loaded after valid model load")
			} else {
				receipt.ModelLoaded = true
			}
		}
	}

	// 4. Predictions on discriminating inputs
	// Model formula: y = 2*x0 + 3*x1 - x2 + 5
	// Discriminating cases:
	// A: [1.5, -2.25, 4.0] -> -2.75
	// B: [0.0, 0.0, 0.0] -> 5.0
	// C: [1.0, 2.0, 3.0] -> 10.0
	var predA, predB, predC float64
	if semanticErr == nil {
		x0A, x1A, x2A := 1.5, -2.25, 4.0
		if arm == "noop" {
			// Full-work null/no-op arm: identity transformation (+0.0)
			x0A += 0.0
			x1A += 0.0
			x2A += 0.0
		} else if arm == "mutant_swap" {
			// Planted mutation: swap x0 and x1
			// Expected prediction becomes: 2(-2.25) + 3(1.5) - 4.0 + 5.0 = 1.000000 != -2.750000
			x0A, x1A = x1A, x0A
		}

		predA, err = service.Predict3(x0A, x1A, x2A)
		if err != nil {
			semanticErr = fmt.Errorf("predict A call: %w", err)
		} else if arm == "mutant_nan" {
			// Planted mutation: simulate NaN return on inference
			predA = math.NaN()
		}

		if semanticErr == nil {
			if err := checkScalar(predA, -2.75, 1e-5); err != nil {
				if math.IsNaN(predA) {
					semanticErr = errors.New("predict3 returned NaN, want finite value -2.750000")
				} else {
					semanticErr = fmt.Errorf("predict3(1.5, -2.25, 4.0) = %f, want -2.750000", predA)
				}
			}
		}
	}

	if semanticErr == nil {
		predB, err = service.Predict3(0.0, 0.0, 0.0)
		if err != nil {
			semanticErr = fmt.Errorf("predict B call: %w", err)
		} else if err := checkScalar(predB, 5.0, 1e-5); err != nil {
			semanticErr = fmt.Errorf("predict3(0.0, 0.0, 0.0) = %f, want 5.000000", predB)
		}
	}

	if semanticErr == nil {
		predC, err = service.Predict3(1.0, 2.0, 3.0)
		if err != nil {
			semanticErr = fmt.Errorf("predict C call: %w", err)
		} else if err := checkScalar(predC, 10.0, 1e-5); err != nil {
			semanticErr = fmt.Errorf("predict3(1.0, 2.0, 3.0) = %f, want 10.000000", predC)
		}
	}

	if semanticErr == nil {
		receipt.DiscriminatingPass = true
		receipt.Predictions = []float64{predA, predB, predC}
	}

	// 5. Cleanup & Teardown
	cleanup := CleanupReceipt{}
	var cleanupErr error

	if arm == "mutant_omit_close" {
		// Omit service.Close() to simulate leak
		cleanup.AdapterClosed = false
	} else {
		if err := service.Close(); err != nil {
			cleanupErr = fmt.Errorf("close service: %w", err)
		} else {
			cleanup.AdapterClosed = true
		}
	}

	afterDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		if cleanupErr == nil {
			cleanupErr = fmt.Errorf("get post-close deinits: %w", err)
		}
	} else {
		if afterDeinits == beforeDeinits+1 {
			cleanup.DeinitsVerified = true
			receipt.DeinitsVerified = true
		} else {
			if arm == "mutant_omit_close" {
				semanticErr = fmt.Errorf("omitted close deinit delta = %d, want 1", afterDeinits-beforeDeinits)
			} else if cleanupErr == nil {
				cleanupErr = fmt.Errorf("deinits = %d, want %d", afterDeinits, beforeDeinits+1)
			}
		}
	}

	// Verify post-close rejected if adapter closed
	if cleanup.AdapterClosed {
		if _, err := service.Predict3(0, 0, 0); errors.Is(err, swiftcall.ErrClosed) {
			receipt.ClosedChecksPass = true
		} else if cleanupErr == nil {
			cleanupErr = fmt.Errorf("call on closed service = %v, want ErrClosed", err)
		}
	}

	// Close handle explicitly
	if err := lib.Close(); err != nil {
		if cleanupErr == nil {
			cleanupErr = fmt.Errorf("close handle: %w", err)
		}
	} else {
		cleanup.HandleClosed = true
	}

	// 6. Report outcomes
	if semanticErr != nil {
		// Output mismatch line exactly once
		fmt.Printf("SEMANTIC_MISMATCH: %v\n", semanticErr)
		if cleanup.AdapterClosed && cleanup.HandleClosed && cleanup.DeinitsVerified {
			cb, _ := json.Marshal(cleanup)
			fmt.Printf("CLEANUP_RECEIPT %s\n", cb)
		}
		os.Exit(1)
	}

	if cleanupErr != nil {
		fmt.Fprintf(os.Stderr, "cleanup error: %v\n", cleanupErr)
		os.Exit(1)
	}

	cb, _ := json.Marshal(cleanup)
	fmt.Printf("CLEANUP_RECEIPT %s\n", cb)

	rb, _ := json.Marshal(receipt)
	fmt.Printf("COREML_RECEIPT %s\n", rb)

	return nil
}
