package swiftgo

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// CallArg describes a single argument marshaled into a Swift call by
// [Library.CallScalar], [Library.CallDirectValue], [Library.CallIndirectValue],
// [Library.CallValueOn], [Library.CallDirectFloatValue], or
// [Library.CallIndirectSelf].
type CallArg struct {
	arg  swiftcall.Arg
	val  *Value
	mode uint8
}

// RawArg passes a pre-built [swiftcall.Arg] verbatim.
func RawArg(a swiftcall.Arg) CallArg { return CallArg{arg: a} }

// ValPtr borrows v for the call's [Library] and passes its pinned storage
// pointer (with runtime.KeepAlive across the Swift call).
func ValPtr(v *Value) CallArg { return CallArg{val: v, mode: 1} }

// ValDirect borrows v for the call's [Library] and reads its direct register
// words according to the matching [swiftcall.ArgSpec] (with runtime.KeepAlive
// across the Swift call).
func ValDirect(v *Value) CallArg { return CallArg{val: v, mode: 2} }

// ValTakePtr clones v before entering Swift, passes the clone's storage
// pointer as an @owned/@in argument, rolls back (closes) the clone if any
// pre-entry check fails, and discards Go ownership once Swift is entered.
func ValTakePtr(v *Value) CallArg { return CallArg{val: v, mode: 3} }

// ValTakeDirect clones v before entering Swift, reads its direct register
// words according to the matching [swiftcall.ArgSpec] as an @owned argument,
// rolls back (closes) the clone if any pre-entry check fails, and discards Go
// ownership once Swift is entered.
func ValTakeDirect(v *Value) CallArg { return CallArg{val: v, mode: 4} }

func readDirectArg(p unsafe.Pointer, size uintptr, spec swiftcall.ArgSpec) swiftcall.Arg {
	count := spec.Count
	if count <= 0 {
		count = 1
	}
	if count == 1 {
		switch spec.Kind {
		case swiftcall.KindInt:
			switch spec.Width {
			case 1:
				return swiftcall.Uint8(*(*uint8)(p))
			case 2:
				return swiftcall.Uint16(*(*uint16)(p))
			case 4:
				return swiftcall.Uint32(*(*uint32)(p))
			default:
				return swiftcall.Int(*(*uintptr)(p))
			}
		case swiftcall.KindFloat:
			if spec.Width == 4 {
				return swiftcall.Arg{Lo: uintptr(*(*uint32)(p)), Kind: swiftcall.KindFloat, Width: 4, Align: 4}
			}
			return swiftcall.Arg{Lo: *(*uintptr)(p), Kind: swiftcall.KindFloat, Width: 8, Align: 8}
		case swiftcall.KindVector:
			return swiftcall.Vector(*(*uint64)(p), *(*uint64)(unsafe.Add(p, 8)))
		}
	}
	var w [4]uintptr
	if spec.Kind == swiftcall.KindFloat && size == uintptr(count*4) {
		for k := 0; k < count && k < 4; k++ {
			w[k] = uintptr(*(*uint32)(unsafe.Add(p, k*4)))
		}
	} else {
		n := uintptr(count * 8)
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), n), unsafe.Slice((*byte)(p), min(size, n)))
	}
	if spec.Kind == swiftcall.KindFloat {
		width := uint8(spec.Width)
		if width == 0 {
			width = 8
		}
		return swiftcall.Arg{Lo: w[0], Hi: w[1], W3: w[2], W4: w[3], Kind: swiftcall.KindFloat, Width: width, Align: width}
	}
	return swiftcall.Arg{Lo: w[0], Hi: w[1], W3: w[2], W4: w[3], Kind: swiftcall.KindInt}
}

func (l *Library) bindCachedPlan(plan swiftcall.Plan) (*BoundPlan, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return nil, ErrClosed
	}
	if bp, ok := l.planCache[plan.Symbol]; ok {
		l.mu.RUnlock()
		return bp, nil
	}
	l.mu.RUnlock()

	bp, err := l.Bind(plan)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return nil, ErrClosed
	}
	if l.planCache == nil {
		l.planCache = make(map[string]*BoundPlan)
	}
	l.planCache[plan.Symbol] = bp
	l.mu.Unlock()
	return bp, nil
}

func (l *Library) prepareCallArgs(specs []swiftcall.ArgSpec, in []CallArg) ([]swiftcall.Arg, []*Value, []*Value, error) {
	if len(in) == 0 {
		return nil, nil, nil, nil
	}
	args := make([]swiftcall.Arg, len(in))
	var keep, taken []*Value
	cleanup := func() {
		for _, v := range taken {
			_ = v.Close()
		}
	}
	for i, a := range in {
		switch a.mode {
		case 0:
			args[i] = a.arg
		case 1, 2:
			if a.val == nil {
				cleanup()
				return nil, nil, nil, ErrClosed
			}
			p, err := a.val.PointerFor(l)
			if err != nil {
				cleanup()
				return nil, nil, nil, err
			}
			if a.mode == 1 {
				args[i] = swiftcall.Int(uintptr(p))
			} else {
				if i >= len(specs) {
					cleanup()
					return nil, nil, nil, fmt.Errorf("swiftgo: direct arg %d exceeds plan arg count %d", i, len(specs))
				}
				args[i] = readDirectArg(p, a.val.Type().Layout().Size, specs[i])
			}
			keep = append(keep, a.val)
		case 3, 4:
			if a.val == nil {
				cleanup()
				return nil, nil, nil, ErrClosed
			}
			if _, err := a.val.PointerFor(l); err != nil {
				cleanup()
				return nil, nil, nil, err
			}
			cp, err := a.val.Clone()
			if err != nil {
				cleanup()
				return nil, nil, nil, err
			}
			p, err := cp.Pointer()
			if err != nil {
				_ = cp.Close()
				cleanup()
				return nil, nil, nil, err
			}
			taken = append(taken, cp)
			if a.mode == 3 {
				args[i] = swiftcall.Int(uintptr(p))
			} else {
				if i >= len(specs) {
					cleanup()
					return nil, nil, nil, fmt.Errorf("swiftgo: direct take arg %d exceeds plan arg count %d", i, len(specs))
				}
				args[i] = readDirectArg(p, cp.Type().Layout().Size, specs[i])
			}
		}
	}
	return args, keep, taken, nil
}

func (l *Library) execCallArgs(bp *BoundPlan, plan swiftcall.Plan, self *Value, directSelf bool, result uintptr, in []CallArg) (swiftcall.Result, error) {
	args, keep, taken, err := l.prepareCallArgs(plan.Args, in)
	if err != nil {
		return swiftcall.Result{}, err
	}
	called := false
	defer func() {
		for _, v := range taken {
			if called {
				v.Discard()
			} else {
				_ = v.Close()
			}
		}
	}()
	var res swiftcall.Result
	if self != nil {
		if directSelf {
			err = self.BorrowFor(l, func(ptr unsafe.Pointer) error {
				sz := self.Type().Layout().Size
				if sz > 8 {
					return fmt.Errorf("swiftgo: direct self type %s size %d exceeds 8 bytes", self.Type().Name(), sz)
				}
				var selfWord uintptr
				if sz > 0 {
					copy(unsafe.Slice((*byte)(unsafe.Pointer(&selfWord)), sz), unsafe.Slice((*byte)(ptr), sz))
				}
				called = true
				var cerr error
				res, cerr = bp.Execute(selfWord, result, args)
				return cerr
			})
		} else {
			called = true
			res, err = bp.ExecuteOn(self, result, args)
		}
	} else {
		called = true
		res, err = bp.Execute(0, result, args)
	}
	for _, v := range keep {
		runtime.KeepAlive(v)
	}
	return res, err
}

func (l *Library) callValueResult(plan swiftcall.Plan, accessor string, self *Value, directSelf bool, directBytes, floatWidth uintptr, args []CallArg) (*Value, error) {
	bp, err := l.bindCachedPlan(plan)
	if err != nil {
		return nil, err
	}
	typ, err := l.TypeByAccessor(accessor)
	if err != nil {
		return nil, err
	}
	size := typ.Layout().Size
	if floatWidth != 0 {
		if size != directBytes {
			return nil, fmt.Errorf("swiftgo: direct floating-point value size %d does not match %d register bytes", size, directBytes)
		}
	} else if directBytes != 0 && size > directBytes {
		return nil, fmt.Errorf("swiftgo: direct value size %d exceeds %d register bytes", size, directBytes)
	}
	return l.NewValue(typ, func(dst unsafe.Pointer) error {
		if directBytes == 0 {
			_, err := l.execCallArgs(bp, plan, self, directSelf, uintptr(dst), args)
			return err
		}
		res, err := l.execCallArgs(bp, plan, self, directSelf, 0, args)
		if err != nil {
			return err
		}
		switch floatWidth {
		case 4:
			words := [4]uint32{uint32(res.F[0][0]), uint32(res.F[1][0]), uint32(res.F[2][0]), uint32(res.F[3][0])}
			copy(unsafe.Slice((*byte)(dst), size), unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), size))
		case 8:
			words := [4]uintptr{res.F[0][0], res.F[1][0], res.F[2][0], res.F[3][0]}
			copy(unsafe.Slice((*byte)(dst), size), unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), size))
		default:
			words := [4]uintptr{res.R1, res.R2, res.R3, res.R4}
			copy(unsafe.Slice((*byte)(dst), size), unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), size))
		}
		return nil
	})
}

// CallScalar binds plan (cached on l) and invokes Swift with optional self and
// args, returning the raw [swiftcall.Result].
func (l *Library) CallScalar(plan swiftcall.Plan, self *Value, directSelf bool, args ...CallArg) (swiftcall.Result, error) {
	bp, err := l.bindCachedPlan(plan)
	if err != nil {
		return swiftcall.Result{}, err
	}
	return l.execCallArgs(bp, plan, self, directSelf, 0, args)
}

// CallDirectValue binds plan (cached on l), invokes Swift with args, and copies
// up to maxBytes of direct integer register results (R1..R4) into a new owned
// [*Value] whose metadata is resolved via accessor.
func (l *Library) CallDirectValue(plan swiftcall.Plan, accessor string, maxBytes uintptr, args ...CallArg) (*Value, error) {
	return l.callValueResult(plan, accessor, nil, false, maxBytes, 0, args)
}

// CallIndirectValue binds plan (cached on l), allocates a new owned [*Value]
// whose metadata is resolved via accessor, and invokes Swift with its storage
// address in x8.
func (l *Library) CallIndirectValue(plan swiftcall.Plan, accessor string, args ...CallArg) (*Value, error) {
	return l.callValueResult(plan, accessor, nil, false, 0, 0, args)
}

// CallValueOn invokes plan on receiver self and materializes the result into a
// new owned [*Value] whose metadata is resolved via accessor (indirect via x8
// when directBytes == 0, or direct integer registers R1..R4 otherwise).
func (l *Library) CallValueOn(self *Value, directSelf bool, plan swiftcall.Plan, accessor string, directBytes uintptr, args ...CallArg) (*Value, error) {
	return l.callValueResult(plan, accessor, self, directSelf, directBytes, 0, args)
}

// CallDirectFloatValue invokes plan (optionally on self) and copies count
// floating-point register results of byte width width (4 or 8) from F[0..3]
// into a new owned [*Value] whose metadata is resolved via accessor.
func (l *Library) CallDirectFloatValue(plan swiftcall.Plan, accessor string, self *Value, directSelf bool, width, count uintptr, args ...CallArg) (*Value, error) {
	return l.callValueResult(plan, accessor, self, directSelf, width*count, width, args)
}

// CallIndirectSelf clones self, passes the clone's storage address in x20,
// allocates an indirect result [*Value] of retType in x8, and passes hidden
// metadata/witness arguments alongside args.
func (l *Library) CallIndirectSelf(plan swiftcall.Plan, self *Value, retType swiftruntime.Type, hidden []uintptr, args ...CallArg) (*Value, error) {
	if self == nil {
		return nil, ErrClosed
	}
	bp, err := l.bindCachedPlan(plan)
	if err != nil {
		return nil, err
	}
	callArgs, keep, taken, err := l.prepareCallArgs(plan.Args, args)
	if err != nil {
		return nil, err
	}
	called := false
	defer func() {
		for _, v := range taken {
			if called {
				v.Discard()
			} else {
				_ = v.Close()
			}
		}
	}()
	gself, err := self.Clone()
	if err != nil {
		return nil, err
	}
	defer gself.Close()
	selfPtr, err := gself.PointerFor(l)
	if err != nil {
		return nil, err
	}
	retVal, err := l.NewValue(retType, func(dst unsafe.Pointer) error {
		called = true
		_, err := bp.Execute(uintptr(selfPtr), uintptr(dst), callArgs, hidden...)
		return err
	})
	for _, v := range keep {
		runtime.KeepAlive(v)
	}
	return retVal, err
}

// AssociatedMetadata resolves an associated type's runtime metadata on typ for
// protocol protoName using swift_getAssociatedTypeWitness.
func AssociatedMetadata(rt *swiftruntime.Runtime, typ swiftruntime.Type, protoName, baseName, memberName string) (swiftruntime.Type, error) {
	pt, err := rt.ProtocolBySymbol(protoName)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	wt, err := typ.WitnessTable(pt)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	base, err := rt.Symbol(baseName)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	member, err := rt.Symbol(memberName)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	fn, err := rt.Symbol("swift_getAssociatedTypeWitness")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	words := []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(wt), swiftcall.Int(typ.Pointer()), swiftcall.Int(base), swiftcall.Int(member)}
	result, err := swiftcall.Invoke(fn, 0, 0, words)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	if result.R1 == 0 || result.R2 != 0 {
		return swiftruntime.Type{}, fmt.Errorf("swiftgo: incomplete associated type metadata")
	}
	return rt.TypeFromPointer(result.R1)
}

// AssociatedWitnessWord resolves symbol name in rt and invokes it with args,
// returning its non-zero R1 witness/metadata word.
func AssociatedWitnessWord(rt *swiftruntime.Runtime, name string, args ...uintptr) (uintptr, error) {
	fn, err := rt.Symbol(name)
	if err != nil {
		return 0, err
	}
	words := make([]swiftcall.Arg, len(args))
	for i, arg := range args {
		words[i] = swiftcall.Int(arg)
	}
	result, err := swiftcall.Invoke(fn, 0, 0, words)
	if err != nil {
		return 0, err
	}
	if result.R1 == 0 {
		return 0, fmt.Errorf("swiftgo: missing associated metadata witness")
	}
	return result.R1, nil
}

// DecodeStringResult decodes a direct 2-word Swift.String return value (x0/x1)
// into a Go string, releasing the Swift String when release is true.
func DecodeStringResult(r1, r2 uintptr, release bool) (string, error) {
	sret := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
	text, err := sret.GoString()
	if release {
		if relErr := sret.Release(); err == nil && relErr != nil {
			return "", relErr
		}
	}
	return text, err
}
