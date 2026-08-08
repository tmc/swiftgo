package swiftgen

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSwiftUICandidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "census.csv")
	data := "cdecl_name,swift_api,mangled_symbol,exported_in_tbd,notes\n" +
		"SUIOpacity,SwiftUI.View.opacity,$s7SwiftUI4ViewPAAE7opacityyQrSdF,yes,selected\n" +
		"SUIAbsent,SwiftUI.View.absent,$s7SwiftUI4ViewPAAE6absentyQrF,no,absent\n" +
		"SUIPlumbing,no direct SwiftUI function_ref,,no,plumbing\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	candidates, err := LoadSwiftUICandidates(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].Wrapper != "SUIOpacity" {
		t.Fatalf("candidates = %#v, want only SUIOpacity", candidates)
	}
}

func TestResolveSwiftUICandidatesMutation(t *testing.T) {
	candidates := []SwiftUICandidate{{Wrapper: "SUIOpacity", Symbol: "$s7SwiftUI4ViewPAAE7opacityyQrSdF"}}
	if err := ResolveSwiftUICandidates(candidates, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	candidates[0].Symbol = "$s7SwiftUI4ViewPAAE7opacityyQrSdX"
	if err := ResolveSwiftUICandidates(candidates, func(symbol string) error {
		if symbol == "$s7SwiftUI4ViewPAAE7opacityyQrSdF" {
			return nil
		}
		return errors.New("not found")
	}); err == nil {
		t.Fatal("mutated SwiftUI symbol unexpectedly resolved")
	}
}
