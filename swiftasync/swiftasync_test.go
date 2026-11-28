package swiftasync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestErrClosedWrapsSwiftcallErrClosed(t *testing.T) {
	if !errors.Is(ErrClosed, swiftcall.ErrClosed) {
		t.Fatalf("ErrClosed = %v, does not wrap swiftcall.ErrClosed", ErrClosed)
	}
}

func TestPlanValidate(t *testing.T) {
	tests := []struct {
		name    string
		plan    Plan
		wantErr bool
	}{
		{
			name: "void zero args",
			plan: Plan{Symbol: "f", Args: 0, Result: ResultVoid},
		},
		{
			name: "word eight args",
			plan: Plan{Symbol: "f", Args: MaxArgs, Result: ResultWord, Throws: true, Self: true},
		},
		{
			name: "string eight args",
			plan: Plan{Symbol: "f", Args: MaxArgs, Result: ResultString, Throws: true, Self: true},
		},
		{
			name: "indirect seven args",
			plan: Plan{Symbol: "f", Args: MaxArgs - 1, Result: ResultIndirect, Throws: true},
		},
		{
			name: "direct two words",
			plan: Plan{Symbol: "f", Args: 1, Result: ResultDirect, ResultWords: 2},
		},
		{
			name: "direct four words",
			plan: Plan{Symbol: "f", Args: 1, Result: ResultDirect, ResultWords: MaxResultWords, Throws: true},
		},
		{
			name: "direct floats and float args",
			plan: Plan{Symbol: "f", Args: 1, FloatArgs: MaxFloatArgs, Result: ResultDirect, ResultWords: 1, ResultFloats: MaxResultFloats},
		},
		{
			name:    "negative args",
			plan:    Plan{Symbol: "f", Args: -1, Result: ResultWord},
			wantErr: true,
		},
		{
			name:    "nine args exceeds register limit",
			plan:    Plan{Symbol: "f", Args: MaxArgs + 1, Result: ResultWord},
			wantErr: true,
		},
		{
			name:    "negative float args",
			plan:    Plan{Symbol: "f", FloatArgs: -1, Result: ResultVoid},
			wantErr: true,
		},
		{
			name:    "nine float args exceeds register limit",
			plan:    Plan{Symbol: "f", FloatArgs: MaxFloatArgs + 1, Result: ResultVoid},
			wantErr: true,
		},
		{
			name:    "indirect with eight args needs nine registers",
			plan:    Plan{Symbol: "f", Args: MaxArgs, Result: ResultIndirect},
			wantErr: true,
		},
		{
			name:    "word with ResultWords set",
			plan:    Plan{Symbol: "f", Result: ResultWord, ResultWords: 1},
			wantErr: true,
		},
		{
			name:    "string with ResultFloats set",
			plan:    Plan{Symbol: "f", Result: ResultString, ResultFloats: 1},
			wantErr: true,
		},
		{
			name: "direct with zero words and zero floats",
			plan: Plan{Symbol: "f", FloatArgs: 1, Result: ResultDirect},
		},
		{
			name:    "direct with five words",
			plan:    Plan{Symbol: "f", Result: ResultDirect, ResultWords: MaxResultWords + 1},
			wantErr: true,
		},
		{
			name:    "direct with five floats",
			plan:    Plan{Symbol: "f", Result: ResultDirect, ResultFloats: MaxResultFloats + 1},
			wantErr: true,
		},
		{
			name:    "unknown result kind",
			plan:    Plan{Symbol: "f", Args: 0, Result: ResultKind(99)},
			wantErr: true,
		},
		{
			name: "value self with word result",
			plan: Plan{Symbol: "f", Args: 2, Result: ResultIndirect, Throws: true, ValueSelf: true},
		},
		{
			name:    "self and value self conflict",
			plan:    Plan{Symbol: "f", Args: 0, Result: ResultVoid, Self: true, ValueSelf: true},
			wantErr: true,
		},
		{
			name: "typed error direct with word result",
			plan: Plan{Symbol: "f", Args: 1, Result: ResultWord, TypedError: TypedErrorDirect},
		},
		{
			name: "typed error indirect with seven args",
			plan: Plan{Symbol: "f", Args: MaxArgs - 1, Result: ResultWord, TypedError: TypedErrorIndirect},
		},
		{
			name: "typed error indirect with indirect result and six args",
			plan: Plan{Symbol: "f", Args: MaxArgs - 2, Result: ResultIndirect, TypedError: TypedErrorIndirect},
		},
		{
			name:    "throws and typed error conflict",
			plan:    Plan{Symbol: "f", Args: 1, Result: ResultWord, Throws: true, TypedError: TypedErrorDirect},
			wantErr: true,
		},
		{
			name:    "typed error direct with indirect result rejected",
			plan:    Plan{Symbol: "f", Args: 1, Result: ResultIndirect, TypedError: TypedErrorDirect},
			wantErr: true,
		},
		{
			name:    "typed error indirect overflows registers",
			plan:    Plan{Symbol: "f", Args: MaxArgs, Result: ResultWord, TypedError: TypedErrorIndirect},
			wantErr: true,
		},
		{
			name:    "typed error indirect plus indirect result overflows registers",
			plan:    Plan{Symbol: "f", Args: MaxArgs - 1, Result: ResultIndirect, TypedError: TypedErrorIndirect},
			wantErr: true,
		},
		{
			name:    "unknown typed error kind",
			plan:    Plan{Symbol: "f", Args: 0, Result: ResultVoid, TypedError: TypedErrorKind(9)},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.plan.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Plan.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestResultKindString(t *testing.T) {
	tests := []struct {
		kind ResultKind
		want string
	}{
		{ResultVoid, "void"},
		{ResultWord, "word"},
		{ResultIndirect, "indirect"},
		{ResultString, "string"},
		{ResultDirect, "direct"},
		{ResultKind(42), "ResultKind(42)"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("ResultKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}
}

func TestErrorFormattingAndUnwrap(t *testing.T) {
	sentinel := errors.New("inner")
	e := &Error{
		Symbol:      "op",
		TypeName:    "Mod.Boom",
		Description: "failed cleanly",
		Ptr:         0x1234,
		wrapped:     sentinel,
	}
	if !errors.Is(e, sentinel) {
		t.Fatal("Error.Unwrap did not expose wrapped error")
	}
	if got := e.Error(); !strings.Contains(got, "Mod.Boom") || !strings.Contains(got, "failed cleanly") {
		t.Fatalf("Error.Error() = %q, want type and description", got)
	}
	fallback := &Error{Symbol: "op", Ptr: 0xbeef}
	if got := fallback.Error(); !strings.Contains(got, "0xbeef") {
		t.Fatalf("fallback Error.Error() = %q, want pointer hex", got)
	}
}

func TestTypedErrorKindAndFormatting(t *testing.T) {
	tests := []struct {
		kind TypedErrorKind
		want string
	}{
		{TypedErrorNone, "none"},
		{TypedErrorDirect, "direct"},
		{TypedErrorIndirect, "indirect"},
		{TypedErrorKind(7), "TypedErrorKind(7)"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("TypedErrorKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}

	var destroyed atomic.Int32
	te := &TypedError{
		Symbol:   "op",
		TypeName: "Mod.MyErr",
		Indirect: true,
		destroy: func() error {
			destroyed.Add(1)
			return nil
		},
	}
	if got := te.Error(); !strings.Contains(got, "Mod.MyErr") {
		t.Fatalf("TypedError.Error() = %q, want type name", got)
	}
	if err := te.Destroy(); err != nil {
		t.Fatalf("TypedError.Destroy: %v", err)
	}
	if destroyed.Load() != 1 {
		t.Fatalf("destroyed = %d, want 1", destroyed.Load())
	}
	direct := &TypedError{Symbol: "op", Direct: Result{Words: [MaxResultWords]uintptr{0x2a}}}
	if got := direct.Error(); !strings.Contains(got, "0x2a") {
		t.Fatalf("direct TypedError.Error() = %q, want x0 hex", got)
	}
	if err := direct.Destroy(); err != nil {
		t.Fatalf("direct TypedError.Destroy: %v", err)
	}
}

func TestStreamPortableLifecycle(t *testing.T) {
	// All + early break stops pulling immediately without stranding elements.
	var pulled, closed, destroyed atomic.Int32
	s := NewStream(
		func(ctx context.Context) (int, bool, error) {
			n := int(pulled.Add(1))
			if n > 5 {
				return 0, false, nil
			}
			return n * 10, true, nil
		},
		func() error {
			closed.Add(1)
			return nil
		},
		func(v int) {
			destroyed.Add(1)
		},
	)

	var got []int
	for v, err := range s.All(context.Background()) {
		if err != nil {
			t.Fatalf("All error: %v", err)
		}
		got = append(got, v)
		if len(got) == 2 {
			break
		}
	}
	if len(got) != 2 || got[0] != 10 || got[1] != 20 {
		t.Fatalf("got = %v, want [10 20]", got)
	}
	if pulled.Load() != 2 {
		t.Fatalf("pulled = %d after early break, want 2", pulled.Load())
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if closed.Load() != 1 {
		t.Fatalf("closed = %d, want 1", closed.Load())
	}
	if _, _, err := s.Next(context.Background()); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("post-Close Next error = %v, want ErrStreamClosed", err)
	}

	// Chan destroys undelivered elements on ctx cancellation.
	var abortedDestroyed atomic.Int32
	pulledCh := make(chan struct{})
	s2 := NewStream(
		func(ctx context.Context) (int, bool, error) {
			close(pulledCh)
			return 77, true, nil
		},
		nil,
		func(v int) {
			if v == 77 {
				abortedDestroyed.Add(1)
			}
		},
	)
	ctx, cancel := context.WithCancel(context.Background())
	ch, errCh := s2.Chan(ctx)
	<-pulledCh
	// Cancel without reading ch so the pulled item 77 cannot be delivered.
	cancel()
	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Chan cancel error = %v, want context.Canceled", err)
	}
	if _, ok := <-ch; ok {
		t.Fatal("Chan element channel still open after error")
	}
	if abortedDestroyed.Load() != 1 {
		t.Fatalf("undelivered element destroyed = %d, want 1", abortedDestroyed.Load())
	}

	// MapStream releases source element via source cleanup hook.
	var srcDestroyed atomic.Int32
	idx := 0
	src := NewStream(
		func(ctx context.Context) (int, bool, error) {
			if idx >= 3 {
				return 0, false, nil
			}
			idx++
			return idx, true, nil
		},
		nil,
		func(int) { srcDestroyed.Add(1) },
	)
	mapped := MapStream(src, func(n int) (int, error) { return n * 2, nil }, nil)
	var out []int
	for v, err := range mapped.All(context.Background()) {
		if err != nil {
			t.Fatalf("MapStream error: %v", err)
		}
		out = append(out, v)
	}
	if len(out) != 3 || out[0] != 2 || out[1] != 4 || out[2] != 6 {
		t.Fatalf("MapStream out = %v, want [2 4 6]", out)
	}
	if srcDestroyed.Load() != 3 {
		t.Fatalf("srcDestroyed = %d, want 3", srcDestroyed.Load())
	}
	if err := mapped.Close(); err != nil {
		t.Fatalf("mapped.Close: %v", err)
	}
}

func TestStreamMapMethod(t *testing.T) {
	t.Run("chained-transform-and-cleanup", func(t *testing.T) {
		var srcDestroyed, srcClosed atomic.Int32
		idx := 0
		src := NewStream(
			func(ctx context.Context) (int, bool, error) {
				if idx >= 3 {
					return 0, false, nil
				}
				idx++
				return idx, true, nil
			},
			func() error {
				srcClosed.Add(1)
				return nil
			},
			func(int) { srcDestroyed.Add(1) },
		)

		mapped := src.Map(func(n int) (string, error) {
			return fmt.Sprintf("v%d", n*10), nil
		}).Map(func(s string) (int, error) {
			return len(s), nil
		})

		var got []int
		for v, err := range mapped.All(context.Background()) {
			if err != nil {
				t.Fatalf("Stream.Map All error: %v", err)
			}
			got = append(got, v)
		}
		if len(got) != 3 || got[0] != 3 || got[1] != 3 || got[2] != 3 {
			t.Fatalf("got = %v, want [3 3 3]", got)
		}
		if srcDestroyed.Load() != 3 {
			t.Fatalf("srcDestroyed = %d, want 3", srcDestroyed.Load())
		}
		if err := mapped.Close(); err != nil {
			t.Fatalf("mapped.Close: %v", err)
		}
		if srcClosed.Load() != 1 {
			t.Fatalf("srcClosed = %d, want 1", srcClosed.Load())
		}
	})

	t.Run("error-propagation-and-nil-receiver", func(t *testing.T) {
		wantErr := errors.New("boom")
		var srcDestroyed atomic.Int32
		idx := 0
		src := NewStream(
			func(ctx context.Context) (int, bool, error) {
				idx++
				return idx, true, nil
			},
			nil,
			func(int) { srcDestroyed.Add(1) },
		)
		mapped := src.Map(func(n int) (string, error) {
			if n == 2 {
				return "", wantErr
			}
			return fmt.Sprintf("%d", n), nil
		})
		defer mapped.Close()

		var got []string
		var gotErr error
		for v, err := range mapped.All(context.Background()) {
			if err != nil {
				gotErr = err
				break
			}
			got = append(got, v)
		}
		if !errors.Is(gotErr, wantErr) {
			t.Fatalf("err = %v, want %v", gotErr, wantErr)
		}
		if len(got) != 1 || got[0] != "1" {
			t.Fatalf("got = %v, want [1]", got)
		}
		if srcDestroyed.Load() != 2 {
			t.Fatalf("srcDestroyed = %d, want 2 (including failed element)", srcDestroyed.Load())
		}

		var nilStream *Stream[int]
		if _, _, err := nilStream.Map(func(n int) (string, error) { return "", nil }).Next(context.Background()); !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("nil Stream.Map.Next error = %v, want ErrStreamClosed", err)
		}
	})
}
