package swiftgo_test

import (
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
