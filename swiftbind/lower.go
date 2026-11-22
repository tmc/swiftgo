package swiftbind

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	arm64IntRegs   = 8 // x0..x7
	arm64FloatRegs = 8 // d0..d7
	amd64MaxArgs   = 2 // swiftcall's darwin/amd64 Plan.Execute word-arg envelope
)

type swiftABI struct {
	kind       swiftcall.Kind
	width      int
	align      int
	resultKind swiftcall.ResultKind
}

// swiftScalarABI returns the calling-convention layout for a supported Swift
// scalar or pointer type. It returns false for any type outside swiftbind's
// provably sound subset (including Swift.String, structs, enums, classes, and
// Swift.Void).
func swiftScalarABI(swiftType string) (swiftABI, bool) {
	switch swiftType {
	case "Swift.Int", "Swift.UInt", "Swift.Int64", "Swift.UInt64":
		return swiftABI{kind: swiftcall.KindInt, width: 8, align: 8, resultKind: swiftcall.ResultInt}, true
	case "Swift.Int32", "Swift.UInt32":
		return swiftABI{kind: swiftcall.KindInt, width: 4, align: 4, resultKind: swiftcall.ResultInt}, true
	case "Swift.Int16", "Swift.UInt16":
		return swiftABI{kind: swiftcall.KindInt, width: 2, align: 2, resultKind: swiftcall.ResultInt}, true
	case "Swift.Int8", "Swift.UInt8", "Swift.Bool":
		return swiftABI{kind: swiftcall.KindInt, width: 1, align: 1, resultKind: swiftcall.ResultInt}, true
	case "Swift.Float":
		return swiftABI{kind: swiftcall.KindFloat, width: 4, align: 4, resultKind: swiftcall.ResultFloat}, true
	case "Swift.Double":
		return swiftABI{kind: swiftcall.KindFloat, width: 8, align: 8, resultKind: swiftcall.ResultFloat}, true
	default:
		if isSwiftRawPointer(swiftType) {
			return swiftABI{kind: swiftcall.KindInt, width: 8, align: 8, resultKind: swiftcall.ResultInt}, true
		}
		return swiftABI{}, false
	}
}

func alignUp(n, align int) int {
	return (n + align - 1) &^ (align - 1)
}

// matchAndLowerSync verifies that p is a provably sound synchronous free Swift
// function matching fnType and lowers it to a validated swiftcall.Plan.
func matchAndLowerSync(p parsedSymbol, fnType reflect.Type) (swiftcall.Plan, error) {
	return matchAndLowerSyncForArch(p, fnType, runtime.GOARCH)
}

func matchAndLowerSyncForArch(p parsedSymbol, fnType reflect.Type, goarch string) (swiftcall.Plan, error) {
	goShape, err := validateGoFuncType(fnType)
	if err != nil {
		return swiftcall.Plan{}, err
	}
	if goShape.Async {
		return swiftcall.Plan{}, fmt.Errorf("%w: Go function %v has leading context.Context; use AsyncPlan for async Swift functions", ErrUnsupportedSignature, fnType)
	}
	if p.Symbol.Kind != SymbolFunc {
		if p.RejectErr != nil {
			return swiftcall.Plan{}, p.RejectErr
		}
		return swiftcall.Plan{}, fmt.Errorf("%w: symbol %q has kind %s, want %s", errSignatureMismatch, p.Symbol.Mangled, p.Symbol.Kind, SymbolFunc)
	}
	if p.RejectErr != nil {
		return swiftcall.Plan{}, p.RejectErr
	}
	if p.Func == nil {
		return swiftcall.Plan{}, fmt.Errorf("%w: symbol %q has no parsed signature", ErrUnsupportedSignature, p.Symbol.Mangled)
	}
	sig := p.Func
	if sig.Async {
		return swiftcall.Plan{}, fmt.Errorf("%w: %s is async; use AsyncPlan", ErrUnsupportedSignature, sig.CanonicalName)
	}
	if sig.TypedThrows {
		return swiftcall.Plan{}, fmt.Errorf("%w: %s uses typed throws(%s) (%s)", ErrUnsupportedSignature, sig.CanonicalName, sig.ErrorType, unsupportedGuidance)
	}

	paramABIs, resABI, swiftVoid, err := validateSwiftFuncTypes(sig)
	if err != nil {
		return swiftcall.Plan{}, err
	}
	if err := matchGoAgainstSwift(goShape, sig, swiftVoid, false); err != nil {
		return swiftcall.Plan{}, err
	}

	plan := swiftcall.Plan{
		Symbol: strings.TrimPrefix(p.Symbol.Mangled, "_"),
	}
	if len(paramABIs) > 0 {
		plan.Args = make([]swiftcall.ArgSpec, len(paramABIs))
	}

	intReg := 0
	floatReg := 0
	stackOffset := 0
	for i, abi := range paramABIs {
		switch abi.kind {
		case swiftcall.KindInt:
			if intReg < arm64IntRegs {
				plan.Args[i] = swiftcall.ArgSpec{
					Kind:  abi.kind,
					Width: abi.width,
					Align: abi.align,
					Reg:   intReg,
					Stack: -1,
				}
				intReg++
				continue
			}
		case swiftcall.KindFloat:
			if floatReg < arm64FloatRegs {
				plan.Args[i] = swiftcall.ArgSpec{
					Kind:  abi.kind,
					Width: abi.width,
					Align: abi.align,
					Reg:   floatReg,
					Stack: -1,
				}
				floatReg++
				continue
			}
		}
		stackOffset = alignUp(stackOffset, abi.align)
		if stackOffset+abi.width > swiftcall.MaxStackBytes {
			return swiftcall.Plan{}, fmt.Errorf("%w: %s exceeds maximum stack spill area (%d bytes)", ErrUnsupportedSignature, sig.CanonicalName, swiftcall.MaxStackBytes)
		}
		plan.Args[i] = swiftcall.ArgSpec{
			Kind:      abi.kind,
			Width:     abi.width,
			Align:     abi.align,
			Reg:       -1,
			Stack:     stackOffset / 8,
			StackByte: stackOffset % 8,
		}
		stackOffset += abi.width
	}

	if swiftVoid {
		plan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
	} else {
		plan.Result = swiftcall.ResultSpec{Kind: resABI.resultKind, Reg: 0}
	}
	if sig.Throws {
		plan.Throws = true
		plan.ThrowKind = swiftcall.ThrowUntyped
	}

	if err := plan.Validate(); err != nil {
		return swiftcall.Plan{}, fmt.Errorf("%w: %s: %v", ErrUnsupportedSignature, sig.CanonicalName, err)
	}
	if err := validatePlatformSyncPlan(plan, sig.CanonicalName, goarch); err != nil {
		return swiftcall.Plan{}, err
	}
	return plan, nil
}

// validatePlatformSyncPlan enforces darwin/amd64's narrower swiftcall.Plan
// execution envelope at plan-derivation time so unsupported shapes fail closed
// with ErrUnsupportedSignature rather than failing later at Execute time.
func validatePlatformSyncPlan(plan swiftcall.Plan, canonicalName, goarch string) error {
	if goarch != "amd64" {
		return nil
	}
	if plan.Throws || plan.ThrowKind != swiftcall.ThrowNone {
		return fmt.Errorf("%w: %s: throwing calls are not supported on darwin/amd64", ErrUnsupportedSignature, canonicalName)
	}
	if plan.Result.Kind != swiftcall.ResultNone && plan.Result.Kind != swiftcall.ResultInt {
		return fmt.Errorf("%w: %s: floating-point results are not supported on darwin/amd64", ErrUnsupportedSignature, canonicalName)
	}
	if len(plan.Args) > amd64MaxArgs {
		return fmt.Errorf("%w: %s: %d arguments exceed darwin/amd64's %d-word register envelope", ErrUnsupportedSignature, canonicalName, len(plan.Args), amd64MaxArgs)
	}
	for i, arg := range plan.Args {
		if arg.Kind != swiftcall.KindInt || arg.Width != 8 || arg.Align != 8 || arg.Stack >= 0 {
			return fmt.Errorf("%w: %s: argument %d (%d-byte kind %d) is outside darwin/amd64's 64-bit integer register envelope", ErrUnsupportedSignature, canonicalName, i, arg.Width, arg.Kind)
		}
	}
	return nil
}

// matchAndLowerAsync verifies that p is a provably sound async free Swift
// function pointer (...Tu) matching fnType and lowers it to a validated
// swiftasync.Plan.
func matchAndLowerAsync(p parsedSymbol, fnType reflect.Type) (swiftasync.Plan, error) {
	return matchAndLowerAsyncForArch(p, fnType, runtime.GOARCH)
}

func matchAndLowerAsyncForArch(p parsedSymbol, fnType reflect.Type, goarch string) (swiftasync.Plan, error) {
	goShape, err := validateGoFuncType(fnType)
	if err != nil {
		return swiftasync.Plan{}, err
	}
	if !goShape.Async {
		return swiftasync.Plan{}, fmt.Errorf("%w: async plan requires a Go function with leading context.Context, got %v", ErrUnsupportedSignature, fnType)
	}
	if p.Symbol.Kind != SymbolAsyncFunc {
		if p.RejectErr != nil {
			return swiftasync.Plan{}, p.RejectErr
		}
		return swiftasync.Plan{}, fmt.Errorf("%w: symbol %q has kind %s, want %s", errSignatureMismatch, p.Symbol.Mangled, p.Symbol.Kind, SymbolAsyncFunc)
	}
	if p.RejectErr != nil {
		return swiftasync.Plan{}, p.RejectErr
	}
	if p.Func == nil || !p.Func.Async {
		return swiftasync.Plan{}, fmt.Errorf("%w: symbol %q is not a parsed async function", ErrUnsupportedSignature, p.Symbol.Mangled)
	}
	sig := p.Func
	if sig.TypedThrows {
		return swiftasync.Plan{}, fmt.Errorf("%w: %s uses typed throws(%s) (%s)", ErrUnsupportedSignature, sig.CanonicalName, sig.ErrorType, unsupportedGuidance)
	}

	paramABIs, resABI, swiftVoid, err := validateSwiftFuncTypes(sig)
	if err != nil {
		return swiftasync.Plan{}, err
	}
	if err := matchGoAgainstSwift(goShape, sig, swiftVoid, true); err != nil {
		return swiftasync.Plan{}, err
	}

	intArgs := 0
	floatArgs := 0
	for _, abi := range paramABIs {
		switch abi.kind {
		case swiftcall.KindInt:
			intArgs++
		case swiftcall.KindFloat:
			floatArgs++
		}
	}
	if intArgs > swiftasync.MaxArgs {
		return swiftasync.Plan{}, fmt.Errorf("%w: %s has %d integer/pointer arguments; async calls support at most %d", ErrUnsupportedSignature, sig.CanonicalName, intArgs, swiftasync.MaxArgs)
	}
	if floatArgs > swiftasync.MaxFloatArgs {
		return swiftasync.Plan{}, fmt.Errorf("%w: %s has %d floating-point arguments; async calls support at most %d", ErrUnsupportedSignature, sig.CanonicalName, floatArgs, swiftasync.MaxFloatArgs)
	}

	plan := swiftasync.Plan{
		Symbol:    strings.TrimPrefix(p.Symbol.Mangled, "_"),
		Args:      intArgs,
		FloatArgs: floatArgs,
		Throws:    sig.Throws,
	}
	switch {
	case swiftVoid:
		if floatArgs > 0 {
			return swiftasync.Plan{}, fmt.Errorf("%w: %s combines floating-point arguments with Void return, which swiftasync cannot dispatch", ErrUnsupportedSignature, sig.CanonicalName)
		}
		plan.Result = swiftasync.ResultVoid
	case resABI.kind == swiftcall.KindFloat:
		plan.Result = swiftasync.ResultDirect
		plan.ResultFloats = 1
	case floatArgs > 0:
		plan.Result = swiftasync.ResultDirect
		plan.ResultWords = 1
	default:
		plan.Result = swiftasync.ResultWord
	}

	if err := plan.Validate(); err != nil {
		return swiftasync.Plan{}, fmt.Errorf("%w: %s: %v", ErrUnsupportedSignature, sig.CanonicalName, err)
	}
	if goarch != "arm64" {
		return swiftasync.Plan{}, fmt.Errorf("%w: %s: Swift async calls require darwin/arm64", ErrUnsupportedSignature, sig.CanonicalName)
	}
	return plan, nil
}

func validateSwiftFuncTypes(sig *funcSignature) (paramABIs []swiftABI, resABI swiftABI, swiftVoid bool, err error) {
	if len(sig.Params) > 0 {
		paramABIs = make([]swiftABI, len(sig.Params))
		for i, pt := range sig.Params {
			abi, ok := swiftScalarABI(pt)
			if !ok {
				return nil, swiftABI{}, false, fmt.Errorf("%w: %s parameter %d has unsupported Swift type %q (%s)", ErrUnsupportedSignature, sig.CanonicalName, i, pt, unsupportedGuidance)
			}
			paramABIs[i] = abi
		}
	}
	if isSwiftVoid(sig.Result) {
		swiftVoid = true
	} else {
		abi, ok := swiftScalarABI(sig.Result)
		if !ok {
			return nil, swiftABI{}, false, fmt.Errorf("%w: %s has unsupported Swift return type %q (%s)", ErrUnsupportedSignature, sig.CanonicalName, sig.Result, unsupportedGuidance)
		}
		resABI = abi
	}
	return paramABIs, resABI, swiftVoid, nil
}

func matchGoAgainstSwift(goShape goFuncShape, sig *funcSignature, swiftVoid, async bool) error {
	if !async && goShape.Throws != sig.Throws {
		return fmt.Errorf("%w: %s throws=%v does not match Go error return=%v", errSignatureMismatch, sig.CanonicalName, sig.Throws, goShape.Throws)
	}
	if len(goShape.Params) != len(sig.Params) {
		return fmt.Errorf("%w: %s expects %d Swift parameters, Go function supplies %d", errSignatureMismatch, sig.CanonicalName, len(sig.Params), len(goShape.Params))
	}
	for i, pt := range sig.Params {
		if !goMatchesSwiftType(goShape.Params[i], pt) {
			return fmt.Errorf("%w: %s parameter %d: Swift %s does not match Go %v", errSignatureMismatch, sig.CanonicalName, i, pt, goShape.Params[i])
		}
	}
	if swiftVoid {
		if goShape.HasResult {
			return fmt.Errorf("%w: %s returns Void, Go function returns %v", errSignatureMismatch, sig.CanonicalName, goShape.Result)
		}
		return nil
	}
	if !goShape.HasResult {
		return fmt.Errorf("%w: %s returns %s, Go function returns no value", errSignatureMismatch, sig.CanonicalName, sig.Result)
	}
	if !goMatchesSwiftType(goShape.Result, sig.Result) {
		return fmt.Errorf("%w: %s return type: Swift %s does not match Go %v", errSignatureMismatch, sig.CanonicalName, sig.Result, goShape.Result)
	}
	return nil
}
