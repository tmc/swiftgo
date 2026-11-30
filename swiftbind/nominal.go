package swiftbind

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/machoexport"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type nominalKind uint8

const (
	nominalNone nominalKind = iota
	// nominalClass is a Swift or @objc class: always a 1-word object pointer
	// in x0..x7 / x20, returned as +1 owned pointer in x0.
	nominalClass
	// nominalLargeIndirect is a non-generic struct or enum with Size > 32 bytes
	// on darwin/arm64, which exceeds arm64 swiftcc's 4-word direct register
	// envelope and is therefore provably always passed by pointer (x0..x7) and
	// returned via indirect result buffer (x8).
	nominalLargeIndirect
)

type resolvedNominal struct {
	kind nominalKind
	typ  swiftruntime.Type
}

// resolveDynamicNominal resolves swiftType in b's image and classifies whether
// its calling convention is 100% provable from binary metadata alone:
//   - Swift / @objc classes (KindClass, KindObjCClassWrapper): always 1-word pointer.
//   - Non-generic structs / enums with Size > 32 bytes on arm64: always indirect.
//   - Structs / enums with Size <= 32 bytes: refused fail-closed because @frozen
//     direct vs resilient indirect is not encoded in ContextDescriptorFlags.
func (b *Binder) resolveDynamicNominal(swiftType string) (resolvedNominal, error) {
	if b == nil || swiftType == "" || isSwiftVoid(swiftType) || isSwiftRawPointer(swiftType) {
		return resolvedNominal{}, ErrUnsupportedSignature
	}
	if _, isScalar := swiftScalarABI(swiftType); isScalar {
		return resolvedNominal{}, ErrUnsupportedSignature
	}
	if strings.ContainsAny(swiftType, "<>()[]?") {
		return resolvedNominal{}, ErrUnsupportedSignature
	}
	typ, err := b.Type(swiftType)
	if err != nil {
		return resolvedNominal{}, err
	}
	switch typ.Kind() {
	case swiftruntime.KindClass, swiftruntime.KindObjCClassWrapper:
		return resolvedNominal{kind: nominalClass, typ: typ}, nil
	case swiftruntime.KindStruct, swiftruntime.KindEnum:
		if runtime.GOARCH == "arm64" && typ.Layout().Size > 32 {
			return resolvedNominal{kind: nominalLargeIndirect, typ: typ}, nil
		}
		return resolvedNominal{}, fmt.Errorf("%w: %s has size %d <= 32 bytes; @frozen vs resilient ABI cannot be proven from ContextDescriptorFlags (%s)", ErrUnsupportedSignature, swiftType, typ.Layout().Size, unsupportedGuidance)
	default:
		return resolvedNominal{}, ErrUnsupportedSignature
	}
}

// Func resolves and binds name to a Go function of type F using [Binder.Bind].
//
// Example:
//
//	add, err := swiftbind.Func[func(int, int) int](b, "MyModule.add(_:_:)")
func Func[F any](b *Binder, name string) (F, error) {
	var fn F
	if err := b.Bind(name, &fn); err != nil {
		var zero F
		return zero, err
	}
	return fn, nil
}

// Method resolves and binds a synchronous instance method on Swift class
// typeName (such as "MyModule.Counter" and "add(_:)"), preferring the
// library-evolution dispatch thunk (...Tj) when exported and falling back to
// the direct method symbol.
//
// F must be a Go function type whose first parameter is [*swiftgo.Value] (the
// class receiver passed in x20). Remaining parameters and the optional return
// value support scalars, raw pointers, classes ([*swiftgo.Value]), >32-byte
// indirect nominals ([*swiftgo.Value]), and untyped throws (trailing error).
func Method[F any](b *Binder, typeName, methodName string) (F, error) {
	var zero F
	if err := b.checkOpen(); err != nil {
		return zero, err
	}
	fnType := reflect.TypeFor[F]()
	goShape, err := validateGoFuncType(fnType)
	if err != nil {
		return zero, err
	}
	if goShape.Async {
		return zero, fmt.Errorf("%w: %s", ErrUnsupportedSignature, asyncUnsupportedGuidance)
	}
	if len(goShape.Params) == 0 || goShape.Params[0] != swiftValueType {
		return zero, fmt.Errorf("%w: Method %s.%s requires leading *swiftgo.Value receiver parameter, got %v", ErrUnsupportedSignature, typeName, methodName, fnType)
	}
	recvNom, err := b.resolveDynamicNominal(typeName)
	if err != nil {
		return zero, fmt.Errorf("swiftbind: receiver type %q: %w", typeName, err)
	}
	if recvNom.kind != nominalClass {
		return zero, fmt.Errorf("%w: Method receiver %q must be a Swift class (%s)", ErrUnsupportedSignature, typeName, unsupportedGuidance)
	}

	target := typeName + "." + methodName
	entries, err := b.classMemberExports(typeName)
	if err != nil {
		return zero, err
	}

	// Build a Go shape for the non-receiver arguments to match against the
	// Swift method's formal parameter list.
	argShape := goShape
	argShape.Params = goShape.Params[1:]

	type methodCand struct {
		plan      swiftcall.Plan
		sig       *funcSignature
		meta      loweredMeta
		isThunk   bool
		mangled   string
		demangled string
	}
	var matched []methodCand
	for _, ps := range entries {
		isThunk, dem := stripDispatchThunk(ps.Symbol.Mangled, ps.Symbol.Demangled)
		if !strings.HasPrefix(dem, typeName+".") {
			continue
		}
		sig, ok := parseClassMethodDemangled(typeName, dem)
		if !ok || sig.CanonicalName != target {
			continue
		}
		if sig.Async || sig.TypedThrows {
			continue
		}
		paramABIs, resABI, swiftVoid, meta, verr := validateSwiftFuncTypesWithResolver(sig, b.resolveDynamicNominal)
		if verr != nil {
			continue
		}
		if merr := matchGoAgainstSwift(argShape, sig, swiftVoid); merr != nil {
			continue
		}
		plan, perr := buildSyncPlan(strings.TrimPrefix(ps.Symbol.Mangled, "_"), sig.CanonicalName, swiftcall.SelfPointer, paramABIs, resABI, swiftVoid, meta.resNominal.kind == nominalLargeIndirect, sig.Throws, runtime.GOARCH)
		if perr != nil {
			continue
		}
		matched = append(matched, methodCand{
			plan:      plan,
			sig:       sig,
			meta:      meta,
			isThunk:   isThunk,
			mangled:   ps.Symbol.Mangled,
			demangled: ps.Symbol.Demangled,
		})
	}

	if len(matched) == 0 {
		return zero, fmt.Errorf("%w: class method %q matching %v", ErrNotFound, target, fnType)
	}
	// Prefer Tj dispatch thunk over direct implementation when both exist.
	chosen := matched[0]
	thunks := 0
	for _, m := range matched {
		if m.isThunk {
			chosen = m
			thunks++
		}
	}
	if thunks > 1 || (thunks == 0 && len(matched) > 1) {
		return zero, fmt.Errorf("%w: class method %q matches multiple symbols for %v", ErrAmbiguous, target, fnType)
	}

	bp, err := b.lib.Bind(chosen.plan)
	if err != nil {
		return zero, err
	}
	// Prepend the class receiver nominal to paramNominals so makeSyncFunc
	// borrows arg 0 as swiftself (x20) and remaining args as formal parameters.
	fnVal := makeSyncMethodFunc(b.lib, b.rt, bp, goShape, fnType, chosen.sig, recvNom, chosen.meta)
	return fnVal.Interface().(F), nil
}

// Get reads property propName from Swift class receiver recv by invoking its
// getter (preferring the ...vgTj dispatch thunk when exported).
func Get[T any](b *Binder, recv *swiftgo.Value, propName string) (T, error) {
	var zero T
	if err := b.checkOpen(); err != nil {
		return zero, err
	}
	if recv == nil || recv.Closed() {
		return zero, swiftgo.ErrClosed
	}
	recvType := recv.Type()
	if !recvType.Valid() {
		return zero, errors.New("swiftbind: receiver has invalid type metadata")
	}
	if recvType.Kind() != swiftruntime.KindClass && recvType.Kind() != swiftruntime.KindObjCClassWrapper {
		return zero, fmt.Errorf("%w: Get receiver %q must be a Swift class (%s)", ErrUnsupportedSignature, recvType.Name(), unsupportedGuidance)
	}
	typeName := recvType.Name()
	entries, err := b.classMemberExports(typeName)
	if err != nil {
		return zero, err
	}

	wantPrefix := typeName + "." + propName + ".getter : "
	resGoType := reflect.TypeFor[T]()
	if !isSupportedGoValueType(resGoType) {
		return zero, fmt.Errorf("%w: Get return type %v is not supported (%s)", ErrUnsupportedSignature, resGoType, unsupportedGuidance)
	}

	type getterCand struct {
		plan    swiftcall.Plan
		meta    loweredMeta
		isThunk bool
	}
	var matched []getterCand
	for _, ps := range entries {
		isThunk, dem := stripDispatchThunk(ps.Symbol.Mangled, ps.Symbol.Demangled)
		swiftRet, ok := strings.CutPrefix(dem, wantPrefix)
		if !ok {
			continue
		}
		swiftRet = strings.TrimSpace(swiftRet)
		if !goMatchesSwiftType(resGoType, swiftRet) {
			continue
		}
		sig := &funcSignature{
			CanonicalName: typeName + "." + propName + ".getter",
			Result:        swiftRet,
		}
		_, resABI, swiftVoid, meta, verr := validateSwiftFuncTypesWithResolver(sig, b.resolveDynamicNominal)
		if verr != nil || swiftVoid {
			continue
		}
		plan, perr := buildSyncPlan(strings.TrimPrefix(ps.Symbol.Mangled, "_"), sig.CanonicalName, swiftcall.SelfPointer, nil, resABI, false, meta.resNominal.kind == nominalLargeIndirect, false, runtime.GOARCH)
		if perr != nil {
			continue
		}
		matched = append(matched, getterCand{plan: plan, meta: meta, isThunk: isThunk})
	}
	if len(matched) == 0 {
		return zero, fmt.Errorf("%w: class property getter %s.%s returning %v", ErrNotFound, typeName, propName, resGoType)
	}
	chosen := matched[0]
	for _, m := range matched {
		if m.isThunk {
			chosen = m
			break
		}
	}
	bp, err := b.lib.Bind(chosen.plan)
	if err != nil {
		return zero, err
	}
	var out T
	err = recv.BorrowFor(b.lib, func(recvPtr unsafe.Pointer) error {
		selfObj := *(*uintptr)(recvPtr)
		if selfObj == 0 {
			return fmt.Errorf("%w: nil class receiver for %s.%s", ErrNilPointer, typeName, propName)
		}
		if chosen.meta.resNominal.kind == nominalLargeIndirect {
			val, verr := b.lib.NewValue(chosen.meta.resNominal.typ, func(dst unsafe.Pointer) error {
				_, cerr := bp.Execute(selfObj, uintptr(dst), nil)
				return cerr
			})
			if verr != nil {
				return verr
			}
			out = any(val).(T)
			return nil
		}
		res, cerr := bp.Execute(selfObj, 0, nil)
		if cerr != nil {
			return cerr
		}
		if chosen.meta.resNominal.kind == nominalClass {
			adopted := false
			val, verr := b.lib.NewValue(chosen.meta.resNominal.typ, func(dst unsafe.Pointer) error {
				*(*uintptr)(dst) = res.R1
				adopted = true
				return nil
			})
			if verr != nil {
				if !adopted && res.R1 != 0 && b.rt != nil {
					b.rt.Release(res.R1)
				}
				return verr
			}
			out = any(val).(T)
			return nil
		}
		outVal := decodeResultValue(resGoType, res.R1, uint64(res.F[0][0]))
		out = outVal.Interface().(T)
		return nil
	})
	if err != nil {
		return zero, err
	}
	return out, nil
}

func (b *Binder) classMemberExports(typeName string) ([]parsedSymbol, error) {
	if prefix, ok := machoexport.SwiftSymbolPrefix(typeName); ok {
		b.mu.Lock()
		if !b.indexed {
			entries, ok := b.prefixCache[prefix]
			if !ok {
				exports, err := b.img.ReadExportsWithReexports(prefix)
				if err != nil {
					b.mu.Unlock()
					return nil, err
				}
				entries, err = b.parseExportsLocked(exports)
				if err != nil {
					b.mu.Unlock()
					return nil, err
				}
				if b.prefixCache == nil {
					b.prefixCache = make(map[string][]parsedSymbol)
				}
				b.prefixCache[prefix] = entries
			}
			b.mu.Unlock()
			if len(entries) > 0 {
				return entries, nil
			}
		} else {
			all := b.all
			b.mu.Unlock()
			return all, nil
		}
	}
	if err := b.ensureIndexed(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	all := b.all
	b.mu.Unlock()
	return all, nil
}

func stripDispatchThunk(mangled, demangled string) (isThunk bool, clean string) {
	if strings.HasSuffix(mangled, "Tj") {
		if rest, ok := strings.CutPrefix(demangled, "dispatch thunk of "); ok {
			return true, rest
		}
	}
	return false, demangled
}

func parseClassMethodDemangled(typeName, demangled string) (*funcSignature, bool) {
	openParen, genericStart, ok := findParamListOpen(demangled)
	if !ok || genericStart >= 0 {
		return nil, false
	}
	qualName := demangled[:openParen]
	if !strings.HasPrefix(qualName, typeName+".") {
		return nil, false
	}
	methodPart := strings.TrimPrefix(qualName, typeName+".")
	if !isSwiftIdent(methodPart) || methodPart == "init" {
		return nil, false
	}
	closeParen, ok := findMatchingParen(demangled, openParen)
	if !ok {
		return nil, false
	}
	paramsRaw := demangled[openParen+1 : closeParen]
	afterParams := demangled[closeParen+1:]
	labels, params, err := parseParamList(paramsRaw)
	if err != nil {
		return nil, false
	}
	for _, pt := range params {
		for _, mod := range unsupportedParamModifiers {
			if strings.HasPrefix(pt, mod) {
				return nil, false
			}
		}
	}
	arrowIdx := findTopLevelArrow(afterParams)
	if arrowIdx < 0 {
		return nil, false
	}
	effectsRaw := strings.TrimSpace(afterParams[:arrowIdx])
	resultRaw := strings.TrimSpace(afterParams[arrowIdx+len(" -> "):])
	if resultRaw == "" || !hasBalancedDelimiters(resultRaw) {
		return nil, false
	}
	sig := &funcSignature{
		Module:        leadingModule(typeName),
		FuncName:      methodPart,
		CanonicalName: formatCanonicalName(qualName, labels),
		Labels:        labels,
		Params:        params,
		Result:        resultRaw,
	}
	switch effectsRaw {
	case "":
	case "throws":
		sig.Throws = true
	case "async", "async throws":
		sig.Async = true
	default:
		if strings.HasPrefix(effectsRaw, "throws(") {
			sig.Throws = true
			sig.TypedThrows = true
		} else {
			return nil, false
		}
	}
	return sig, true
}

func makeSyncMethodFunc(lib *swiftgo.Library, rt *swiftruntime.Runtime, bp *swiftgo.BoundPlan, shape goFuncShape, fnType reflect.Type, sig *funcSignature, recvNom resolvedNominal, meta loweredMeta) reflect.Value {
	return makeSyncFuncWithNominals(lib, rt, bp, shape, fnType, sig, true, recvNom, meta)
}
