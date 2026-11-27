//go:build darwin && arm64

package swiftcall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCrossPlatformBuildAndVet verifies the cross-GOOS fail-closed contract:
// all packages in the module build and vet cleanly on non-Darwin targets
// (linux/amd64, linux/arm64) and on darwin/amd64 using fail-closed runtime
// stubs, and swiftcall's non-Darwin tests compile cleanly.
func TestCrossPlatformBuildAndVet(t *testing.T) {
	root := moduleRoot(t)
	for _, tt := range []struct {
		goos, goarch string
		vet          bool
		compileTests bool
	}{
		{"linux", "amd64", true, true},
		{"linux", "arm64", false, false},
		{"darwin", "amd64", false, false},
	} {
		t.Run(tt.goos+"/"+tt.goarch, func(t *testing.T) {
			env := append(stripEnv(os.Environ(), "GOOS", "GOARCH", "CGO_ENABLED", "GOWORK"),
				"GOOS="+tt.goos, "GOARCH="+tt.goarch, "CGO_ENABLED=0", "GOWORK=off")

			build := exec.Command("go", "build", "./...")
			build.Dir = root
			build.Env = env
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("go build ./... for %s/%s failed: %v\n%s", tt.goos, tt.goarch, err, out)
			}

			if tt.vet {
				vet := exec.Command("go", "vet", "./...")
				vet.Dir = root
				vet.Env = env
				if out, err := vet.CombinedOutput(); err != nil {
					t.Fatalf("go vet ./... for %s/%s failed: %v\n%s", tt.goos, tt.goarch, err, out)
				}
			}

			if tt.compileTests {
				testBin := filepath.Join(t.TempDir(), "swiftcall.test")
				tc := exec.Command("go", "test", "-c", "-o", testBin, "./swiftcall")
				tc.Dir = root
				tc.Env = env
				if out, err := tc.CombinedOutput(); err != nil {
					t.Fatalf("go test -c ./swiftcall for %s/%s failed: %v\n%s", tt.goos, tt.goarch, err, out)
				}
			}
		})
	}
}

// moduleRoot returns the swiftgo module root, the parent of this package's
// directory.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(dir)
}

// stripEnv removes every named variable from env.
func stripEnv(env []string, names ...string) []string {
	drop := make(map[string]bool, len(names))
	for _, n := range names {
		drop[n] = true
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		name := entry
		if i := strings.Index(entry, "="); i >= 0 {
			name = entry[:i]
		}
		if !drop[name] {
			out = append(out, entry)
		}
	}
	return out
}
