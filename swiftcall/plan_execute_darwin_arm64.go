//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
)

// Execute validates p and performs the call it describes. fn is the resolved
// symbol address; self is the x20 value (a receiver pointer for a method or
// property, type metadata for an initializer); resultPtr is the x8 value
// written through when the plan's result is indirect; args are the runtime
// argument values, one per p.Args, in source order.
//
// The plan decides where every value goes: the executor reads the placement
// out of the plan rather than deriving it, so a plan that names a different
// register, a different stack slot, a dropped self or a changed indirect
// result produces a different call. That is exactly what the differential
// exists to catch.
func (p Plan) Execute(fn, self, resultPtr uintptr, args []Arg) (Result, error) {
	if err := p.Validate(); err != nil {
		return Result{}, err
	}
	if fn == 0 {
		return Result{}, errors.New("nil Swift target")
	}
	if len(args) != len(p.Args) {
		return Result{}, fmt.Errorf("plan %s: %d argument values for %d placements",
			p.Symbol, len(args), len(p.Args))
	}
	c := &callArgs{fn: fn}
	if p.Self == SelfPointer || p.Self == SelfMetatype {
		c.self = self
	}
	if p.IndirectResult {
		c.resultPtr = resultPtr
	}
	for i, spec := range p.Args {
		a := args[i]
		if a.Kind != spec.Kind {
			return Result{}, fmt.Errorf("plan %s argument %d: value kind %d, plan kind %d",
				p.Symbol, i, a.Kind, spec.Kind)
		}
		switch spec.Kind {
		case KindInt:
			if spec.Reg >= 0 {
				c.a[spec.Reg] = a.Lo
			} else {
				c.stack[spec.Stack] = a.Lo
			}
		case KindFloat:
			if spec.Reg >= 0 {
				c.f[spec.Reg][0] = a.Lo
			} else {
				c.stack[spec.Stack] = a.Lo
			}
		case KindVector:
			if spec.Reg < 0 {
				return Result{}, fmt.Errorf("plan %s argument %d: a vector cannot be stacked", p.Symbol, i)
			}
			c.f[spec.Reg][0], c.f[spec.Reg][1] = a.Lo, a.Hi
		}
	}
	do(c)
	return Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr, Err: c.err}, nil
}
