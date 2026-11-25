package swiftbind

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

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

type loweredMeta struct {
	paramNominals []resolvedNominal // nil when no *swiftgo.Value params
	resNominal    resolvedNominal   // kind == nominalNone when scalar/void
}

// matchAndLowerSync verifies that p is a provably sound synchronous free Swift
// function matching fnType and lowers it to a validated swiftcall.Plan.
func matchAndLowerSync(p parsedSymbol, fnType reflect.Type) (swiftcall.Plan, *funcSignature, error) {
	plan, sig, _, err := matchAndLowerSyncWithResolver(p, fnType, runtime.GOARCH, nil)
	return plan, sig, err
}

func matchAndLowerSyncForArch(p parsedSymbol, fnType reflect.Type, goarch string) (swiftcall.Plan, *funcSignature, error) {
	plan, sig, _, err := matchAndLowerSyncWithResolver(p, fnType, goarch, nil)
	return plan, sig, err
}

func matchAndLowerSyncWithResolver(p parsedSymbol, fnType reflect.Type, goarch string, resolveNominal func(string) (resolvedNominal, error)) (swiftcall.Plan, *funcSignature, loweredMeta, error) {
	goShape, err := validateGoFuncType(fnType)
	if err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}
	if goShape.Async {
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %s", ErrUnsupportedSignature, asyncUnsupportedGuidance)
	}
	if p.Symbol.Kind != SymbolFunc {
		if p.RejectErr != nil {
			return swiftcall.Plan{}, nil, loweredMeta{}, p.RejectErr
		}
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: symbol %q has kind %s, want %s", errSignatureMismatch, p.Symbol.Mangled, p.Symbol.Kind, SymbolFunc)
	}
	if p.RejectErr != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, p.RejectErr
	}
	if p.Func == nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: symbol %q has no parsed signature", ErrUnsupportedSignature, p.Symbol.Mangled)
	}
	sig := p.Func
	if sig.Async {
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %s: %s", ErrUnsupportedSignature, sig.CanonicalName, asyncUnsupportedGuidance)
	}
	if sig.TypedThrows {
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %s uses typed throws(%s) (%s)", ErrUnsupportedSignature, sig.CanonicalName, sig.ErrorType, unsupportedGuidance)
	}

	paramABIs, resABI, swiftVoid, meta, err := validateSwiftFuncTypesWithResolver(sig, resolveNominal)
	if err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}
	if err := matchGoAgainstSwift(goShape, sig, swiftVoid); err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}

	plan, err := buildSyncPlan(strings.TrimPrefix(p.Symbol.Mangled, "_"), sig.CanonicalName, swiftcall.SelfNone, paramABIs, resABI, swiftVoid, meta.resNominal.kind == nominalLargeIndirect, sig.Throws, goarch)
	if err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}
	return plan, sig, meta, nil
}

func buildSyncPlan(symbol, canonicalName string, selfKind swiftcall.SelfKind, paramABIs []swiftABI, resABI swiftABI, swiftVoid, indirectResult, throws bool, goarch string) (swiftcall.Plan, error) {
	plan := swiftcall.Plan{
		Symbol:         symbol,
		Self:           selfKind,
		IndirectResult: indirectResult,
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
			return swiftcall.Plan{}, fmt.Errorf("%w: %s exceeds maximum stack spill area (%d bytes)", ErrUnsupportedSignature, canonicalName, swiftcall.MaxStackBytes)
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

	if swiftVoid || indirectResult {
		plan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
	} else {
		plan.Result = swiftcall.ResultSpec{Kind: resABI.resultKind, Reg: 0}
	}
	if throws {
		plan.Throws = true
		plan.ThrowKind = swiftcall.ThrowUntyped
	}

	if err := plan.Validate(); err != nil {
		return swiftcall.Plan{}, fmt.Errorf("%w: %s: %v", ErrUnsupportedSignature, canonicalName, err)
	}
	if err := validatePlatformSyncPlan(plan, canonicalName, goarch); err != nil {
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

func validateSwiftFuncTypesWithResolver(sig *funcSignature, resolveNominal func(string) (resolvedNominal, error)) (paramABIs []swiftABI, resABI swiftABI, swiftVoid bool, meta loweredMeta, err error) {
	if len(sig.Params) > 0 {
		paramABIs = make([]swiftABI, len(sig.Params))
		for i, pt := range sig.Params {
			if abi, ok := swiftScalarABI(pt); ok {
				paramABIs[i] = abi
				continue
			}
			if resolveNominal != nil {
				nom, nerr := resolveNominal(pt)
				if nerr == nil && nom.kind != nominalNone {
					if meta.paramNominals == nil {
						meta.paramNominals = make([]resolvedNominal, len(sig.Params))
					}
					meta.paramNominals[i] = nom
					paramABIs[i] = swiftABI{kind: swiftcall.KindInt, width: 8, align: 8, resultKind: swiftcall.ResultInt}
					continue
				}
			}
			return nil, swiftABI{}, false, loweredMeta{}, fmt.Errorf("%w: %s parameter %d has unsupported Swift type %q (%s)", ErrUnsupportedSignature, sig.CanonicalName, i, pt, unsupportedGuidance)
		}
	}
	if isSwiftVoid(sig.Result) {
		swiftVoid = true
	} else if abi, ok := swiftScalarABI(sig.Result); ok {
		resABI = abi
	} else if resolveNominal != nil {
		nom, nerr := resolveNominal(sig.Result)
		if nerr == nil && nom.kind != nominalNone {
			meta.resNominal = nom
			if nom.kind == nominalClass {
				resABI = swiftABI{kind: swiftcall.KindInt, width: 8, align: 8, resultKind: swiftcall.ResultInt}
			} else {
				resABI = swiftABI{kind: swiftcall.KindInt, width: 8, align: 8, resultKind: swiftcall.ResultNone}
			}
		} else {
			return nil, swiftABI{}, false, loweredMeta{}, fmt.Errorf("%w: %s has unsupported Swift return type %q (%s)", ErrUnsupportedSignature, sig.CanonicalName, sig.Result, unsupportedGuidance)
		}
	} else {
		return nil, swiftABI{}, false, loweredMeta{}, fmt.Errorf("%w: %s has unsupported Swift return type %q (%s)", ErrUnsupportedSignature, sig.CanonicalName, sig.Result, unsupportedGuidance)
	}
	return paramABIs, resABI, swiftVoid, meta, nil
}

func matchGoAgainstSwift(goShape goFuncShape, sig *funcSignature, swiftVoid bool) error {
	if goShape.Throws != sig.Throws {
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
