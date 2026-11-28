//go:build !(darwin && arm64)

package swiftasync_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestUnsupportedPlatformStubs(t *testing.T) {
	ctx := context.Background()
	if _, err := swiftasync.ReadFunction(1); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("ReadFunction error = %v, want ErrUnsupportedPlatform", err)
	}
	if got := swiftasync.CallsLive(); got != 0 {
		t.Fatalf("CallsLive() = %d, want 0", got)
	}
	if _, err := swiftasync.Open(); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("Open error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := swiftasync.New(nil, nil); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("New error = %v, want ErrUnsupportedPlatform", err)
	}
	var rt *swiftasync.Runtime
	if _, err := rt.Lookup("sym"); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("Lookup error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallWord(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallWord error = %v, want ErrUnsupportedPlatform", err)
	}
	if err := rt.CallVoid(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallVoid error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallString(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallString error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallDirect(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0, nil, nil); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallDirect error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallIndirect(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0, swiftruntime.Type{}); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallIndirect error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallIndirectWithFloats(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0, swiftruntime.Type{}, nil, nil); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallIndirectWithFloats error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallTypedError(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0, swiftruntime.Type{}, nil, nil); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallTypedError error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := rt.CallIndirectTypedError(ctx, swiftasync.Plan{}, swiftasync.Function{}, 0, swiftruntime.Type{}, swiftruntime.Type{}); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("CallIndirectTypedError error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, _, err := rt.OpenAsyncIterator(nil); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("OpenAsyncIterator error = %v, want ErrUnsupportedPlatform", err)
	}
	if _, _, err := rt.OpenAsyncSequence(nil); !errors.Is(err, swiftcall.ErrUnsupportedPlatform) {
		t.Fatalf("OpenAsyncSequence error = %v, want ErrUnsupportedPlatform", err)
	}
	var te *swiftasync.TypedError
	if mv := te.ManagedValue(); mv != nil {
		t.Fatalf("TypedError.ManagedValue() = %v, want nil", mv)
	}
}
