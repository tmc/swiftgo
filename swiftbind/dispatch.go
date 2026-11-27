package swiftbind

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// bindSyncFastPath binds common scalar synchronous signatures directly without
// reflect.MakeFunc overhead. It returns true when fnPtr matched a fast path.
func bindSyncFastPath(bp *swiftgo.BoundPlan, fnPtr any) bool {
	switch dst := fnPtr.(type) {
	case *func():
		*dst = func() {
			if _, err := bp.Execute(0, 0, nil); err != nil {
				panic(err)
			}
		}
	case *func() error:
		*dst = func() error {
			_, err := bp.Execute(0, 0, nil)
			return err
		}
	case *func() int64:
		*dst = func() int64 {
			res, err := bp.Execute(0, 0, nil)
			if err != nil {
				panic(err)
			}
			return int64(res.R1)
		}
	case *func() (int64, error):
		*dst = func() (int64, error) {
			res, err := bp.Execute(0, 0, nil)
			if err != nil {
				return 0, err
			}
			return int64(res.R1), nil
		}
	case *func() int:
		*dst = func() int {
			res, err := bp.Execute(0, 0, nil)
			if err != nil {
				panic(err)
			}
			return int(res.R1)
		}
	case *func() (int, error):
		*dst = func() (int, error) {
			res, err := bp.Execute(0, 0, nil)
			if err != nil {
				return 0, err
			}
			return int(res.R1), nil
		}
	case *func(int64) int64:
		*dst = func(a int64) int64 {
			var args [1]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				panic(err)
			}
			return int64(res.R1)
		}
	case *func(int64) (int64, error):
		*dst = func(a int64) (int64, error) {
			var args [1]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				return 0, err
			}
			return int64(res.R1), nil
		}
	case *func(int) int:
		*dst = func(a int) int {
			var args [1]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				panic(err)
			}
			return int(res.R1)
		}
	case *func(int) (int, error):
		*dst = func(a int) (int, error) {
			var args [1]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				return 0, err
			}
			return int(res.R1), nil
		}
	case *func(int64, int64) int64:
		*dst = func(a, b int64) int64 {
			var args [2]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			args[1] = swiftcall.Int(uintptr(b))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				panic(err)
			}
			return int64(res.R1)
		}
	case *func(int64, int64) (int64, error):
		*dst = func(a, b int64) (int64, error) {
			var args [2]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			args[1] = swiftcall.Int(uintptr(b))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				return 0, err
			}
			return int64(res.R1), nil
		}
	case *func(int, int) int:
		*dst = func(a, b int) int {
			var args [2]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			args[1] = swiftcall.Int(uintptr(b))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				panic(err)
			}
			return int(res.R1)
		}
	case *func(int, int) (int, error):
		*dst = func(a, b int) (int, error) {
			var args [2]swiftcall.Arg
			args[0] = swiftcall.Int(uintptr(a))
			args[1] = swiftcall.Int(uintptr(b))
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				return 0, err
			}
			return int(res.R1), nil
		}
	case *func(float64) float64:
		*dst = func(a float64) float64 {
			var args [1]swiftcall.Arg
			args[0] = swiftcall.Float64(a)
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				panic(err)
			}
			return math.Float64frombits(uint64(res.F[0][0]))
		}
	case *func(float64) (float64, error):
		*dst = func(a float64) (float64, error) {
			var args [1]swiftcall.Arg
			args[0] = swiftcall.Float64(a)
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				return 0, err
			}
			return math.Float64frombits(uint64(res.F[0][0])), nil
		}
	case *func(float64, float64) float64:
		*dst = func(a, b float64) float64 {
			var args [2]swiftcall.Arg
			args[0] = swiftcall.Float64(a)
			args[1] = swiftcall.Float64(b)
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				panic(err)
			}
			return math.Float64frombits(uint64(res.F[0][0]))
		}
	case *func(float64, float64) (float64, error):
		*dst = func(a, b float64) (float64, error) {
			var args [2]swiftcall.Arg
			args[0] = swiftcall.Float64(a)
			args[1] = swiftcall.Float64(b)
			res, err := bp.Execute(0, 0, args[:])
			if err != nil {
				return 0, err
			}
			return math.Float64frombits(uint64(res.F[0][0])), nil
		}
	default:
		return false
	}
	return true
}

var zeroErrValue = reflect.Zero(errorType)

func makeSyncFuncWithNominals(lib *swiftgo.Library, rt *swiftruntime.Runtime, bp *swiftgo.BoundPlan, shape goFuncShape, fnType reflect.Type, sig *funcSignature, hasRecv bool, recvNom resolvedNominal, meta loweredMeta) reflect.Value {
	if !hasRecv && meta.paramNominals == nil && meta.resNominal.kind == nominalNone {
		return makeSyncFunc(bp, shape, fnType, sig)
	}
	var zeroResult reflect.Value
	if shape.HasResult {
		zeroResult = reflect.Zero(shape.Result)
	}
	argOffset := 0
	if hasRecv {
		argOffset = 1
	}
	numSwiftArgs := len(shape.Params) - argOffset

	var nonNullParams []bool
	if sig != nil && len(sig.Params) == numSwiftArgs {
		for i, swiftParam := range sig.Params {
			if isSwiftNonOptionalRawPointer(swiftParam) {
				if nonNullParams == nil {
					nonNullParams = make([]bool, numSwiftArgs)
				}
				nonNullParams[i] = true
			}
		}
	}

	fail := func(err error) []reflect.Value {
		if !shape.Throws {
			panic(err)
		}
		errVal := reflect.ValueOf(err)
		if shape.HasResult {
			return []reflect.Value{zeroResult, errVal}
		}
		return []reflect.Value{errVal}
	}

	return reflect.MakeFunc(fnType, func(in []reflect.Value) []reflect.Value {
		var args []swiftcall.Arg
		if numSwiftArgs > 0 {
			args = make([]swiftcall.Arg, numSwiftArgs)
		}
		var selfObj uintptr
		var outVal reflect.Value

		invoke := func() error {
			if meta.resNominal.kind == nominalLargeIndirect {
				val, err := lib.NewValue(meta.resNominal.typ, func(dst unsafe.Pointer) error {
					_, cerr := bp.Execute(selfObj, uintptr(dst), args)
					return cerr
				})
				if err != nil {
					return err
				}
				outVal = reflect.ValueOf(val)
				return nil
			}
			res, err := bp.Execute(selfObj, 0, args)
			if err != nil {
				return err
			}
			if !shape.HasResult {
				return nil
			}
			if meta.resNominal.kind == nominalClass {
				adopted := false
				val, verr := lib.NewValue(meta.resNominal.typ, func(dst unsafe.Pointer) error {
					*(*uintptr)(dst) = res.R1
					adopted = true
					return nil
				})
				if verr != nil {
					if !adopted && res.R1 != 0 && rt != nil {
						rt.Release(res.R1)
					}
					return verr
				}
				outVal = reflect.ValueOf(val)
				return nil
			}
			outVal = decodeResultValue(shape.Result, res.R1, uint64(res.F[0][0]))
			return nil
		}

		var runArgs func(idx int) error
		runArgs = func(idx int) error {
			if idx >= numSwiftArgs {
				return invoke()
			}
			inVal := in[idx+argOffset]
			pt := shape.Params[idx+argOffset]
			if meta.paramNominals != nil && meta.paramNominals[idx].kind != nominalNone {
				v, _ := inVal.Interface().(*swiftgo.Value)
				if v == nil {
					return fmt.Errorf("%w: %s parameter %d (%s)", ErrNilPointer, sig.CanonicalName, idx, sig.Params[idx])
				}
				nom := meta.paramNominals[idx]
				if vt := v.Type(); vt.Valid() {
					if nom.kind == nominalClass {
						if vt.Kind() != swiftruntime.KindClass && vt.Kind() != swiftruntime.KindObjCClassWrapper {
							return fmt.Errorf("swiftbind: %s parameter %d: got %s (%s), want class %s", sig.CanonicalName, idx, vt.Name(), vt.Kind(), nom.typ.Name())
						}
					} else if nom.kind == nominalLargeIndirect {
						if vt.Pointer() != nom.typ.Pointer() {
							return fmt.Errorf("swiftbind: %s parameter %d: got %s, want %s", sig.CanonicalName, idx, vt.Name(), nom.typ.Name())
						}
					}
				}
				return v.BorrowFor(lib, func(ptr unsafe.Pointer) error {
					if nom.kind == nominalClass {
						obj := *(*uintptr)(ptr)
						if obj == 0 {
							return fmt.Errorf("%w: %s parameter %d (%s)", ErrNilPointer, sig.CanonicalName, idx, sig.Params[idx])
						}
						args[idx] = swiftcall.Int(obj)
					} else {
						args[idx] = swiftcall.Int(uintptr(ptr))
					}
					return runArgs(idx + 1)
				})
			}
			if nonNullParams != nil && nonNullParams[idx] && inVal.Pointer() == 0 {
				return fmt.Errorf("%w: %s parameter %d (%s)", ErrNilPointer, sig.CanonicalName, idx, sig.Params[idx])
			}
			args[idx] = reflectValueToSwiftArg(inVal, pt)
			return runArgs(idx + 1)
		}

		var callErr error
		if hasRecv {
			recv, _ := in[0].Interface().(*swiftgo.Value)
			if recv == nil {
				return fail(fmt.Errorf("%w: %s receiver (%s)", ErrNilPointer, sig.CanonicalName, recvNom.typ.Name()))
			}
			if vt := recv.Type(); vt.Valid() && vt.Kind() != swiftruntime.KindClass && vt.Kind() != swiftruntime.KindObjCClassWrapper {
				return fail(fmt.Errorf("swiftbind: %s receiver: got %s (%s), want class %s", sig.CanonicalName, vt.Name(), vt.Kind(), recvNom.typ.Name()))
			}
			callErr = recv.BorrowFor(lib, func(ptr unsafe.Pointer) error {
				obj := *(*uintptr)(ptr)
				if obj == 0 {
					return fmt.Errorf("%w: %s receiver (%s)", ErrNilPointer, sig.CanonicalName, recvNom.typ.Name())
				}
				selfObj = obj
				return runArgs(0)
			})
		} else {
			callErr = runArgs(0)
		}
		runtime.KeepAlive(in)
		if callErr != nil {
			return fail(callErr)
		}
		if !shape.HasResult {
			if shape.Throws {
				return []reflect.Value{zeroErrValue}
			}
			return nil
		}
		if shape.Throws {
			return []reflect.Value{outVal, zeroErrValue}
		}
		return []reflect.Value{outVal}
	})
}

func makeSyncFunc(bp *swiftgo.BoundPlan, shape goFuncShape, fnType reflect.Type, sig *funcSignature) reflect.Value {
	numParams := len(shape.Params)
	var zeroResult reflect.Value
	if shape.HasResult {
		zeroResult = reflect.Zero(shape.Result)
	}
	var nonNullParams []bool
	if sig != nil && len(sig.Params) == numParams {
		for i, swiftParam := range sig.Params {
			if isSwiftNonOptionalRawPointer(swiftParam) {
				if nonNullParams == nil {
					nonNullParams = make([]bool, numParams)
				}
				nonNullParams[i] = true
			}
		}
	}

	return reflect.MakeFunc(fnType, func(in []reflect.Value) []reflect.Value {
		var args []swiftcall.Arg
		if numParams > 0 {
			args = make([]swiftcall.Arg, numParams)
			for i, pt := range shape.Params {
				if nonNullParams != nil && nonNullParams[i] && in[i].Pointer() == 0 {
					err := fmt.Errorf("%w: %s parameter %d (%s)", ErrNilPointer, sig.CanonicalName, i, sig.Params[i])
					if !shape.Throws {
						panic(err)
					}
					errVal := reflect.ValueOf(err)
					if shape.HasResult {
						return []reflect.Value{zeroResult, errVal}
					}
					return []reflect.Value{errVal}
				}
				args[i] = reflectValueToSwiftArg(in[i], pt)
			}
		}

		res, err := bp.Execute(0, 0, args)
		runtime.KeepAlive(in)
		if err != nil {
			if !shape.Throws {
				panic(err)
			}
			errVal := reflect.ValueOf(err)
			if shape.HasResult {
				return []reflect.Value{zeroResult, errVal}
			}
			return []reflect.Value{errVal}
		}

		if !shape.HasResult {
			if shape.Throws {
				return []reflect.Value{zeroErrValue}
			}
			return nil
		}
		outVal := decodeResultValue(shape.Result, res.R1, uint64(res.F[0][0]))
		if shape.Throws {
			return []reflect.Value{outVal, zeroErrValue}
		}
		return []reflect.Value{outVal}
	})
}

func reflectValueToSwiftArg(v reflect.Value, t reflect.Type) swiftcall.Arg {
	switch t.Kind() {
	case reflect.Int, reflect.Int64:
		return swiftcall.Int(uintptr(v.Int()))
	case reflect.Uint, reflect.Uint64, reflect.Uintptr:
		return swiftcall.Int(uintptr(v.Uint()))
	case reflect.Int8:
		return swiftcall.Int8(int8(v.Int()))
	case reflect.Uint8:
		return swiftcall.Uint8(uint8(v.Uint()))
	case reflect.Int16:
		return swiftcall.Int16(int16(v.Int()))
	case reflect.Uint16:
		return swiftcall.Uint16(uint16(v.Uint()))
	case reflect.Int32:
		return swiftcall.Int32(int32(v.Int()))
	case reflect.Uint32:
		return swiftcall.Uint32(uint32(v.Uint()))
	case reflect.Bool:
		return swiftcall.Bool(v.Bool())
	case reflect.Float32:
		return swiftcall.Float32(float32(v.Float()))
	case reflect.Float64:
		return swiftcall.Float64(v.Float())
	case reflect.UnsafePointer:
		return swiftcall.Int(v.Pointer())
	default:
		panic(fmt.Sprintf("swiftbind: unexpected Go argument type %v", t))
	}
}

func decodeResultValue(t reflect.Type, word uintptr, floatBits uint64) reflect.Value {
	switch t.Kind() {
	case reflect.Int:
		return reflect.ValueOf(int(word))
	case reflect.Uint:
		return reflect.ValueOf(uint(word))
	case reflect.Uintptr:
		return reflect.ValueOf(word)
	case reflect.Int8:
		return reflect.ValueOf(int8(word))
	case reflect.Uint8:
		return reflect.ValueOf(uint8(word))
	case reflect.Int16:
		return reflect.ValueOf(int16(word))
	case reflect.Uint16:
		return reflect.ValueOf(uint16(word))
	case reflect.Int32:
		return reflect.ValueOf(int32(word))
	case reflect.Uint32:
		return reflect.ValueOf(uint32(word))
	case reflect.Int64:
		return reflect.ValueOf(int64(word))
	case reflect.Uint64:
		return reflect.ValueOf(uint64(word))
	case reflect.Bool:
		return reflect.ValueOf(word&1 != 0)
	case reflect.Float32:
		return reflect.ValueOf(math.Float32frombits(uint32(floatBits)))
	case reflect.Float64:
		return reflect.ValueOf(math.Float64frombits(floatBits))
	case reflect.UnsafePointer:
		return reflect.ValueOf(uintptrToUnsafePointer(word))
	default:
		panic(fmt.Sprintf("swiftbind: unexpected Go return type %v", t))
	}
}

// uintptrToUnsafePointer converts an opaque pointer word returned from a Swift
// ABI register into an unsafe.Pointer without performing pointer arithmetic
// from nil (which -race's checkptr rejects when Swift echoes back a Go heap
// address).
func uintptrToUnsafePointer(word uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&word))
}
