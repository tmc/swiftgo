//go:build darwin && arm64

package swiftasync

import (
	"errors"

	"github.com/tmc/swiftgo/swiftruntime"
)

// extractAndReleaseError inspects a +1 Swift error box returned in x20,
// extracts its qualified Swift type name and localized description via
// [swiftruntime.ExtractError], and releases the box exactly once with
// swift_errorRelease.
func extractAndReleaseError(rt *swiftruntime.Runtime, symbol string, errBox uintptr) error {
	swiftErr := swiftruntime.ExtractError(errBox)
	rt.ErrorRelease(errBox)

	var typeName, desc string
	if se, ok := errors.AsType[*swiftruntime.SwiftError](swiftErr); ok {
		typeName = se.TypeName
		desc = se.Description
	}
	return &Error{
		Symbol:      symbol,
		TypeName:    typeName,
		Description: desc,
		Ptr:         errBox,
		wrapped:     swiftErr,
	}
}
