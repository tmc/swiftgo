//go:build darwin && arm64

package cryptokit

import (
	"os"
	"strings"
	"testing"
)

// TestPlan013SymmetricKeySizeUsesCanonicalSamples requires the generated
// differential to exercise the initializer on values named by CryptoKit
// itself. A generic Int row is not evidence for this declaration: values that
// are not positive multiples of eight trap before Swift can answer.
func TestPlan013SymmetricKeySizeUsesCanonicalSamples(t *testing.T) {
	src, err := os.ReadFile("cryptokit_verify_test.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, value := range []string{"128", "192", "256"} {
		want := "SymmetricKeySize(bitCount: " + value + ").bitCount"
		if !strings.Contains(text, want) {
			t.Errorf("generated differential does not contain %q", want)
		}
	}
	for _, value := range []string{"3", "-3"} {
		bad := "SymmetricKeySize(bitCount: " + value + ").bitCount"
		if strings.Contains(text, bad) {
			t.Errorf("generated differential contains invalid sample %q", bad)
		}
	}
}

// TestPlan013SymmetricKeySizeRoundTrip executes the receiver initializer and
// getter added by plan 013 with a value CryptoKit admits. SymmetricKeySize
// requires a positive multiple of eight; the generator's generic Int samples
// do not encode that semantic precondition.
func TestPlan013SymmetricKeySizeRoundTrip(t *testing.T) {
	requireImage(t)
	v, err := lib.NewSymmetricKeySize(128)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := v.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	got, err := v.BitCount()
	if err != nil {
		t.Fatal(err)
	}
	if got != 128 {
		t.Fatalf("bitCount = %d, want Swift ground truth 128", got)
	}
}
