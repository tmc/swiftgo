package swiftgo

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type codecKind uint8

const (
	codecNone codecKind = iota
	codecInt
	codecBool
	codecFloat32
	codecFloat64
	codecPointer
	codecIndirect
	codecClass
	codecDirectWords
)

// ArgCodec describes how one Go argument passed to [Library.ExecValue] or
// [Library.ExecVoid] is lowered into one or more [swiftcall.Arg] words.
type ArgCodec struct {
	kind  codecKind
	words int
}

// ResultCodec describes how a Swift return value from [Library.ExecValue] is
// materialized into an owned [*Value].
type ResultCodec struct {
	kind  codecKind
	words int
}

// CodecInt encodes a Go integer (int, int64, int32, int16, int8, uint, uint64,
// uint32, uint16, uint8, or uintptr) as one integer register word.
func CodecInt() ArgCodec { return ArgCodec{kind: codecInt, words: 1} }

// CodecBool encodes a Go bool as one integer register word (0 or 1).
func CodecBool() ArgCodec { return ArgCodec{kind: codecBool, words: 1} }

// CodecFloat32 encodes a Go float32 as one floating-point register word.
func CodecFloat32() ArgCodec { return ArgCodec{kind: codecFloat32, words: 1} }

// CodecFloat64 encodes a Go float64 as one floating-point register word.
func CodecFloat64() ArgCodec { return ArgCodec{kind: codecFloat64, words: 1} }

// CodecPointer encodes a Go unsafe.Pointer or uintptr as one integer word.
func CodecPointer() ArgCodec { return ArgCodec{kind: codecPointer, words: 1} }

// CodecIndirect borrows a [*Value] for the owning [Library] and passes its
// pinned storage pointer as one integer register word.
func CodecIndirect() ArgCodec { return ArgCodec{kind: codecIndirect, words: 1} }

// CodecClass borrows a class-typed [*Value] for the owning [Library] and
// passes its 8-byte Swift object pointer word as one integer register word.
func CodecClass() ArgCodec { return ArgCodec{kind: codecClass, words: 1} }

// CodecDirectWords borrows a [*Value] for the owning [Library] and expands its
// first n (1..4) 64-bit words into consecutive integer register arguments,
// matching @frozen direct multi-word Swift structs (such as SwiftUI.Text).
func CodecDirectWords(n int) ArgCodec { return ArgCodec{kind: codecDirectWords, words: n} }

// ResultNone indicates a Void-returning operation (used with [Library.ExecVoid]).
func ResultNone() ResultCodec { return ResultCodec{kind: codecNone} }

// ResultIndirect allocates an owned [*Value] of [Op.RetType] and passes its
// storage address in x8 (indirect result buffer).
func ResultIndirect() ResultCodec { return ResultCodec{kind: codecIndirect} }

// ResultDirectWords allocates an owned [*Value] of [Op.RetType] and copies
// n (1..4) returned integer register words (R1..R4) into its storage.
func ResultDirectWords(n int) ResultCodec { return ResultCodec{kind: codecDirectWords, words: n} }

// Op is a declarative, table-driven Swift call descriptor pairing a
// compiler-proven [swiftcall.Plan] with argument/result codecs and an optional
// return type symbol ([Op.RetType]: either a "...Ma" metadata accessor symbol
// or a mangled type name such as "Si").
//
// Generated packages can define one package-level Op per Swift operation and
// invoke it through [Library.ExecValue], [Library.ExecValueOn],
// [Library.ExecVoid], or [Library.ExecVoidOn], which cache the bound plan and
// return metadata per [Library].
type Op struct {
	Plan    swiftcall.Plan
	RetType string
	Args    []ArgCodec
	Result  ResultCodec
}

func (l *Library) bindOp(op *Op) (*BoundPlan, error) {
	if op == nil {
		return nil, errors.New("swiftgo: nil Op")
	}
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return nil, ErrClosed
	}
	if bp, ok := l.opPlans[op]; ok {
		l.mu.RUnlock()
		return bp, nil
	}
	l.mu.RUnlock()

	bp, err := l.Bind(op.Plan)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return nil, ErrClosed
	}
	if l.opPlans == nil {
		l.opPlans = make(map[*Op]*BoundPlan)
	}
	l.opPlans[op] = bp
	l.mu.Unlock()
	return bp, nil
}

func (l *Library) resolveOpRetType(retType string) (swiftruntime.Type, error) {
	if retType == "" {
		return swiftruntime.Type{}, errors.New("swiftgo: Op has empty RetType")
	}
	if strings.HasSuffix(retType, "Ma") {
		return l.TypeByAccessor(retType)
	}
	return l.TypeByMangledName(retType)
}

// ExecValue binds op (cached on l), marshals args according to op.Args,
// invokes Swift, and returns the resulting owned [*Value] of op.RetType.
func (l *Library) ExecValue(op *Op, args ...any) (*Value, error) {
	return l.execValue(op, nil, args)
}

// ExecValueOn executes op with self borrowed in x20 (swiftself) and returns
// the resulting owned [*Value] of op.RetType.
func (l *Library) ExecValueOn(op *Op, self *Value, args ...any) (*Value, error) {
	if self == nil {
		return nil, ErrClosed
	}
	return l.execValue(op, self, args)
}

// ExecVoid binds op (cached on l), marshals args according to op.Args, and
// invokes Swift for a Void-returning operation.
func (l *Library) ExecVoid(op *Op, args ...any) error {
	_, err := l.execVoid(op, nil, args)
	return err
}

// ExecVoidOn executes a Void-returning op with self borrowed in x20.
func (l *Library) ExecVoidOn(op *Op, self *Value, args ...any) error {
	if self == nil {
		return ErrClosed
	}
	_, err := l.execVoid(op, self, args)
	return err
}

func (l *Library) execVoid(op *Op, self *Value, args []any) (swiftcall.Result, error) {
	bp, err := l.bindOp(op)
	if err != nil {
		return swiftcall.Result{}, err
	}
	if len(args) != len(op.Args) {
		return swiftcall.Result{}, fmt.Errorf("swiftgo: op %s expects %d args, got %d", op.Plan.Symbol, len(op.Args), len(args))
	}
	var out swiftcall.Result
	err = l.withMarshaledArgs(op, self, args, func(selfWord uintptr, callArgs []swiftcall.Arg) error {
		var cerr error
		out, cerr = bp.Execute(selfWord, 0, callArgs)
		return cerr
	})
	return out, err
}

func (l *Library) execValue(op *Op, self *Value, args []any) (*Value, error) {
	bp, err := l.bindOp(op)
	if err != nil {
		return nil, err
	}
	if len(args) != len(op.Args) {
		return nil, fmt.Errorf("swiftgo: op %s expects %d args, got %d", op.Plan.Symbol, len(op.Args), len(args))
	}
	retType, err := l.resolveOpRetType(op.RetType)
	if err != nil {
		return nil, err
	}

	switch op.Result.kind {
	case codecIndirect:
		var val *Value
		err = l.withMarshaledArgs(op, self, args, func(selfWord uintptr, callArgs []swiftcall.Arg) error {
			var verr error
			val, verr = l.NewValue(retType, func(dst unsafe.Pointer) error {
				_, cerr := bp.Execute(selfWord, uintptr(dst), callArgs)
				return cerr
			})
			return verr
		})
		if err != nil {
			return nil, err
		}
		return val, nil

	case codecDirectWords:
		n := op.Result.words
		if n < 1 || n > 4 {
			return nil, fmt.Errorf("swiftgo: op %s invalid ResultDirectWords(%d), want 1..4", op.Plan.Symbol, n)
		}
		layout := retType.Layout()
		if layout.Size > uintptr(n)*8 {
			return nil, fmt.Errorf("swiftgo: op %s return type %s size %d exceeds %d direct words", op.Plan.Symbol, retType.Name(), layout.Size, n)
		}
		var res swiftcall.Result
		err = l.withMarshaledArgs(op, self, args, func(selfWord uintptr, callArgs []swiftcall.Arg) error {
			var cerr error
			res, cerr = bp.Execute(selfWord, 0, callArgs)
			return cerr
		})
		if err != nil {
			return nil, err
		}
		words := [4]uintptr{res.R1, res.R2, res.R3, res.R4}
		return l.NewValue(retType, func(dst unsafe.Pointer) error {
			dstBytes := unsafe.Slice((*byte)(dst), layout.Size)
			srcBytes := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), uintptr(n)*8)
			copy(dstBytes, srcBytes[:layout.Size])
			runtime.KeepAlive(words)
			return nil
		})

	default:
		return nil, fmt.Errorf("swiftgo: op %s has unsupported ResultCodec kind %d for ExecValue", op.Plan.Symbol, op.Result.kind)
	}
}

func (l *Library) withMarshaledArgs(op *Op, self *Value, args []any, fn func(selfWord uintptr, callArgs []swiftcall.Arg) error) error {
	totalWords := 0
	for _, c := range op.Args {
		if c.kind == codecDirectWords {
			if c.words < 1 || c.words > 4 {
				return fmt.Errorf("swiftgo: op %s invalid CodecDirectWords(%d), want 1..4", op.Plan.Symbol, c.words)
			}
			totalWords += c.words
		} else {
			totalWords++
		}
	}
	var callArgs []swiftcall.Arg
	if totalWords > 0 {
		callArgs = make([]swiftcall.Arg, 0, totalWords)
	}

	var selfWord uintptr
	var step func(i int, acc []swiftcall.Arg) error
	step = func(i int, acc []swiftcall.Arg) error {
		if i >= len(args) {
			return fn(selfWord, acc)
		}
		codec := op.Args[i]
		raw := args[i]
		switch codec.kind {
		case codecInt:
			w, err := anyToUintptr(raw)
			if err != nil {
				return fmt.Errorf("swiftgo: op %s arg %d: %w", op.Plan.Symbol, i, err)
			}
			return step(i+1, append(acc, swiftcall.Int(w)))
		case codecBool:
			b, ok := raw.(bool)
			if !ok {
				return fmt.Errorf("swiftgo: op %s arg %d: want bool, got %T", op.Plan.Symbol, i, raw)
			}
			var w uintptr
			if b {
				w = 1
			}
			return step(i+1, append(acc, swiftcall.Int(w)))
		case codecFloat32:
			f, ok := raw.(float32)
			if !ok {
				return fmt.Errorf("swiftgo: op %s arg %d: want float32, got %T", op.Plan.Symbol, i, raw)
			}
			return step(i+1, append(acc, swiftcall.Float32(f)))
		case codecFloat64:
			f, ok := raw.(float64)
			if !ok {
				return fmt.Errorf("swiftgo: op %s arg %d: want float64, got %T", op.Plan.Symbol, i, raw)
			}
			return step(i+1, append(acc, swiftcall.Float64(f)))
		case codecPointer:
			switch p := raw.(type) {
			case unsafe.Pointer:
				return step(i+1, append(acc, swiftcall.Int(uintptr(p))))
			case uintptr:
				return step(i+1, append(acc, swiftcall.Int(p)))
			default:
				return fmt.Errorf("swiftgo: op %s arg %d: want unsafe.Pointer or uintptr, got %T", op.Plan.Symbol, i, raw)
			}
		case codecIndirect:
			v, ok := raw.(*Value)
			if !ok || v == nil {
				return fmt.Errorf("swiftgo: op %s arg %d: want non-nil *Value, got %T", op.Plan.Symbol, i, raw)
			}
			return v.BorrowFor(l, func(ptr unsafe.Pointer) error {
				return step(i+1, append(acc, swiftcall.Int(uintptr(ptr))))
			})
		case codecClass:
			v, ok := raw.(*Value)
			if !ok || v == nil {
				return fmt.Errorf("swiftgo: op %s arg %d: want non-nil *Value, got %T", op.Plan.Symbol, i, raw)
			}
			return v.BorrowFor(l, func(ptr unsafe.Pointer) error {
				return step(i+1, append(acc, swiftcall.Int(*(*uintptr)(ptr))))
			})
		case codecDirectWords:
			v, ok := raw.(*Value)
			if !ok || v == nil {
				return fmt.Errorf("swiftgo: op %s arg %d: want non-nil *Value, got %T", op.Plan.Symbol, i, raw)
			}
			return v.BorrowFor(l, func(ptr unsafe.Pointer) error {
				var words [4]uintptr
				sz := v.Type().Layout().Size
				maxBytes := uintptr(codec.words) * 8
				if sz > maxBytes {
					return fmt.Errorf("swiftgo: op %s arg %d: type %s size %d exceeds %d direct words", op.Plan.Symbol, i, v.Type().Name(), sz, codec.words)
				}
				src := unsafe.Slice((*byte)(ptr), sz)
				dst := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), maxBytes)
				copy(dst, src)
				for k := 0; k < codec.words; k++ {
					acc = append(acc, swiftcall.Int(words[k]))
				}
				return step(i+1, acc)
			})
		default:
			return fmt.Errorf("swiftgo: op %s arg %d: invalid ArgCodec", op.Plan.Symbol, i)
		}
	}

	if self != nil {
		return self.BorrowFor(l, func(ptr unsafe.Pointer) error {
			if self.Type().Kind() == swiftruntime.KindClass || self.Type().Kind() == swiftruntime.KindObjCClassWrapper {
				selfWord = *(*uintptr)(ptr)
			} else {
				selfWord = uintptr(ptr)
			}
			return step(0, callArgs)
		})
	}
	return step(0, callArgs)
}

func anyToUintptr(v any) (uintptr, error) {
	switch x := v.(type) {
	case int:
		return uintptr(x), nil
	case int64:
		return uintptr(x), nil
	case int32:
		return uintptr(x), nil
	case int16:
		return uintptr(x), nil
	case int8:
		return uintptr(x), nil
	case uint:
		return uintptr(x), nil
	case uint64:
		return uintptr(x), nil
	case uint32:
		return uintptr(x), nil
	case uint16:
		return uintptr(x), nil
	case uint8:
		return uintptr(x), nil
	case uintptr:
		return x, nil
	default:
		return 0, fmt.Errorf("want integer, got %T", v)
	}
}
