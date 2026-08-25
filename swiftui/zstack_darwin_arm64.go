//go:build darwin && arm64

package swiftui

import (
	"github.com/tmc/swiftgo/swiftcall"
)

// Mangled SwiftUI symbols used by ZStack. The comment above the constant is
// its `swift demangle` output.
const (
	// nominal type descriptor for SwiftUI.ZStack
	zstackDescriptor = "$s7SwiftUI6ZStackVMn"
)

// ZStack consumes children and returns them overlaid in the same frame,
// centered, per the measured ZStack.init(alignment:content:) plan.
//
// ZStack has no spacing parameter (unlike V/HStack) and takes a two-word
// Alignment, so it drives buildStack directly: the Alignment.center getter
// plan yields both payload registers, and no spacing words are passed.
func (a *App) ZStack(children ...*View) (*View, error) {
	return a.zstackWith(zstackDescriptor, children)
}

func (a *App) zstackWith(descriptor string, children []*View) (*View, error) {
	return a.buildStack("ZStack", descriptor, children, nil,
		func() ([]uintptr, error) {
			r, err := a.executeS1(s1AlignmentCenter, 0, 0, nil, nil)
			if err != nil {
				return nil, err
			}
			return []uintptr{r.R1, r.R2}, nil
		},
		func(result uintptr, args []swiftcall.Arg, hidden map[string]uintptr) error {
			_, err := a.executeS1(s1ZStackInit, 0, result, args, hidden)
			return err
		})
}
