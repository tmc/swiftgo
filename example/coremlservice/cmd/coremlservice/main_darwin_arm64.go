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

// Receipt records machine-verifiable facts about the CoreML prediction run.
type Receipt struct {
	LibraryOpen          bool      `json:"library_open"`
	NoopSuccess          bool      `json:"noop_success"`
	UnloadedPredictNaN   bool      `json:"unloaded_predict_nan"`
	InvalidModelError    bool      `json:"invalid_model_error"`
	ModelLoaded          bool      `json:"model_loaded"`
	DiscriminatingPass   bool      `json:"discriminating_pass"`
	Predictions          []float64 `json:"predictions"`
	SemanticNegativePass bool      `json:"semantic_negative_pass"`
	DeinitsVerified      bool      `json:"deinits_verified"`
	ClosedChecksPass     bool      `json:"closed_checks_pass"`
}

func main() {
	modelPath := defaultModelPath
	if len(os.Args) > 1 {
		modelPath = os.Args[1]
	}
	r, err := run(defaultLibraryPath, modelPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "coremlservice: %v\n", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		fmt.Fprintf(os.Stderr, "coremlservice: encode receipt: %v\n", err)
		os.Exit(1)
	}
}

func run(libPath, modelPath string) (*Receipt, error) {
	absLib, err := filepath.Abs(libPath)
	if err != nil {
		return nil, fmt.Errorf("resolve library path: %w", err)
	}
	absModel, err := filepath.Abs(modelPath)
	if err != nil {
		return nil, fmt.Errorf("resolve model path: %w", err)
	}

	lib, err := coremlservice.Open(absLib)
	if err != nil {
		return nil, fmt.Errorf("open library: %w", err)
	}
	defer lib.Close()

	r := &Receipt{LibraryOpen: true}

	beforeDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		return nil, fmt.Errorf("get baseline deinits: %w", err)
	}

	service, err := lib.NewCoreMLLinearService()
	if err != nil {
		return nil, fmt.Errorf("new service: %w", err)
	}

	// 1. No-op control
	noopVal, err := service.Noop()
	if err != nil {
		return nil, fmt.Errorf("noop call: %w", err)
	}
	if noopVal != 0 {
		return nil, fmt.Errorf("noop = %d, want 0", noopVal)
	}
	r.NoopSuccess = true

	// 2. Unloaded state check: IsLoaded should be false, Predict3 should return NaN
	loaded, err := service.IsLoaded()
	if err != nil {
		return nil, fmt.Errorf("check initial is_loaded: %w", err)
	}
	if loaded {
		return nil, errors.New("service initially reported loaded before model load")
	}

	unloadedPred, err := service.Predict3(1.0, 2.0, 3.0)
	if err != nil {
		return nil, fmt.Errorf("predict before load: %w", err)
	}
	if !math.IsNaN(unloadedPred) {
		return nil, fmt.Errorf("predict before load = %f, want NaN", unloadedPred)
	}
	r.UnloadedPredictNaN = true

	// 3. Invalid model load: should return -1 and remain unloaded
	invRes, err := service.LoadModel("/nonexistent/file/path/model.mlmodelc")
	if err != nil {
		return nil, fmt.Errorf("invalid load model: %w", err)
	}
	if invRes != -1 {
		return nil, fmt.Errorf("invalid load result = %d, want -1", invRes)
	}
	loadedAfterInv, err := service.IsLoaded()
	if err != nil {
		return nil, fmt.Errorf("check is_loaded after invalid load: %w", err)
	}
	if loadedAfterInv {
		return nil, errors.New("service reported loaded after invalid load")
	}
	r.InvalidModelError = true

	// 4. Valid model load: should return 0 and set IsLoaded to true
	loadRes, err := service.LoadModel(absModel)
	if err != nil {
		return nil, fmt.Errorf("valid load model: %w", err)
	}
	if loadRes != 0 {
		return nil, fmt.Errorf("valid load result = %d, want 0", loadRes)
	}
	loadedValid, err := service.IsLoaded()
	if err != nil {
		return nil, fmt.Errorf("check is_loaded after valid load: %w", err)
	}
	if !loadedValid {
		return nil, errors.New("service reported not loaded after valid model load")
	}
	r.ModelLoaded = true

	// 5. Discriminating inputs
	// Model computes: y = 2*x0 + 3*x1 - x2 + 5
	// Case A: [1.5, -2.25, 4.0] -> 2(1.5) + 3(-2.25) - 4.0 + 5.0 = 3 - 6.75 - 4 + 5 = -2.75
	predA, err := service.Predict3(1.5, -2.25, 4.0)
	if err != nil {
		return nil, fmt.Errorf("predict A: %w", err)
	}
	if math.Abs(predA-(-2.75)) > 1e-5 {
		return nil, fmt.Errorf("predict A = %f, want -2.75", predA)
	}

	// Case B: [0.0, 0.0, 0.0] -> 5.0
	predB, err := service.Predict3(0.0, 0.0, 0.0)
	if err != nil {
		return nil, fmt.Errorf("predict B: %w", err)
	}
	if math.Abs(predB-5.0) > 1e-5 {
		return nil, fmt.Errorf("predict B = %f, want 5.0", predB)
	}

	// Case C: [1.0, 2.0, 3.0] -> 2(1) + 3(2) - 3 + 5 = 10.0
	predC, err := service.Predict3(1.0, 2.0, 3.0)
	if err != nil {
		return nil, fmt.Errorf("predict C: %w", err)
	}
	if math.Abs(predC-10.0) > 1e-5 {
		return nil, fmt.Errorf("predict C = %f, want 10.0", predC)
	}

	r.DiscriminatingPass = true
	r.Predictions = []float64{predA, predB, predC}

	// 6. Semantic negative control: probe wrong expectation and verify detection
	const wrongExpectation = 999.0
	if math.Abs(predA-wrongExpectation) < 1e-5 {
		return nil, errors.New("semantic negative failed: prediction unexpectedly matched wrong expectation")
	}
	r.SemanticNegativePass = true

	// 7. Cleanup & ARC deallocation check
	if err := service.Close(); err != nil {
		return nil, fmt.Errorf("close service: %w", err)
	}
	afterDeinits, err := lib.CoremlServiceDeinitCount()
	if err != nil {
		return nil, fmt.Errorf("get post-close deinits: %w", err)
	}
	if afterDeinits != beforeDeinits+1 {
		return nil, fmt.Errorf("deinits = %d, want %d", afterDeinits, beforeDeinits+1)
	}
	r.DeinitsVerified = true

	// 8. Closed calls reject with ErrClosed
	if _, err := service.Predict3(0, 0, 0); !errors.Is(err, swiftcall.ErrClosed) {
		return nil, fmt.Errorf("call on closed service err = %v, want ErrClosed", err)
	}
	r.ClosedChecksPass = true

	return r, nil
}
