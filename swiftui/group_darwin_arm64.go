//go:build darwin && arm64

package swiftui

import (
	"github.com/tmc/swiftgo/swiftcall"
)

// Mangled SwiftUI symbols used by Group. The comment above the constant is
// its `swift demangle` output.
const (
	// nominal type descriptor for SwiftUI.Group
	groupDescriptor = "$s7SwiftUI5GroupVMn"
)

// Group consumes children and returns them as a passthrough container per
// the measured Group.init(content:) plan: no layout box, no alignment, no
// spacing — the initializer is VStack's minus both of those arguments.
func (a *App) Group(children ...*View) (*View, error) {
	return a.buildStack("Group", groupDescriptor, children, nil,
		func() ([]uintptr, error) { return nil, nil },
		func(result uintptr, args []swiftcall.Arg, hidden map[string]uintptr) error {
			_, err := a.executeS1(s1GroupInit, 0, result, args, hidden)
			return err
		})
}
