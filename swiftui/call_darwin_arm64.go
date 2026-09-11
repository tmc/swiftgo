//go:build darwin && arm64

package swiftui

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

// s1CallSpec is the generated part of one admitted SwiftUI call. Hidden names
// keep generic metadata and witnesses in the order established by the
// declaration; their pointer values remain runtime facts.
type s1CallSpec struct {
	Identity     string
	MinimumMacOS string
	Descriptor   string
	Hidden       []string
	Plan         swiftcall.Plan
}

func (a *App) executeS1(spec s1CallSpec, self, result uintptr, args []swiftcall.Arg, values map[string]uintptr) (swiftcall.Result, error) {
	if err := swiftcall.RequireMacOS(spec.MinimumMacOS); err != nil {
		return swiftcall.Result{}, fmt.Errorf("%s: %w", spec.Identity, err)
	}
	fn, err := a.rt.Symbol(spec.Plan.Symbol)
	if err != nil {
		return swiftcall.Result{}, fmt.Errorf("%s: %w", spec.Identity, err)
	}
	hidden, err := hiddenArgs(spec, values)
	if err != nil {
		return swiftcall.Result{}, err
	}
	r, err := spec.Plan.Execute(fn, self, result, args, hidden...)
	if err != nil {
		return swiftcall.Result{}, fmt.Errorf("%s: %w", spec.Identity, err)
	}
	return r, nil
}

func hiddenArgs(spec s1CallSpec, values map[string]uintptr) ([]uintptr, error) {
	hidden := make([]uintptr, len(spec.Hidden))
	for i, name := range spec.Hidden {
		value, ok := values[name]
		if !ok || value == 0 {
			return nil, fmt.Errorf("%s: missing hidden argument %q", spec.Identity, name)
		}
		hidden[i] = value
	}
	return hidden, nil
}
