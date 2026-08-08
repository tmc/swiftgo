//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwiftUICensusResolves(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "tmp", "claude-tmp", "swiftui-e4-census", "swiftuicore-exports.csv")
	candidates, err := LoadSwiftUICandidates(path)
	if err != nil {
		t.Skipf("SwiftUI census unavailable: %v", err)
	}
	if got, want := len(candidates), 96; got != want {
		t.Fatalf("selected SwiftUI candidates = %d, want %d", got, want)
	}
	probe, err := ProbeImage("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore")
	if err != nil {
		t.Fatal(err)
	}
	if err := ResolveSwiftUICandidates(candidates, probe); err != nil {
		t.Fatal(err)
	}
}
