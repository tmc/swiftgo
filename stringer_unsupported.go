//go:build !(darwin && arm64)

package swiftgo

import (
	"errors"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

func describeValue(*swiftruntime.Runtime, swiftruntime.Type, unsafe.Pointer, stringProtocol) (string, error) {
	return "", errors.New("swiftgo: string conversion requires darwin/arm64")
}
