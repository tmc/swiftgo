//go:build !(darwin && arm64)

package swiftgo

import (
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func describeValue(*swiftruntime.Runtime, swiftruntime.Type, unsafe.Pointer, stringProtocol) (string, error) {
	return "", fmt.Errorf("swiftgo: string conversion requires darwin/arm64: %w", swiftcall.ErrUnsupportedPlatform)
}
