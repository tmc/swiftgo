package swiftcall

import (
	"errors"
	"strings"
	"testing"
)

func TestAsyncNilAndZeroValueSafety(t *testing.T) {
	var nilRT *AsyncRuntime
	if err := nilRT.Validate(); err == nil {
		t.Fatal("(*AsyncRuntime)(nil).Validate() = nil, want error")
	}

	var nilCall *AsyncCall
	if nilCall.Done() != nil {
		t.Fatal("(*AsyncCall)(nil).Done() != nil")
	}
	if out := nilCall.Wait(); out != (AsyncOutcome{}) {
		t.Fatalf("(*AsyncCall)(nil).Wait() = %+v, want zero", out)
	}
	if out := nilCall.Outcome(); out != (AsyncOutcome{}) {
		t.Fatalf("(*AsyncCall)(nil).Outcome() = %+v, want zero", out)
	}

	var zeroCall AsyncCall
	if zeroCall.Done() != nil {
		t.Fatal("(&AsyncCall{}).Done() != nil")
	}
	if out := zeroCall.Wait(); out != (AsyncOutcome{}) {
		t.Fatalf("(&AsyncCall{}).Wait() = %+v, want zero", out)
	}
	if out := zeroCall.Outcome(); out != (AsyncOutcome{}) {
		t.Fatalf("(&AsyncCall{}).Outcome() = %+v, want zero", out)
	}
}

func TestImageNilAndClosedErrors(t *testing.T) {
	var nilImg *Image
	_, err := nilImg.Symbol("$sFoo")
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("nil Image.Symbol error = %v, want ErrClosed", err)
	}
	if !strings.HasPrefix(err.Error(), "swiftcall:") {
		t.Fatalf("nil Image.Symbol error = %q, want swiftcall: prefix", err.Error())
	}

	var zeroImg Image
	_, err = zeroImg.Symbol("$sFoo")
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("zero Image.Symbol error = %v, want ErrClosed", err)
	}
	if !strings.HasPrefix(err.Error(), "swiftcall:") {
		t.Fatalf("zero Image.Symbol error = %q, want swiftcall: prefix", err.Error())
	}
}
