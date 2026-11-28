package swiftgo_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tmc/swiftgo"
)

func TestWithCompanionImageEmptyPath(t *testing.T) {
	_, err := swiftgo.Open("/nonexistent/primary.dylib", swiftgo.WithCompanionImage(""))
	if err == nil {
		t.Fatal("Open with empty companion image path succeeded, want error")
	}
	if !strings.Contains(err.Error(), "empty companion image path") {
		t.Fatalf("Open error = %q, want substring %q", err, "empty companion image path")
	}
}

func TestAttachCompanionImageClosedAndEmpty(t *testing.T) {
	var zero *swiftgo.Library
	if err := zero.AttachCompanionImage("/tmp/foo.dylib"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("nil.AttachCompanionImage err = %v, want ErrClosed", err)
	}
	var l swiftgo.Library
	if err := l.AttachCompanionImage("/tmp/foo.dylib"); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("zero.AttachCompanionImage err = %v, want ErrClosed", err)
	}
}
