//go:build darwin || linux

package swiftruntime_test

import (
	"errors"
	"io"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestErrClosedWrapsSwiftcallErrClosed(t *testing.T) {
	if !errors.Is(swiftruntime.ErrClosed, swiftcall.ErrClosed) {
		t.Fatalf("swiftruntime.ErrClosed (%v) does not wrap swiftcall.ErrClosed", swiftruntime.ErrClosed)
	}
}

func TestCloserNilAndZeroIdempotent(t *testing.T) {
	var nilRT *swiftruntime.Runtime
	var _ io.Closer = nilRT
	if err := nilRT.Close(); err != nil {
		t.Fatalf("nil Runtime.Close() = %v, want nil", err)
	}

	var zeroRT swiftruntime.Runtime
	if err := zeroRT.Close(); err != nil {
		t.Fatalf("zero Runtime.Close() = %v, want nil", err)
	}
	if err := zeroRT.Close(); err != nil {
		t.Fatalf("second zero Runtime.Close() = %v, want nil", err)
	}

	var nilConc *swiftruntime.Concurrency
	var _ io.Closer = nilConc
	if err := nilConc.Close(); err != nil {
		t.Fatalf("nil Concurrency.Close() = %v, want nil", err)
	}

	var zeroConc swiftruntime.Concurrency
	if err := zeroConc.Close(); err != nil {
		t.Fatalf("zero Concurrency.Close() = %v, want nil", err)
	}
	if err := zeroConc.Close(); err != nil {
		t.Fatalf("second zero Concurrency.Close() = %v, want nil", err)
	}
}
