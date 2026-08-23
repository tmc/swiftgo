//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Mangled SwiftUI symbols used by HStack and Spacer. The comment above each
// constant is its `swift demangle` output.
const (
	// nominal type descriptor for SwiftUI.HStack
	hstackDescriptor = "$s7SwiftUI6HStackVMn"
	// SwiftUI.HStack.init(alignment: SwiftUI.VerticalAlignment, spacing: CoreGraphics.CGFloat?, content: () -> A) -> SwiftUI.HStack<A>
	hstackInit = "$s7SwiftUI6HStackV9alignment7spacing7contentACyxGAA17VerticalAlignmentV_12CoreGraphics7CGFloatVSgxyXEtcfC"
	// static SwiftUI.VerticalAlignment.center.getter : SwiftUI.VerticalAlignment
	verticalAlignmentCenter = "$s7SwiftUI17VerticalAlignmentV6centerACvgZ"
)

var (
	// static SwiftUI.VerticalAlignment.top.getter : SwiftUI.VerticalAlignment
	verticalAlignmentTop = "$s7SwiftUI17VerticalAlignmentV3topACvgZ"
	// SwiftUI.HStack.init(alignment: SwiftUI.VerticalAlignment, spacing: CoreGraphics.CGFloat?, content: () -> A) -> SwiftUI.HStack<A>
	hstackAlignedInit = hstackInit
)

// VerticalAlignment identifies a supported HStack alignment.
type VerticalAlignment uint8

const (
	// VerticalAlignmentTop aligns children on their top edges.
	VerticalAlignmentTop VerticalAlignment = iota
)

// HStack consumes children and returns their balanced binary TupleView fold
// laid out horizontally.
func (a *App) HStack(children ...*View) (*View, error) {
	return a.stack("HStack", hstackDescriptor, verticalAlignmentCenter, hstackInit, children)
}

// HStackAligned consumes children and returns their balanced binary TupleView
// fold with the requested vertical alignment.
func (a *App) HStackAligned(alignment VerticalAlignment, children ...*View) (*View, error) {
	switch alignment {
	case VerticalAlignmentTop:
		return a.stack("HStack", hstackDescriptor, verticalAlignmentTop, hstackAlignedInit, children)
	default:
		return nil, fmt.Errorf("swiftui: unsupported vertical alignment %d", alignment)
	}
}

// Spacer returns a view that expands along its stack's axis.
func (a *App) Spacer() (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	spacer, err := a.rt.TypeByMangledName(s1TypeSpacer)
	if err != nil {
		return nil, err
	}
	// Spacer stores one CGFloat? (eight payload bytes and a one-byte tag).
	// The initializer's register result is written back with that exact
	// shape, so a layout drift must fail loudly instead of corrupting
	// memory.
	if layout := spacer.Layout(); layout.Size != 9 {
		return nil, fmt.Errorf("swiftui: Spacer size = %d, want 9", layout.Size)
	}
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return nil, err
	}
	witness, ok := spacer.Conformance(view)
	if !ok {
		return nil, errors.New("Spacer does not conform to View")
	}
	value, err := swiftruntime.NewManagedValue(spacer)
	if err != nil {
		return nil, err
	}
	// minLength is nil: payload word zero, tag one, the same lowering the
	// measured VStack spacing argument uses.
	r, err := a.executeS1(s1SpacerInit, 0, 0, []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(1)}, nil)
	if err != nil {
		value.Discard()
		return nil, fmt.Errorf("Spacer.init(minLength:): %w", err)
	}
	*(*uintptr)(value.Pointer()) = r.R1
	*(*byte)(unsafe.Add(value.Pointer(), 8)) = byte(r.R2)
	value.SetInitialized()
	return a.erase(value, spacer, witness)
}
