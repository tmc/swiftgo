//go:build darwin && amd64

package swiftcall

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
)

const (
	amd64ArgumentRegisters = 6 // Low-level calls also serve runtime entry points.
	amd64PlanWords         = 2
)

var errAMD64Shape = errors.New("swiftcall: darwin/amd64 requires a synchronous register-only word call without self or throws")

// Call invokes a nonthrowing Swift symbol whose integer/pointer arguments and
// first two results use the C ABI registers. self must be zero. The caller
// must pin and keep alive any Go memory addressed by an argument.
func Call(fn, self uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	return CallIndirect(fn, self, 0, args, arguments)
}

// CallIndirect accepts the same calls as [Call]. Indirect results and self
// are unsupported on darwin/amd64.
func CallIndirect(fn, self, resultPtr uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	if fn == 0 {
		return 0, 0, 0, 0, errors.New("nil Swift target")
	}
	if self != 0 || resultPtr != 0 || arguments < 0 || arguments > amd64ArgumentRegisters {
		return 0, 0, 0, 0, errAMD64Shape
	}
	if args == nil {
		if arguments != 0 {
			return 0, 0, 0, 0, errors.New("nil arguments pointer")
		}
		args = &[maxArguments]uintptr{}
	}
	r1, r2, _ = purego.SyscallN(fn, args[:arguments]...)
	return r1, r2, 0, 0, nil
}

// Invoke calls a nonthrowing Swift symbol with word arguments in source order.
// self and resultPtr must be zero. The caller owns and pins addressed memory.
func Invoke(fn, self, resultPtr uintptr, args []Arg) (Result, error) {
	if len(args) > amd64ArgumentRegisters {
		return Result{}, errAMD64Shape
	}
	var words [maxArguments]uintptr
	for i, arg := range args {
		if !amd64Word(arg) {
			return Result{}, errAMD64Shape
		}
		words[i] = arg.Lo
	}
	r1, r2, _, _, err := CallIndirect(fn, self, resultPtr, &words, len(args))
	return Result{R1: r1, R2: r2}, err
}

func amd64Word(a Arg) bool {
	return a.Kind == KindInt && (a.Width == 0 || a.Width == 8) && (a.Align == 0 || a.Align == 8)
}

// Execute validates p and calls a self-free, nonthrowing symbol with dense
// up to two integer argument words and a word or void result. An argument
// such as String occupies two consecutive registers.
func (p Plan) Execute(fn, self, resultPtr uintptr, args []Arg, hidden ...uintptr) (Result, error) {
	if err := p.Validate(); err != nil {
		return Result{}, err
	}
	if p.Self != SelfNone || self != 0 || p.IndirectResult || resultPtr != 0 ||
		p.Coroutine || p.effectiveThrowKind() != ThrowNone || len(p.Hidden) != 0 || len(hidden) != 0 ||
		(p.Result.Kind != ResultNone && p.Result.Kind != ResultInt) ||
		p.Result.Reg != 0 || p.Result.Count > 1 {
		return Result{}, fmt.Errorf("plan %s: %w", p.Symbol, errAMD64Shape)
	}
	if len(args) != len(p.Args) {
		return Result{}, fmt.Errorf("plan %s: %d argument values for %d placements", p.Symbol, len(args), len(p.Args))
	}
	var words [maxArguments]uintptr
	n := 0
	for i, spec := range p.Args {
		count := max(spec.Count, 1)
		arg := args[i]
		if spec.Reg != n || spec.Stack >= 0 || spec.Kind != KindInt || spec.Width != 8 ||
			spec.Align != 8 || spec.InOut || n+count > amd64PlanWords || !amd64Word(arg) {
			return Result{}, fmt.Errorf("plan %s argument %d: %w", p.Symbol, i, errAMD64Shape)
		}
		words[n] = arg.Lo
		if count == 2 {
			words[n+1] = arg.Hi
		}
		n += count
	}
	r1, _, _, _, err := Call(fn, 0, &words, n)
	if p.Result.Kind == ResultNone {
		return Result{}, err
	}
	return Result{R1: r1}, err
}
