//go:build darwin && arm64

package swiftgo

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/swiftdispatch"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	customStringConvertibleProto   = "$ss23CustomStringConvertible"
	customStringConvertibleDescReq = "$ss23CustomStringConvertibleP11descriptionSSvg"
	customDebugStringProto         = "$ss28CustomDebugStringConvertible"
	customDebugStringDescReq       = "$ss28CustomDebugStringConvertibleP16debugDescriptionSSvg"
)

type cachedStringProtocol struct {
	mu    sync.Mutex
	proto *swiftdispatch.Protocol
	slot  int
}

var (
	cachedCustomString      cachedStringProtocol
	cachedCustomDebugString cachedStringProtocol
)

func (c *cachedStringProtocol) resolve(rt *swiftruntime.Runtime, mangled, name, reqName, reqMangled string) (*swiftdispatch.Protocol, int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.proto != nil {
		return c.proto, c.slot, nil
	}
	proto, err := swiftdispatch.OpenProtocol(rt, mangled, swiftdispatch.ProtocolSpec{
		Name: name,
		Requirements: []swiftdispatch.Requirement{
			{Kind: "var", Name: reqName},
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("swiftgo: open %s: %w", name, err)
	}
	slot, err := proto.Slot(reqMangled)
	if err != nil {
		return nil, 0, fmt.Errorf("swiftgo: %s.%s slot: %w", name, reqName, err)
	}
	c.proto = proto
	c.slot = slot
	return proto, slot, nil
}

func describeValue(rt *swiftruntime.Runtime, typ swiftruntime.Type, ptr unsafe.Pointer, which stringProtocol) (string, error) {
	if !typ.Valid() {
		return "", errors.New("swiftgo: invalid value type")
	}
	var (
		proto    *swiftdispatch.Protocol
		slot     int
		reqLabel string
		err      error
	)
	switch which {
	case protoCustomStringConvertible:
		reqLabel = "CustomStringConvertible.description"
		proto, slot, err = cachedCustomString.resolve(
			rt,
			customStringConvertibleProto,
			"Swift.CustomStringConvertible",
			"description",
			customStringConvertibleDescReq,
		)
	case protoCustomDebugStringConvertible:
		reqLabel = "CustomDebugStringConvertible.debugDescription"
		proto, slot, err = cachedCustomDebugString.resolve(
			rt,
			customDebugStringProto,
			"Swift.CustomDebugStringConvertible",
			"debugDescription",
			customDebugStringDescReq,
		)
	default:
		return "", fmt.Errorf("swiftgo: unknown string protocol %d", which)
	}
	if err != nil {
		if errors.Is(err, swiftruntime.ErrClosed) {
			return "", fmt.Errorf("swiftgo: %w: %w", ErrClosed, err)
		}
		return "", err
	}

	conf, err := proto.Conformance(typ)
	if err != nil {
		if errors.Is(err, swiftruntime.ErrNoConformance) {
			return "", fmt.Errorf("swiftgo: %s: %w", typ.Name(), ErrNotStringConvertible)
		}
		if errors.Is(err, swiftruntime.ErrClosed) {
			return "", fmt.Errorf("swiftgo: %w: %w", ErrClosed, err)
		}
		return "", fmt.Errorf("swiftgo: %w", err)
	}

	var out string
	err = swiftruntime.WithAutoreleasePool(func() (poolErr error) {
		res, callErr := conf.Call(slot, uintptr(ptr), nil)
		if callErr != nil {
			return fmt.Errorf("swiftgo: call %s: %w", reqLabel, callErr)
		}
		s := swiftstring.String{
			CountAndFlags: uint64(res.R1),
			Object:        res.R2,
		}
		defer func() {
			if relErr := s.Release(); relErr != nil && poolErr == nil {
				poolErr = fmt.Errorf("swiftgo: release %s string: %w", reqLabel, relErr)
			}
		}()
		text, goErr := s.GoString()
		if goErr != nil {
			return fmt.Errorf("swiftgo: decode %s string: %w", reqLabel, goErr)
		}
		out = text
		return nil
	})
	if err != nil {
		return "", err
	}
	return out, nil
}
